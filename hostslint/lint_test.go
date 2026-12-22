package main

import (
	"bytes"
	"strings"
	"testing"
)

func lint(t *testing.T, s string) *Result {
	t.Helper()
	r, err := Lint(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func codes(r *Result) []string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Code)
	}
	return out
}

func has(r *Result, code string, line int) bool {
	for _, f := range r.Findings {
		if f.Code == code && f.Line == line {
			return true
		}
	}
	return false
}

const base = "127.0.0.1 localhost\n::1 localhost\n"

func TestCleanFile(t *testing.T) {
	r := lint(t, "# comment\n"+base+"192.168.1.10 nas.lan nas  # my nas\n10.0.0.1\tgw\n")
	if len(r.Findings) != 0 {
		t.Fatalf("expected clean, got %v", r.Findings)
	}
	if len(r.Entries) != 4 {
		t.Fatalf("entries = %d", len(r.Entries))
	}
}

func TestBadIP(t *testing.T) {
	r := lint(t, base+"999.1.1.1 foo\n300.1.1 bar\nnot-an-ip baz\n")
	for _, l := range []int{3, 4, 5} {
		if !has(r, "bad-ip", l) {
			t.Errorf("line %d: no bad-ip in %v", l, r.Findings)
		}
	}
}

func TestNoNames(t *testing.T) {
	r := lint(t, base+"10.0.0.5\n10.0.0.6   # nothing here\n")
	if !has(r, "no-names", 3) || !has(r, "no-names", 4) {
		t.Fatalf("got %v", r.Findings)
	}
}

func TestBadHostnames(t *testing.T) {
	cases := []string{"-bad.example", "bad-.example", "a..b", ".lead", "sp@ce", "dé.example", strings.Repeat("a", 64) + ".com", strings.Repeat("a.", 130) + "com"}
	for _, c := range cases {
		r := lint(t, base+"10.0.0.1 "+c+"\n")
		if !has(r, "bad-name", 3) {
			t.Errorf("%q not rejected: %v", c, r.Findings)
		}
	}
}

func TestValidHostnames(t *testing.T) {
	for _, c := range []string{"a", "example.com", "host-1.sub.example.org", "EXAMPLE.com", "example.com.", "1abc.io", strings.Repeat("a", 63)} {
		if ok, why := ValidHostname(c); !ok {
			t.Errorf("%q rejected: %s", c, why)
		}
	}
	if ok, _ := ValidHostname(""); ok {
		t.Error("empty accepted")
	}
	if ok, _ := ValidHostname("."); ok {
		t.Error("dot accepted")
	}
}

func TestUnderscoreWarnsButKept(t *testing.T) {
	r := lint(t, base+"10.0.0.1 my_service\n")
	if !has(r, "underscore", 3) {
		t.Fatalf("got %v", r.Findings)
	}
	if has(r, "bad-name", 3) {
		t.Fatal("underscore should be a warning only")
	}
}

func TestIPAsName(t *testing.T) {
	r := lint(t, base+"myhost 10.0.0.1\n10.0.0.2 10.0.0.3\n")
	if !has(r, "bad-ip", 3) {
		t.Errorf("swapped columns should be bad-ip: %v", r.Findings)
	}
	if !has(r, "ip-as-name", 4) {
		t.Errorf("ip-as-name missing: %v", r.Findings)
	}
}

func TestExactDuplicateAndCase(t *testing.T) {
	r := lint(t, base+"10.0.0.1 web\n10.0.0.1 WEB\n")
	if !has(r, "duplicate", 4) {
		t.Fatalf("got %v", r.Findings)
	}
}

func TestDuplicateInLine(t *testing.T) {
	r := lint(t, base+"10.0.0.1 web web.lan web\n")
	if !has(r, "dup-in-line", 3) {
		t.Fatalf("got %v", r.Findings)
	}
}

func TestConflict(t *testing.T) {
	r := lint(t, base+"10.0.0.1 db\n10.0.0.2 db\n")
	if !has(r, "conflict", 4) {
		t.Fatalf("got %v", r.Findings)
	}
}

func TestNoConflictAcrossFamilies(t *testing.T) {
	r := lint(t, base+"10.0.0.1 web\nfd00::1 web\n")
	for _, f := range r.Findings {
		if f.Code == "conflict" {
			t.Fatalf("v4/v6 pair flagged: %v", f)
		}
	}
}

func TestConflictReportedOncePerLine(t *testing.T) {
	r := lint(t, base+"10.0.0.1 db\n10.0.0.2 db\n10.0.0.3 db\n")
	n := 0
	for _, f := range r.Findings {
		if f.Code == "conflict" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("conflicts = %d, want 2: %v", n, r.Findings)
	}
}

func TestSplitIP(t *testing.T) {
	r := lint(t, base+"10.0.0.1 a\n10.0.0.2 b\n10.0.0.1 c\n")
	if !has(r, "split-ip", 5) {
		t.Fatalf("got %v", r.Findings)
	}
}

func TestBlockListZeroAddrNotSplit(t *testing.T) {
	r := lint(t, base+"0.0.0.0 ads.example\n0.0.0.0 track.example\n")
	if len(r.Findings) != 0 {
		t.Fatalf("got %v", r.Findings)
	}
}

func TestMissingLocalhost(t *testing.T) {
	r := lint(t, "10.0.0.1 web\n")
	if !has(r, "no-localhost", 0) || !has(r, "no-localhost6", 0) {
		t.Fatalf("got %v", codes(r))
	}
	r = lint(t, "127.0.0.1 localhost\n10.0.0.1 web\n")
	if has(r, "no-localhost", 0) || !has(r, "no-localhost6", 0) {
		t.Fatalf("got %v", codes(r))
	}
}

func TestEmptyAndCommentOnly(t *testing.T) {
	for _, in := range []string{"", "\n\n", "# just a comment\n   \n"} {
		r := lint(t, in)
		if len(r.Findings) != 0 || len(r.Entries) != 0 {
			t.Errorf("%q: %v", in, r.Findings)
		}
	}
}

func TestCRLFAndBOM(t *testing.T) {
	r := lint(t, "\ufeff127.0.0.1 localhost\r\n::1 localhost\r\n10.0.0.1 web\r\n")
	if len(r.Findings) != 0 {
		t.Fatalf("got %v", r.Findings)
	}
}

func TestIPv6ZoneAndCompression(t *testing.T) {
	r := lint(t, base+"fe80::1%lo0 router\n2001:db8::1 v6host\n")
	if len(r.Findings) != 0 {
		t.Fatalf("got %v", r.Findings)
	}
}

func TestCommentOnlyAfterAddress(t *testing.T) {
	r := lint(t, base+"10.0.0.1 #web\n")
	if !has(r, "no-names", 3) {
		t.Fatalf("got %v", r.Findings)
	}
}

func TestFindingsSortedByLine(t *testing.T) {
	r := lint(t, "bad foo\n"+"10.0.0.1 a\n10.0.0.1 a\n")
	last := -1
	for _, f := range r.Findings {
		if f.Line < last {
			t.Fatalf("unsorted: %v", r.Findings)
		}
		last = f.Line
	}
}

// ---- CLI ----

func runCLI(stdin string, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func TestCLIClean(t *testing.T) {
	code, out, _ := runCLI(base, "-")
	if code != 0 || !strings.Contains(out, "2 entries, 0 errors, 0 warnings") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestCLIErrorExit(t *testing.T) {
	code, out, _ := runCLI(base+"zzz foo\n", "-")
	if code != 1 || !strings.Contains(out, "<stdin>:3: error [bad-ip]") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestCLIWarningsOnlyAndStrict(t *testing.T) {
	in := base + "10.0.0.1 a\n10.0.0.1 a\n"
	if code, _, _ := runCLI(in, "-"); code != 0 {
		t.Errorf("warnings alone should exit 0, got %d", code)
	}
	if code, _, _ := runCLI(in, "-strict", "-"); code != 1 {
		t.Errorf("strict should exit 1, got %d", code)
	}
}

func TestCLIMissingFile(t *testing.T) {
	code, _, errs := runCLI("", "/definitely/not/here/hosts")
	if code != 2 || !strings.Contains(errs, "hostslint:") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestCLIBadFlag(t *testing.T) {
	if code, _, _ := runCLI("", "-nope"); code != 2 {
		t.Fatalf("code=%d", code)
	}
}

func TestCLIEmptyInput(t *testing.T) {
	code, out, _ := runCLI("", "-")
	if code != 0 || !strings.Contains(out, "no host entries found") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestCLIQuiet(t *testing.T) {
	_, out, _ := runCLI(base, "-q", "-")
	if out != "" {
		t.Fatalf("out=%q", out)
	}
}

func TestCLIDirectoryIsIOError(t *testing.T) {
	code, _, _ := runCLI("", t.TempDir())
	if code != 2 {
		t.Fatalf("code=%d", code)
	}
}

func TestLongLineHandled(t *testing.T) {
	r := lint(t, base+"10.0.0.1 "+strings.Repeat("a", 100000)+"\n")
	if !has(r, "bad-name", 3) {
		t.Fatalf("got %v", codes(r))
	}
}
