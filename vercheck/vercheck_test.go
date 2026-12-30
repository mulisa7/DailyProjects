package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runCLI(args ...string) (int, string, string) {
	var o, e bytes.Buffer
	c := run(args, &o, &e)
	return c, o.String(), e.String()
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{"v1.2.3": "1.2.3", " 1.2.3 ": "1.2.3", "V2.0": "2.0", "1.0.0": "1.0.0", "v": "v", "version": "version", "": ""}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q)=%q want %q", in, got, want)
		}
	}
}

func TestConsistentProject(t *testing.T) {
	d := t.TempDir()
	write(t, d, "package.json", `{"name":"x","version":"1.4.0"}`)
	write(t, d, "package-lock.json", `{"version":"1.4.0","packages":{"":{"version":"1.4.0"},"node_modules/a":{"version":"9.9.9"}}}`)
	write(t, d, "VERSION", "v1.4.0\n")
	code, out, _ := runCLI(d)
	if code != 0 || !strings.Contains(out, "OK: 4 source(s), version 1.4.0") {
		t.Fatalf("code=%d out=%s", code, out)
	}
}

func TestLockfileDependenciesIgnored(t *testing.T) {
	d := t.TempDir()
	write(t, d, "package-lock.json", `{"packages":{"":{"version":"2.0.0"},"node_modules/a":{"version":"1.0.0"}}}`)
	src, _, _ := Scan(d)
	if len(src) != 1 || src[0].Version != "2.0.0" {
		t.Fatalf("%+v", src)
	}
}

func TestMismatchMajorityFlagsMinority(t *testing.T) {
	d := t.TempDir()
	write(t, d, "package.json", `{"version":"1.4.0"}`)
	write(t, d, "VERSION", "1.4.0")
	write(t, d, "Cargo.toml", "[package]\nname=\"x\"\nversion = \"1.3.9\"\n")
	code, out, _ := runCLI(d)
	if code != 1 {
		t.Fatalf("code=%d", code)
	}
	if !strings.Contains(out, "! Cargo.toml") || strings.Contains(out, "! package.json") {
		t.Fatalf("wrong offenders:\n%s", out)
	}
	if !strings.Contains(out, "MISMATCH: 2 different versions found: 1.3.9, 1.4.0") {
		t.Fatalf(out)
	}
}

func TestTieFlagsAll(t *testing.T) {
	r := Analyze([]Source{{"a", "v", "1"}, {"b", "v", "2"}}, "")
	if r.Consistent || len(r.Offenders) != 2 {
		t.Fatalf("%+v", r)
	}
}

func TestExpect(t *testing.T) {
	d := t.TempDir()
	write(t, d, "package.json", `{"version":"1.4.0"}`)
	if code, out, _ := runCLI("--expect", "v1.4.0", d); code != 0 || !strings.Contains(out, "match 1.4.0") {
		t.Fatalf("%d %s", code, out)
	}
	code, out, _ := runCLI("--expect", "1.5.0", d)
	if code != 1 || !strings.Contains(out, "differ from expected 1.5.0") {
		t.Fatalf("%d %s", code, out)
	}
}

func TestExpectWithSingleSourceMismatch(t *testing.T) {
	r := Analyze([]Source{{"a", "v", "1.0.0"}}, "1.0.1")
	if r.Consistent || len(r.Offenders) != 1 {
		t.Fatal("single source must still be checked against --expect")
	}
}

func TestExpectWhitespaceRejected(t *testing.T) {
	d := t.TempDir()
	write(t, d, "VERSION", "1")
	code, _, errs := runCLI("--expect", "1 0", d)
	if code != 2 || !strings.Contains(errs, "whitespace") {
		t.Fatalf("%d %s", code, errs)
	}
}

func TestCargoSectionsAndDependencies(t *testing.T) {
	d := t.TempDir()
	write(t, d, "Cargo.toml", `[package]
name = "x"
version.workspace = true
edition = "2021"

[dependencies]
serde = { version = "1.0" }

[dependencies.foo]
version = "7.7.7"

[workspace.package]
version = '0.9.0' # comment
`)
	src, _, _ := Scan(d)
	if len(src) != 1 || src[0].Version != "0.9.0" || src[0].Field != "workspace.package.version" {
		t.Fatalf("%+v", src)
	}
}

func TestPyprojectPoetryAndProject(t *testing.T) {
	d := t.TempDir()
	write(t, d, "pyproject.toml", "[build-system]\nrequires=[\"x\"]\n\n[project]\nname=\"a\"\nversion=\"3.1.0\"\n\n[tool.poetry]\nversion = \"3.0.0\"\n\n[tool.other]\nversion = \"0.0.1\"\n")
	src, _, _ := Scan(d)
	if len(src) != 2 {
		t.Fatalf("%+v", src)
	}
	if code, _, _ := runCLI(d); code != 1 {
		t.Fatal("expected mismatch")
	}
}

func TestPyprojectDynamicVersionHasNoSource(t *testing.T) {
	d := t.TempDir()
	write(t, d, "pyproject.toml", "[project]\nname=\"a\"\ndynamic=[\"version\"]\n")
	code, _, errs := runCLI(d)
	if code != 2 || !strings.Contains(errs, "no version declarations") {
		t.Fatalf("%d %s", code, errs)
	}
}

func TestSetupCfgAttrSkipped(t *testing.T) {
	d := t.TempDir()
	write(t, d, "setup.cfg", "[metadata]\nname = a\nversion = attr: pkg.__version__\n")
	src, _, _ := Scan(d)
	if len(src) != 0 {
		t.Fatalf("%+v", src)
	}
	write(t, d, "setup.cfg", "[metadata]\nversion = 1.2.3\n[options]\nversion = 9\n")
	src, _, _ = Scan(d)
	if len(src) != 1 || src[0].Version != "1.2.3" {
		t.Fatalf("%+v", src)
	}
}

func TestPythonDunderVersion(t *testing.T) {
	d := t.TempDir()
	write(t, d, "src/pkg/__init__.py", "\"\"\"doc\"\"\"\n__version__ = \"2.0.1\"\n")
	write(t, d, "src/pkg/sub/deep/__init__.py", "__version__ = \"0.0.0\"\n") // too deep
	write(t, d, "tests/__init__.py", "__version__ = '0.0.0'\n")              // skipped dir
	write(t, d, "pkg2/_version.py", "__version__: str = '2.0.1'\n")
	src, _, _ := Scan(d)
	if len(src) != 2 {
		t.Fatalf("%+v", src)
	}
	for _, s := range src {
		if s.Version != "2.0.1" {
			t.Fatalf("%+v", s)
		}
	}
}

func TestChartVersionNotAppVersion(t *testing.T) {
	d := t.TempDir()
	write(t, d, "Chart.yaml", "apiVersion: v2\nname: x\nversion: \"0.3.0\"\nappVersion: 1.16.0\n")
	src, _, _ := Scan(d)
	if len(src) != 1 || src[0].Version != "0.3.0" {
		t.Fatalf("%+v", src)
	}
}

func TestInvalidJSONWarns(t *testing.T) {
	d := t.TempDir()
	write(t, d, "package.json", `{"version": "1.0.0",}`)
	write(t, d, "VERSION", "1.0.0")
	src, warns, err := Scan(d)
	if err != nil || len(src) != 1 || len(warns) != 1 || !strings.Contains(warns[0], "invalid JSON") {
		t.Fatalf("%+v %v %v", src, warns, err)
	}
}

func TestEmptyVersionFile(t *testing.T) {
	d := t.TempDir()
	write(t, d, "VERSION", "\n\n")
	_, warns, _ := Scan(d)
	if len(warns) != 1 || !strings.Contains(warns[0], "empty") {
		t.Fatalf("%v", warns)
	}
}

func TestBOMAndCRLF(t *testing.T) {
	d := t.TempDir()
	write(t, d, "package.json", "\ufeff{\"version\":\"1.0.0\"}")
	write(t, d, "Cargo.toml", "[package]\r\nversion = \"1.0.0\"\r\n")
	if code, out, _ := runCLI(d); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
}

func TestEmptyDirectory(t *testing.T) {
	code, _, errs := runCLI(t.TempDir())
	if code != 2 || !strings.Contains(errs, "no version declarations") {
		t.Fatalf("%d %s", code, errs)
	}
}

func TestMissingAndNonDirectory(t *testing.T) {
	d := t.TempDir()
	if code, _, e := runCLI(filepath.Join(d, "nope")); code != 2 || !strings.Contains(e, "cannot read") {
		t.Fatalf("%d %s", code, e)
	}
	write(t, d, "f.txt", "x")
	if code, _, e := runCLI(filepath.Join(d, "f.txt")); code != 2 || !strings.Contains(e, "not a directory") {
		t.Fatalf("%d %s", code, e)
	}
}

func TestUnknownFlagAndHelp(t *testing.T) {
	if code, _, e := runCLI("--bogus"); code != 2 || !strings.Contains(e, "usage:") {
		t.Fatalf("%d %s", code, e)
	}
	if code, o, _ := runCLI("-h"); code != 0 || !strings.Contains(o, "usage:") {
		t.Fatalf("%d %s", code, o)
	}
}

func TestJSONOutputAndMultipleDirs(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	write(t, a, "VERSION", "1.0.0")
	write(t, b, "VERSION", "1.0.0")
	write(t, b, "package.json", `{"version":"2.0.0"}`)
	code, out, _ := runCLI("--json", a, b)
	if code != 1 || !strings.Contains(out, `"consistent": false`) || !strings.Contains(out, `"consistent": true`) {
		t.Fatalf("%d %s", code, out)
	}
	code, out, _ = runCLI(a, b)
	if code != 1 || !strings.Contains(out, a) {
		t.Fatalf("headers missing: %s", out)
	}
}

func TestStopsOnFirstEmptyDir(t *testing.T) {
	a := t.TempDir()
	if code, _, _ := runCLI(a, a); code != 2 {
		t.Fatal("want 2")
	}
}
