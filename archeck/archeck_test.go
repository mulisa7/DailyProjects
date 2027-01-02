package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func codes(fs []Finding) string {
	var s []string
	for _, f := range fs {
		s = append(s, f.Code)
	}
	return strings.Join(s, ",")
}

func has(fs []Finding, code string) bool {
	for _, f := range fs {
		if f.Code == code {
			return true
		}
	}
	return false
}

var noLimits = Limits{}

func f(name string) Entry { return Entry{Name: name, Kind: "file", Size: 10, Mode: 0644} }

func TestCleanArchive(t *testing.T) {
	got := Check([]Entry{{Name: "proj/", Kind: "dir"}, f("proj/a.txt"), f("proj/sub/b.txt")}, 100, noLimits)
	if len(got) != 0 {
		t.Fatalf("expected none, got %s", codes(got))
	}
}

func TestEmpty(t *testing.T) {
	if !has(Check(nil, 0, noLimits), "empty") {
		t.Fatal("empty archive not flagged")
	}
}

func TestTraversal(t *testing.T) {
	for _, n := range []string{"../evil", "a/../../evil", "a/b/../../../x", `..\evil`, `a\..\..\x`} {
		if !has(Check([]Entry{f(n)}, 1, noLimits), "path-traversal") {
			t.Errorf("%q not flagged", n)
		}
	}
	for _, n := range []string{"a/../b", "a/./b", "a/b/../c", "..name/x", "a..b"} {
		if has(Check([]Entry{f("root/" + n)}, 1, noLimits), "path-traversal") {
			t.Errorf("%q wrongly flagged", n)
		}
	}
	if has(Check([]Entry{f("a/../b")}, 1, noLimits), "path-traversal") {
		t.Error("a/../b stays inside")
	}
}

func TestAbsolute(t *testing.T) {
	for _, n := range []string{"/etc/passwd", `C:\Windows\x`, "c:/x", `\\server\share`} {
		if !has(Check([]Entry{f(n)}, 1, noLimits), "absolute-path") {
			t.Errorf("%q not flagged", n)
		}
	}
}

func TestSymlinks(t *testing.T) {
	cases := []struct {
		name, target string
		bad          bool
	}{
		{"a/link", "../../etc", true},
		{"a/link", "../b", false},
		{"link", "..", true},
		{"link", "/etc/passwd", true},
		{"a/b/link", "../../x", false},
		{"a/b/link", "../../../x", true},
		{"link", "sub/file", false},
	}
	for _, c := range cases {
		got := has(Check([]Entry{{Name: c.name, Kind: "symlink", Target: c.target}}, 1, noLimits), "symlink-escape")
		if got != c.bad {
			t.Errorf("%s -> %s: got %v want %v", c.name, c.target, got, c.bad)
		}
	}
	if !has(Check([]Entry{{Name: "l", Kind: "symlink"}}, 1, noLimits), "empty-link") {
		t.Error("empty target not flagged")
	}
}

func TestHardlinkAndDevice(t *testing.T) {
	got := Check([]Entry{
		{Name: "h", Kind: "hardlink", Target: "../x"},
		{Name: "d", Kind: "device"},
	}, 1, noLimits)
	if !has(got, "hardlink-escape") || !has(got, "device-file") {
		t.Fatalf("got %s", codes(got))
	}
}

func TestSetuid(t *testing.T) {
	e := f("bin/x")
	e.Mode = 04755
	if !has(Check([]Entry{e}, 1, noLimits), "setid") {
		t.Fatal("setuid not flagged")
	}
}

func TestDuplicatesAndCase(t *testing.T) {
	got := Check([]Entry{f("r/a.txt"), f("r/a.txt")}, 1, noLimits)
	if !has(got, "duplicate") {
		t.Errorf("duplicate missing: %s", codes(got))
	}
	got = Check([]Entry{f("r/README"), f("r/readme")}, 1, noLimits)
	if !has(got, "case-clash") {
		t.Errorf("case clash missing: %s", codes(got))
	}
	// directories listed twice are normal
	got = Check([]Entry{{Name: "r/", Kind: "dir"}, {Name: "r/", Kind: "dir"}, f("r/x")}, 1, noLimits)
	if has(got, "duplicate") {
		t.Error("repeated dir entry flagged")
	}
}

func TestNoRootFolder(t *testing.T) {
	if !has(Check([]Entry{f("a.txt"), f("b.txt")}, 1, noLimits), "no-root-folder") {
		t.Error("tarbomb not flagged")
	}
	if has(Check([]Entry{f("./r/a"), f("r/b")}, 1, noLimits), "no-root-folder") {
		t.Error("./ prefix confused root detection")
	}
	if has(Check([]Entry{f("only.txt")}, 1, noLimits), "no-root-folder") {
		t.Error("single file flagged")
	}
}

func TestLimits(t *testing.T) {
	big := Entry{Name: "r/big", Kind: "file", Size: 10 << 30}
	got := Check([]Entry{big}, 1000, Limits{MaxEntries: 0, MaxTotal: 1 << 30, MaxRatio: 100})
	if !has(got, "large-total") || !has(got, "high-ratio") {
		t.Fatalf("got %s", codes(got))
	}
	got = Check([]Entry{f("r/a"), f("r/b"), f("r/c")}, 1000, Limits{MaxEntries: 2})
	if !has(got, "many-entries") {
		t.Fatalf("got %s", codes(got))
	}
	// zero disables
	if len(Check([]Entry{big}, 1000, noLimits)) != 0 {
		t.Fatal("zero limits should disable checks")
	}
}

func TestControlChars(t *testing.T) {
	got := Check([]Entry{f("r/a\nb")}, 1, noLimits)
	if !has(got, "control-char") {
		t.Fatal("not flagged")
	}
	if strings.ContainsAny(got[0].Entry, "\n") {
		t.Fatal("entry name not sanitised for display")
	}
}

func TestEmptyName(t *testing.T) {
	if !has(Check([]Entry{{Name: ""}}, 1, noLimits), "empty-name") {
		t.Fatal("not flagged")
	}
}

func TestHumanSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KiB", 5 << 20: "5.0 MiB"} {
		if got := HumanSize(n); got != want {
			t.Errorf("%d: %s", n, got)
		}
	}
}

// ---- reading real files ----

func writeZip(t *testing.T, dir string, files map[string]string, order []string) string {
	p := filepath.Join(dir, "t.zip")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range order {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(files[n]))
	}
	zw.Close()
	os.WriteFile(p, buf.Bytes(), 0644)
	return p
}

func TestReadZip(t *testing.T) {
	p := writeZip(t, t.TempDir(), map[string]string{"r/a.txt": "hi", "../x": "no"}, []string{"r/a.txt", "../x"})
	es, _, format, err := ReadArchive(p)
	if err != nil || format != "zip" || len(es) != 2 {
		t.Fatalf("%v %s %d", err, format, len(es))
	}
	if !has(Check(es, 100, noLimits), "path-traversal") {
		t.Fatal("traversal in real zip not flagged")
	}
}

func writeTar(t *testing.T, gz bool) string {
	var buf bytes.Buffer
	var w = tarWriter(&buf, gz)
	w.tw.WriteHeader(&tar.Header{Name: "r/", Typeflag: tar.TypeDir, Mode: 0755})
	w.tw.WriteHeader(&tar.Header{Name: "r/a", Typeflag: tar.TypeReg, Mode: 04755, Size: 2})
	w.tw.Write([]byte("hi"))
	w.tw.WriteHeader(&tar.Header{Name: "r/l", Typeflag: tar.TypeSymlink, Linkname: "../../out"})
	w.tw.Close()
	if w.gw != nil {
		w.gw.Close()
	}
	p := filepath.Join(t.TempDir(), "t.tar")
	os.WriteFile(p, buf.Bytes(), 0644)
	return p
}

type tw struct {
	tw *tar.Writer
	gw *gzip.Writer
}

func tarWriter(b *bytes.Buffer, gz bool) tw {
	if gz {
		g := gzip.NewWriter(b)
		return tw{tar.NewWriter(g), g}
	}
	return tw{tar.NewWriter(b), nil}
}

func TestReadTarAndTgz(t *testing.T) {
	for _, gz := range []bool{false, true} {
		p := writeTar(t, gz)
		es, _, format, err := ReadArchive(p)
		if err != nil || len(es) != 3 {
			t.Fatalf("gz=%v: %v %d", gz, err, len(es))
		}
		if (format == "tar.gz") != gz {
			t.Fatalf("format %s", format)
		}
		got := Check(es, 100, noLimits)
		if !has(got, "symlink-escape") || !has(got, "setid") {
			t.Fatalf("gz=%v: %s", gz, codes(got))
		}
	}
}

func TestReadErrors(t *testing.T) {
	d := t.TempDir()
	if _, _, _, err := ReadArchive(filepath.Join(d, "missing.zip")); err == nil {
		t.Error("missing file")
	}
	if _, _, _, err := ReadArchive(d); err == nil {
		t.Error("directory")
	}
	empty := filepath.Join(d, "e")
	os.WriteFile(empty, nil, 0644)
	if _, _, _, err := ReadArchive(empty); err == nil {
		t.Error("empty file")
	}
	junk := filepath.Join(d, "j")
	os.WriteFile(junk, []byte(strings.Repeat("not an archive ", 100)), 0644)
	if _, _, _, err := ReadArchive(junk); err == nil {
		t.Error("junk")
	}
	trunc := filepath.Join(d, "t.zip")
	os.WriteFile(trunc, []byte("PK\x03\x04truncated"), 0644)
	if _, _, _, err := ReadArchive(trunc); err == nil {
		t.Error("truncated zip")
	}
	badgz := filepath.Join(d, "b.gz")
	os.WriteFile(badgz, []byte{0x1f, 0x8b, 0, 0}, 0644)
	if _, _, _, err := ReadArchive(badgz); err == nil {
		t.Error("bad gzip")
	}
}

func TestRunExitCodes(t *testing.T) {
	d := t.TempDir()
	good := writeZip(t, d, map[string]string{"r/a": "x"}, []string{"r/a"})
	var out, errb bytes.Buffer
	if c := run([]string{good}, &out, &errb); c != 0 || !strings.Contains(out.String(), "no problems") {
		t.Fatalf("good: %d %s %s", c, out.String(), errb.String())
	}
	if c := run(nil, &out, &errb); c != 2 {
		t.Errorf("no args: %d", c)
	}
	if c := run([]string{"-max-ratio=-1", good}, &out, &errb); c != 2 {
		t.Errorf("negative: %d", c)
	}
	if c := run([]string{"-bogus"}, &out, &errb); c != 2 {
		t.Errorf("bad flag: %d", c)
	}
	if c := run([]string{filepath.Join(d, "nope")}, &out, &errb); c != 2 {
		t.Errorf("missing: %d", c)
	}

	sub := t.TempDir()
	bad := writeZip(t, sub, map[string]string{"../x": "x"}, []string{"../x"})
	out.Reset()
	if c := run([]string{bad}, &out, &errb); c != 1 || !strings.Contains(out.String(), "path-traversal") {
		t.Fatalf("bad: %d %s", c, out.String())
	}

	// warnings only: exit 0 normally, 1 with -strict
	sub2 := t.TempDir()
	warn := writeZip(t, sub2, map[string]string{"a": "x", "b": "y"}, []string{"a", "b"})
	if c := run([]string{warn}, &out, &errb); c != 0 {
		t.Errorf("warning only: %d", c)
	}
	if c := run([]string{"-strict", warn}, &out, &errb); c != 1 {
		t.Errorf("strict: %d", c)
	}
}

func TestRunJSONAndMultiple(t *testing.T) {
	d := t.TempDir()
	bad := writeZip(t, d, map[string]string{"/abs": "x"}, []string{"/abs"})
	var out, errb bytes.Buffer
	c := run([]string{"-json", bad, filepath.Join(d, "missing")}, &out, &errb)
	if c != 2 {
		t.Fatalf("code %d", c)
	}
	var rs []result
	if err := json.Unmarshal(out.Bytes(), &rs); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if len(rs) != 2 || rs[0].Findings[0].Code != "absolute-path" || rs[1].Error == "" {
		t.Fatalf("%+v", rs)
	}
}
