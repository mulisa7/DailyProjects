package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, p); err != nil {
		t.Fatal(err)
	}
}

func kinds(fs []Finding) map[string]string {
	m := map[string]string{}
	for _, f := range fs {
		m[f.Path] = f.Kind
	}
	return m
}

// realTmp avoids macOS-style /var -> /private/var surprises.
func realTmp(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestScanClassifies(t *testing.T) {
	d := realTmp(t)
	root := filepath.Join(d, "root")
	write(t, filepath.Join(root, "data/a.txt"), "a")
	write(t, filepath.Join(d, "outside.txt"), "o")
	link(t, "data/a.txt", filepath.Join(root, "ok"))
	link(t, "nope.txt", filepath.Join(root, "broken"))
	link(t, "loop2", filepath.Join(root, "loop1"))
	link(t, "loop1", filepath.Join(root, "loop2"))
	link(t, "self", filepath.Join(root, "self"))
	link(t, filepath.Join(root, "data/a.txt"), filepath.Join(root, "sub/abs"))
	link(t, "../../outside.txt", filepath.Join(root, "sub/esc"))
	link(t, filepath.Join(d, "outside.txt"), filepath.Join(root, "absout"))
	link(t, "data", filepath.Join(root, "dirlink"))
	link(t, "a.txt/x", filepath.Join(root, "data/notdir"))

	fs, err := Scan(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := kinds(fs)
	want := map[string]string{
		"ok": KindOK, "broken": KindBroken, "loop1": KindLoop, "loop2": KindLoop,
		"self": KindLoop, "sub/abs": KindAbsolute, "sub/esc": KindEscapes,
		"absout": KindEscapes, "dirlink": KindOK, "data/notdir": KindBroken,
	}
	for p, k := range want {
		if got[p] != k {
			t.Errorf("%s: got %q want %q", p, got[p], k)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %d findings, want %d: %v", len(got), len(want), got)
	}
	for _, f := range fs {
		if f.Path == "sub/abs" && f.Suggested != "../data/a.txt" {
			t.Errorf("suggested = %q", f.Suggested)
		}
	}
}

func TestScanDoesNotFollowDirLinks(t *testing.T) {
	d := realTmp(t)
	root := filepath.Join(d, "root")
	write(t, filepath.Join(root, "real/f"), "x")
	link(t, "nowhere", filepath.Join(root, "real/inner"))
	link(t, "real", filepath.Join(root, "alias"))
	fs, err := Scan(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 2 {
		t.Fatalf("expected 2 links (alias, real/inner), got %v", fs)
	}
}

func TestScanExcludeDir(t *testing.T) {
	d := realTmp(t)
	root := filepath.Join(d, "root")
	link(t, "nope", filepath.Join(root, ".git/bad"))
	link(t, "nope", filepath.Join(root, "src/bad"))
	fs, _ := Scan(root, Options{ExcludeDirs: []string{".git"}})
	if len(fs) != 1 || fs[0].Path != "src/bad" {
		t.Fatalf("got %v", fs)
	}
}

func TestScanEmptyAndErrors(t *testing.T) {
	d := t.TempDir()
	fs, err := Scan(d, Options{})
	if err != nil || len(fs) != 0 {
		t.Fatalf("empty dir: %v %v", fs, err)
	}
	if _, err := Scan(filepath.Join(d, "missing"), Options{}); err == nil {
		t.Error("expected error for missing dir")
	}
	write(t, filepath.Join(d, "file"), "x")
	if _, err := Scan(filepath.Join(d, "file"), Options{}); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("expected not-a-directory error, got %v", err)
	}
}

func TestRootGivenThroughSymlink(t *testing.T) {
	d := realTmp(t)
	root := filepath.Join(d, "root")
	write(t, filepath.Join(root, "a"), "a")
	link(t, filepath.Join(root, "a"), filepath.Join(root, "abs"))
	alias := filepath.Join(d, "alias")
	link(t, root, alias)
	fs, err := Scan(alias, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if kinds(fs)["abs"] != KindAbsolute {
		t.Fatalf("got %v", fs)
	}
}

func TestFixDryRunAndApply(t *testing.T) {
	d := realTmp(t)
	root := filepath.Join(d, "root")
	write(t, filepath.Join(root, "data/a.txt"), "hello")
	abs := filepath.Join(root, "sub/deep/abs")
	link(t, filepath.Join(root, "data/a.txt"), abs)
	fs, _ := Scan(root, Options{})

	ch, err := Fix(root, fs, true)
	if err != nil || len(ch) != 1 {
		t.Fatalf("dry run: %v %v", ch, err)
	}
	if tgt, _ := os.Readlink(abs); !filepath.IsAbs(tgt) {
		t.Fatal("dry run modified the link")
	}

	if _, err := Fix(root, fs, false); err != nil {
		t.Fatal(err)
	}
	tgt, _ := os.Readlink(abs)
	if tgt != filepath.FromSlash("../../data/a.txt") {
		t.Fatalf("target = %q", tgt)
	}
	b, err := os.ReadFile(abs)
	if err != nil || string(b) != "hello" {
		t.Fatalf("link no longer resolves: %v %q", err, b)
	}
	if _, err := os.Lstat(abs + ".linkdoctor.tmp"); err == nil {
		t.Error("temp link left behind")
	}
	fs2, _ := Scan(root, Options{})
	if kinds(fs2)["sub/deep/abs"] != KindOK {
		t.Errorf("after fix: %v", fs2)
	}
}

func TestFixLeavesOtherKindsAlone(t *testing.T) {
	d := realTmp(t)
	root := filepath.Join(d, "root")
	link(t, "nope", filepath.Join(root, "b"))
	fs, _ := Scan(root, Options{})
	ch, err := Fix(root, fs, false)
	if err != nil || len(ch) != 0 {
		t.Fatalf("%v %v", ch, err)
	}
	if tgt, _ := os.Readlink(filepath.Join(root, "b")); tgt != "nope" {
		t.Error("broken link was changed")
	}
}

func runCLI(args ...string) (int, string, string) {
	var o, e bytes.Buffer
	c := run(args, &o, &e)
	return c, o.String(), e.String()
}

func TestCLIExitCodes(t *testing.T) {
	d := realTmp(t)
	clean := filepath.Join(d, "clean")
	write(t, filepath.Join(clean, "a"), "a")
	link(t, "a", filepath.Join(clean, "l"))
	if c, _, _ := runCLI(clean); c != 0 {
		t.Errorf("clean tree exit %d", c)
	}

	esc := filepath.Join(d, "esc")
	write(t, filepath.Join(d, "out"), "o")
	link(t, "../out", filepath.Join(esc, "l"))
	if c, _, _ := runCLI(esc); c != 0 {
		t.Errorf("escape only should exit 0, got %d", c)
	}
	if c, _, _ := runCLI("--strict", esc); c != 1 {
		t.Errorf("strict escape should exit 1, got %d", c)
	}

	bad := filepath.Join(d, "bad")
	link(t, "nope", filepath.Join(bad, "l"))
	c, out, _ := runCLI(bad)
	if c != 1 || !strings.Contains(out, "broken") {
		t.Errorf("exit %d out %q", c, out)
	}

	if c, _, _ := runCLI(); c != 2 {
		t.Errorf("no args exit %d", c)
	}
	if c, _, errs := runCLI(filepath.Join(d, "missing")); c != 2 || errs == "" {
		t.Errorf("missing dir exit %d", c)
	}
	if c, _, _ := runCLI("--bogus", clean); c != 2 {
		t.Errorf("bad flag exit %d", c)
	}
	if c, _, _ := runCLI("-h"); c != 0 {
		t.Errorf("help exit %d", c)
	}
}

func TestCLINoLinksAndJSON(t *testing.T) {
	d := t.TempDir()
	c, out, _ := runCLI(d)
	if c != 0 || !strings.Contains(out, "No symlinks found") {
		t.Errorf("%d %q", c, out)
	}
	c, out, _ = runCLI("--json", d)
	if c != 0 || strings.TrimSpace(out) != "[]" {
		t.Errorf("empty json: %d %q", c, out)
	}

	r := realTmp(t)
	link(t, "nope", filepath.Join(r, "b"))
	write(t, filepath.Join(r, "a"), "a")
	link(t, "a", filepath.Join(r, "ok"))
	c, out, _ = runCLI("--json", r)
	var got []Finding
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if c != 1 || len(got) != 1 || got[0].Kind != KindBroken {
		t.Errorf("%d %v", c, got)
	}
	_, out, _ = runCLI("--json", "--all", r)
	json.Unmarshal([]byte(out), &got)
	if len(got) != 2 {
		t.Errorf("--all should list 2, got %v", got)
	}
}

func TestCLIFixFlow(t *testing.T) {
	d := realTmp(t)
	root := filepath.Join(d, "root")
	write(t, filepath.Join(root, "a"), "a")
	link(t, filepath.Join(root, "a"), filepath.Join(root, "abs"))

	c, out, _ := runCLI("--fix", "--dry-run", root)
	if c != 1 || !strings.Contains(out, "would rewrite 1") {
		t.Errorf("dry: %d %q", c, out)
	}
	c, out, _ = runCLI("--fix", root)
	if c != 0 || !strings.Contains(out, "rewrote 1") {
		t.Errorf("fix: %d %q", c, out)
	}
	if c, _, _ := runCLI(root); c != 0 {
		t.Errorf("after fix exit %d", c)
	}
}
