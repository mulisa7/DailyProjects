package main

import (
	"os"
	"path/filepath"
	"testing"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	d := t.TempDir()
	o, _ := os.Create(filepath.Join(d, "o"))
	e, _ := os.Create(filepath.Join(d, "e"))
	code := run(args, o, e)
	o.Close()
	e.Close()
	ob, _ := os.ReadFile(o.Name())
	eb, _ := os.ReadFile(e.Name())
	return code, string(ob), string(eb)
}

func rc(t *testing.T, body string) string {
	p := filepath.Join(t.TempDir(), "rc")
	os.WriteFile(p, []byte(body), 0o644)
	return p
}

func TestCLI(t *testing.T) {
	p := rc(t, "# status\nalias gs='git status'\nalias gs='git st'\n")
	if c, o, _ := runCLI(t, "-f", p, "list"); c != 0 || o == "" {
		t.Errorf("list %d %q", c, o)
	}
	if c, _, _ := runCLI(t, "-f", p, "search", "status"); c != 0 {
		t.Error("search hit")
	}
	if c, _, _ := runCLI(t, "-f", p, "search", "nothing"); c != 1 {
		t.Error("search miss should be 1")
	}
	if c, o, _ := runCLI(t, "-f", p, "check"); c != 1 || o == "" {
		t.Errorf("check %d %q", c, o)
	}
}

func TestCLIErrors(t *testing.T) {
	p := rc(t, "")
	if c, _, _ := runCLI(t); c != 2 {
		t.Error("no args")
	}
	if c, _, _ := runCLI(t, "-f", "/no/such/file", "list"); c != 2 {
		t.Error("missing file")
	}
	if c, _, _ := runCLI(t, "-f", p, "bogus"); c != 2 {
		t.Error("bogus cmd")
	}
	if c, _, _ := runCLI(t, "-f", p, "search"); c != 2 {
		t.Error("search no term")
	}
	if c, o, _ := runCLI(t, "-f", p, "list"); c != 0 || o == "" {
		t.Error("empty list should explain itself")
	}
	if c, o, _ := runCLI(t, "-f", p, "check"); c != 0 || o == "" {
		t.Error("empty check ok")
	}
}
