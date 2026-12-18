package aliasbook

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Entry is one alias or shell function found in a config file.
type Entry struct {
	Name string
	Kind string // "alias" or "function"
	Body string
	Desc string
	File string
	Line int
}

var (
	aliasRe = regexp.MustCompile(`^(?:export\s+)?alias\s+(?:-g\s+)?([A-Za-z0-9_.:+@%-]+)=(.*)$`)
	fishAl  = regexp.MustCompile(`^alias\s+([A-Za-z0-9_.-]+)\s+(.+)$`)
	funcRe1 = regexp.MustCompile(`^function\s+([A-Za-z0-9_.:+@-]+)\s*(?:\(\s*\))?\s*\{?(.*)$`)
	funcRe2 = regexp.MustCompile(`^([A-Za-z0-9_.:+@-]+)\s*\(\s*\)\s*\{?(.*)$`)
)

// Parse reads shell config text and returns the aliases and functions in it.
// A comment on the line(s) directly above an entry, or a trailing comment
// after an alias, becomes its description.
func Parse(r io.Reader, file string) ([]Entry, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	var out []Entry
	var pending []string
	n := 0
	for sc.Scan() {
		n++
		raw := sc.Text()
		line := strings.TrimSpace(raw)
		if line == "" {
			pending = nil
			continue
		}
		if strings.HasPrefix(line, "#") {
			if strings.HasPrefix(line, "#!") && n == 1 {
				continue
			}
			pending = append(pending, strings.TrimSpace(strings.TrimLeft(line, "#")))
			continue
		}
		desc := strings.Join(pending, " ")
		pending = nil
		if m := aliasRe.FindStringSubmatch(line); m != nil {
			body, trail := splitValue(m[2])
			if trail != "" {
				desc = trail
			}
			out = append(out, Entry{m[1], "alias", body, desc, file, n})
		} else if m := fishAl.FindStringSubmatch(line); m != nil {
			body, trail := splitValue(m[2])
			if trail != "" {
				desc = trail
			}
			out = append(out, Entry{m[1], "alias", body, desc, file, n})
		} else if m := funcRe1.FindStringSubmatch(line); m != nil {
			out = append(out, Entry{m[1], "function", strings.TrimSpace(strings.Trim(m[2], "{} ")), desc, file, n})
		} else if m := funcRe2.FindStringSubmatch(line); m != nil {
			out = append(out, Entry{m[1], "function", strings.TrimSpace(strings.Trim(m[2], "{} ")), desc, file, n})
		}
	}
	return out, sc.Err()
}

// splitValue unquotes the right-hand side of an alias and returns any
// trailing "# comment" separately.
func splitValue(s string) (body, comment string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}
	q := s[0]
	if q == '\'' || q == '"' {
		end := strings.IndexByte(s[1:], q)
		if end >= 0 {
			body = s[1 : 1+end]
			rest := strings.TrimSpace(s[2+end:])
			if strings.HasPrefix(rest, "#") {
				comment = strings.TrimSpace(strings.TrimLeft(rest, "#"))
			}
			return body, comment
		}
		return s[1:], ""
	}
	if i := strings.Index(s, " #"); i >= 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(strings.TrimLeft(s[i+1:], "# "))
	}
	return s, ""
}

// DefaultFiles lists the usual places aliases live, relative to home.
func DefaultFiles(home string) []string {
	names := []string{".bashrc", ".bash_aliases", ".bash_profile", ".zshrc", ".zsh_aliases", ".profile", ".config/fish/config.fish"}
	var out []string
	for _, n := range names {
		out = append(out, filepath.Join(home, n))
	}
	return out
}

// LoadFiles parses every readable file. Missing files are skipped only when
// skipMissing is set (used for the default list); otherwise they are errors.
func LoadFiles(paths []string, skipMissing bool) ([]Entry, []string, error) {
	var all []Entry
	var used []string
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			if skipMissing && os.IsNotExist(err) {
				continue
			}
			return nil, nil, err
		}
		es, err := Parse(f, p)
		f.Close()
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", p, err)
		}
		used = append(used, p)
		all = append(all, es...)
	}
	return all, used, nil
}

// Search returns entries matching every term (case-insensitive) in the name,
// body or description, best matches first.
func Search(entries []Entry, terms []string) []Entry {
	type scored struct {
		e Entry
		s int
	}
	var res []scored
	for _, e := range entries {
		score := 0
		ok := true
		for _, t := range terms {
			t = strings.ToLower(t)
			switch {
			case strings.ToLower(e.Name) == t:
				score += 10
			case strings.Contains(strings.ToLower(e.Name), t):
				score += 6
			case strings.Contains(strings.ToLower(e.Desc), t):
				score += 3
			case strings.Contains(strings.ToLower(e.Body), t):
				score += 2
			default:
				ok = false
			}
		}
		if ok {
			res = append(res, scored{e, score})
		}
	}
	sort.SliceStable(res, func(i, j int) bool { return res[i].s > res[j].s })
	out := make([]Entry, len(res))
	for i, r := range res {
		out[i] = r.e
	}
	return out
}

// Problem is one finding from Check.
type Problem struct {
	Kind    string
	Message string
}

// LookPath finds an executable; replaceable in tests.
type LookPath func(string) (string, error)

// Check reports duplicate definitions, aliases that hide a real program, and
// aliases whose first word is neither a program nor another alias/function.
func Check(entries []Entry, look LookPath) []Problem {
	var probs []Problem
	defined := map[string]bool{}
	byName := map[string][]Entry{}
	for _, e := range entries {
		defined[e.Name] = true
		byName[e.Name] = append(byName[e.Name], e)
	}
	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		es := byName[n]
		if len(es) > 1 {
			var locs []string
			for _, e := range es {
				locs = append(locs, fmt.Sprintf("%s:%d", e.File, e.Line))
			}
			same := true
			for _, e := range es[1:] {
				if e.Body != es[0].Body {
					same = false
				}
			}
			kind := "duplicate"
			msg := fmt.Sprintf("%q defined %d times (%s)", n, len(es), strings.Join(locs, ", "))
			if !same {
				kind = "conflict"
				msg += " with different bodies; the last one wins"
			}
			probs = append(probs, Problem{kind, msg})
		}
		if p, err := look(n); err == nil {
			e := es[len(es)-1]
			first := firstWord(e.Body)
			if e.Kind == "alias" && first == n {
				continue // ls='ls --color' style wrapper, intentional
			}
			probs = append(probs, Problem{"shadow", fmt.Sprintf("%q (%s:%d) hides %s", n, e.File, e.Line, p)})
		}
	}
	for _, e := range entries {
		if e.Kind != "alias" {
			continue
		}
		w := firstWord(e.Body)
		if w == "" || strings.ContainsAny(w, "$`\\/~(") || strings.Contains(w, "=") || defined[w] || builtins[w] {
			continue
		}
		if _, err := look(w); err != nil {
			probs = append(probs, Problem{"missing", fmt.Sprintf("alias %q (%s:%d) runs %q, which was not found", e.Name, e.File, e.Line, w)})
		}
	}
	return probs
}

var builtins = map[string]bool{"cd": true, "echo": true, "export": true, "source": true, ".": true, "eval": true, "exec": true, "type": true, "set": true, "unset": true, "printf": true, "builtin": true, "command": true, "sudo": true, "pwd": true, "history": true, "exit": true, "clear": true, "test": true, "[": true, "alias": true, "read": true, "ulimit": true, "umask": true, "jobs": true, "fg": true, "bg": true, "pushd": true, "popd": true, "dirs": true, "which": true, "env": true, "time": true, "nohup": true}

func firstWord(body string) string {
	f := strings.Fields(body)
	for _, w := range f {
		if strings.Contains(w, "=") && !strings.HasPrefix(w, "=") && !strings.ContainsAny(w[:strings.Index(w, "=")], "/$") {
			continue // VAR=value prefix
		}
		return w
	}
	return ""
}

// DefaultLook uses the real PATH.
func DefaultLook(name string) (string, error) { return exec.LookPath(name) }

// Format renders one entry as a line or two.
func Format(e Entry, verbose bool) string {
	body := e.Body
	if body == "" {
		body = "(multi-line)"
	}
	s := fmt.Sprintf("%-16s %-8s %s", e.Name, e.Kind, body)
	if e.Desc != "" {
		s += "\n" + strings.Repeat(" ", 17) + "# " + e.Desc
	}
	if verbose {
		s += fmt.Sprintf("\n%s[%s:%d]", strings.Repeat(" ", 17), e.File, e.Line)
	}
	return s
}
