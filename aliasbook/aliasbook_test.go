package aliasbook

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `#!/bin/bash
# list files nicely
alias ll='ls -alF'
alias gs="git status" # short status
alias ..=cd\ ..

# make a dir and enter it
mkcd() {
  mkdir -p "$1" && cd "$1"
}
function gp { git push; }
export alias_notes=1
not an alias line
`

func parse(t *testing.T, s string) []Entry {
	t.Helper()
	e, err := Parse(strings.NewReader(s), "t")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestParseNormal(t *testing.T) {
	e := parse(t, sample)
	if len(e) != 5 {
		t.Fatalf("got %d entries: %+v", len(e), e)
	}
	if e[0].Name != "ll" || e[0].Body != "ls -alF" || e[0].Desc != "list files nicely" || e[0].Line != 3 {
		t.Errorf("ll wrong: %+v", e[0])
	}
	if e[1].Body != "git status" || e[1].Desc != "short status" {
		t.Errorf("gs wrong: %+v", e[1])
	}
	if e[3].Name != "mkcd" || e[3].Kind != "function" || e[3].Desc != "make a dir and enter it" {
		t.Errorf("mkcd wrong: %+v", e[3])
	}
	if e[4].Name != "gp" || e[4].Body != "git push;" {
		t.Errorf("gp wrong: %+v", e[4])
	}
}

func TestParseEmptyAndJunk(t *testing.T) {
	if e := parse(t, ""); len(e) != 0 {
		t.Error("empty input should give nothing")
	}
	if e := parse(t, "\n\n# only comment\nexport A=1\n"); len(e) != 0 {
		t.Errorf("unexpected %+v", e)
	}
	if e := parse(t, "alias x="); len(e) != 1 || e[0].Body != "" {
		t.Errorf("empty alias: %+v", e)
	}
	if e := parse(t, "alias x='unterminated"); len(e) != 1 || e[0].Body != "unterminated" {
		t.Errorf("unterminated: %+v", e)
	}
}

func TestBlankLineDropsComment(t *testing.T) {
	e := parse(t, "# stray\n\nalias a='b'\n")
	if e[0].Desc != "" {
		t.Errorf("desc should be empty, got %q", e[0].Desc)
	}
}

func TestFish(t *testing.T) {
	e := parse(t, "alias ll 'ls -l'\nfunction greet\n  echo hi\nend\n")
	if len(e) != 2 || e[0].Name != "ll" || e[1].Name != "greet" {
		t.Errorf("%+v", e)
	}
}

func TestSearch(t *testing.T) {
	e := parse(t, sample)
	r := Search(e, []string{"git"})
	if len(r) != 2 {
		t.Fatalf("got %+v", r)
	}
	r = Search(e, []string{"GIT", "push"})
	if len(r) != 1 || r[0].Name != "gp" {
		t.Errorf("%+v", r)
	}
	r = Search(e, []string{"enter"}) // via description
	if len(r) != 1 || r[0].Name != "mkcd" {
		t.Errorf("%+v", r)
	}
	if len(Search(e, []string{"zzz"})) != 0 {
		t.Error("expected none")
	}
	if len(Search(nil, []string{"a"})) != 0 {
		t.Error("nil entries")
	}
	r = Search(e, []string{"ll"})
	if r[0].Name != "ll" {
		t.Error("exact name should rank first")
	}
}

func fakeLook(have ...string) LookPath {
	return func(n string) (string, error) {
		for _, h := range have {
			if h == n {
				return "/usr/bin/" + n, nil
			}
		}
		return "", errors.New("nf")
	}
}

func kinds(p []Problem) string {
	var k []string
	for _, x := range p {
		k = append(k, x.Kind)
	}
	return strings.Join(k, ",")
}

func TestCheck(t *testing.T) {
	e := parse(t, "alias a='git one'\nalias a='git two'\nalias b='git x'\nalias b='git x'\nalias grep='grep --color'\nalias find='fd'\nalias z='nosuchtool -v'\nalias y='FOO=1 git log'\nalias w='/opt/bin/tool'\nalias q='cd /tmp'\n")
	p := Check(e, fakeLook("grep", "find", "fd", "git"))
	got := kinds(p)
	for _, want := range []string{"conflict", "duplicate", "shadow", "missing"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s (%+v)", want, got, p)
		}
	}
	if strings.Count(got, "shadow") != 1 { // find shadowed, grep wrapper not
		t.Errorf("shadow count: %+v", p)
	}
	if strings.Count(got, "missing") != 1 {
		t.Errorf("missing count: %+v", p)
	}
}

func TestCheckAliasToFunctionOK(t *testing.T) {
	e := parse(t, "mkcd() { mkdir \"$1\"; }\nalias mk='mkcd'\n")
	if p := Check(e, fakeLook("mkdir")); len(p) != 0 {
		t.Errorf("%+v", p)
	}
}

func TestCheckEmpty(t *testing.T) {
	if p := Check(nil, fakeLook()); len(p) != 0 {
		t.Error("expected none")
	}
}

func TestLoadFiles(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "rc")
	os.WriteFile(p, []byte(sample), 0o644)
	e, used, err := LoadFiles([]string{p, filepath.Join(d, "nope")}, true)
	if err != nil || len(used) != 1 || len(e) != 5 {
		t.Fatalf("%v %v %d", err, used, len(e))
	}
	if _, _, err := LoadFiles([]string{filepath.Join(d, "nope")}, false); err == nil {
		t.Error("expected error for missing explicit file")
	}
}

func TestFormat(t *testing.T) {
	s := Format(Entry{Name: "ll", Kind: "alias", Body: "ls -l", Desc: "list", File: "f", Line: 2}, true)
	if !strings.Contains(s, "# list") || !strings.Contains(s, "[f:2]") {
		t.Error(s)
	}
}

func TestDefaultFiles(t *testing.T) {
	f := DefaultFiles("/h")
	if len(f) == 0 || f[0] != "/h/.bashrc" {
		t.Error(f)
	}
}
