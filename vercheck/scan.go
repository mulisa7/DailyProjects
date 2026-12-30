package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Source is one place in a project where a version number was found.
type Source struct {
	File    string `json:"file"`
	Field   string `json:"field"`
	Version string `json:"version"`
}

var (
	tomlSection = regexp.MustCompile(`^\s*\[([^\[\]]+)\]\s*(#.*)?$`)
	tomlVersion = regexp.MustCompile(`^\s*version\s*=\s*("([^"]*)"|'([^']*)')\s*(#.*)?$`)
	cfgVersion  = regexp.MustCompile(`^\s*version\s*=\s*(\S.*?)\s*$`)
	pyVersion   = regexp.MustCompile(`^\s*__version__\s*(?::\s*\w+\s*)?=\s*("([^"]*)"|'([^']*)')`)
	yamlVersion = regexp.MustCompile(`^version:\s*("([^"]*)"|'([^']*)'|([^\s#]+))\s*(#.*)?$`)
)

// Normalize makes versions comparable: trims space and a leading v/V.
func Normalize(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > 1 && (v[0] == 'v' || v[0] == 'V') && v[1] >= '0' && v[1] <= '9' {
		v = v[1:]
	}
	return v
}

func readFile(path string) (string, bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	return strings.TrimPrefix(string(b), "\ufeff"), true, nil
}

func pick(m []string, idx ...int) string {
	for _, i := range idx {
		if i < len(m) && m[i] != "" {
			return m[i]
		}
	}
	return ""
}

func scanJSONVersion(dir, name string, lock bool) ([]Source, []string) {
	text, ok, err := readFile(filepath.Join(dir, name))
	if err != nil {
		return nil, []string{fmt.Sprintf("%s: %v", name, err)}
	}
	if !ok {
		return nil, nil
	}
	var doc struct {
		Version  *string `json:"version"`
		Packages map[string]struct {
			Version *string `json:"version"`
		} `json:"packages"`
	}
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return nil, []string{fmt.Sprintf("%s: invalid JSON (%v)", name, err)}
	}
	var out []Source
	if doc.Version != nil && *doc.Version != "" {
		out = append(out, Source{name, "version", *doc.Version})
	}
	if lock {
		if root, ok := doc.Packages[""]; ok && root.Version != nil && *root.Version != "" {
			out = append(out, Source{name, `packages[""].version`, *root.Version})
		}
	}
	return out, nil
}

// scanTOML handles Cargo.toml and pyproject.toml with a line scanner, not a full parser.
func scanTOML(dir, name string, sections map[string]bool) ([]Source, []string) {
	text, ok, err := readFile(filepath.Join(dir, name))
	if err != nil {
		return nil, []string{fmt.Sprintf("%s: %v", name, err)}
	}
	if !ok {
		return nil, nil
	}
	var out []Source
	section := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := tomlSection.FindStringSubmatch(line); m != nil {
			section = strings.TrimSpace(m[1])
			continue
		}
		if !sections[section] {
			continue
		}
		if m := tomlVersion.FindStringSubmatch(line); m != nil {
			out = append(out, Source{name, section + ".version", pick(m, 2, 3)})
		}
	}
	return out, nil
}

func scanSetupCfg(dir string) ([]Source, []string) {
	text, ok, err := readFile(filepath.Join(dir, "setup.cfg"))
	if err != nil {
		return nil, []string{fmt.Sprintf("setup.cfg: %v", err)}
	}
	if !ok {
		return nil, nil
	}
	var out []Source
	section := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := tomlSection.FindStringSubmatch(line); m != nil {
			section = strings.TrimSpace(m[1])
			continue
		}
		if section != "metadata" {
			continue
		}
		if m := cfgVersion.FindStringSubmatch(line); m != nil {
			v := m[1]
			if strings.HasPrefix(v, "attr:") || strings.HasPrefix(v, "file:") {
				continue // read from another file, which is scanned separately
			}
			out = append(out, Source{"setup.cfg", "metadata.version", v})
		}
	}
	return out, nil
}

func scanVersionFile(dir string) ([]Source, []string) {
	for _, name := range []string{"VERSION", "VERSION.txt", "version.txt"} {
		text, ok, err := readFile(filepath.Join(dir, name))
		if err != nil {
			return nil, []string{fmt.Sprintf("%s: %v", name, err)}
		}
		if !ok {
			continue
		}
		first := ""
		for _, l := range strings.Split(text, "\n") {
			if strings.TrimSpace(l) != "" {
				first = strings.TrimSpace(l)
				break
			}
		}
		if first == "" {
			return nil, []string{name + ": file is empty"}
		}
		return []Source{{name, "(whole file)", first}}, nil
	}
	return nil, nil
}

func scanChart(dir string) ([]Source, []string) {
	text, ok, err := readFile(filepath.Join(dir, "Chart.yaml"))
	if err != nil {
		return nil, []string{fmt.Sprintf("Chart.yaml: %v", err)}
	}
	if !ok {
		return nil, nil
	}
	for _, line := range strings.Split(text, "\n") {
		if m := yamlVersion.FindStringSubmatch(strings.TrimRight(line, "\r")); m != nil {
			return []Source{{"Chart.yaml", "version", pick(m, 2, 3, 4)}}, nil
		}
	}
	return nil, nil
}

// scanPython looks for __version__ in __init__.py, _version.py and version.py
// at most two directories below dir (covers pkg/ and src/pkg/).
func scanPython(dir string) ([]Source, []string) {
	var out []Source
	var warns []string
	names := map[string]bool{"__init__.py": true, "_version.py": true, "version.py": true, "__version__.py": true}
	skip := map[string]bool{"node_modules": true, ".git": true, "venv": true, ".venv": true, "tests": true, "test": true, "docs": true, "build": true, "dist": true, "__pycache__": true}
	var walk func(d string, depth int)
	walk = func(d string, depth int) {
		entries, err := os.ReadDir(d)
		if err != nil {
			warns = append(warns, fmt.Sprintf("%s: %v", d, err))
			return
		}
		for _, e := range entries {
			p := filepath.Join(d, e.Name())
			if e.IsDir() {
				if depth < 2 && !skip[e.Name()] && !strings.HasPrefix(e.Name(), ".") && !strings.HasSuffix(e.Name(), ".egg-info") {
					walk(p, depth+1)
				}
				continue
			}
			if !names[e.Name()] {
				continue
			}
			b, err := os.ReadFile(p)
			if err != nil {
				warns = append(warns, fmt.Sprintf("%s: %v", p, err))
				continue
			}
			for _, line := range strings.Split(string(b), "\n") {
				if m := pyVersion.FindStringSubmatch(strings.TrimRight(line, "\r")); m != nil {
					rel, _ := filepath.Rel(dir, p)
					out = append(out, Source{filepath.ToSlash(rel), "__version__", pick(m, 2, 3)})
					break
				}
			}
		}
	}
	walk(dir, 0)
	return out, warns
}

// Scan collects every version declaration it knows about in dir.
func Scan(dir string) ([]Source, []string, error) {
	st, err := os.Stat(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot read %s: %v", dir, err)
	}
	if !st.IsDir() {
		return nil, nil, fmt.Errorf("%s is not a directory", dir)
	}
	var all []Source
	var warns []string
	add := func(s []Source, w []string) {
		all = append(all, s...)
		warns = append(warns, w...)
	}
	add(scanJSONVersion(dir, "package.json", false))
	add(scanJSONVersion(dir, "package-lock.json", true))
	add(scanTOML(dir, "Cargo.toml", map[string]bool{"package": true, "workspace.package": true}))
	add(scanTOML(dir, "pyproject.toml", map[string]bool{"project": true, "tool.poetry": true}))
	add(scanSetupCfg(dir))
	add(scanVersionFile(dir))
	add(scanChart(dir))
	add(scanPython(dir))
	for i := range all {
		if strings.TrimSpace(all[i].Version) == "" {
			warns = append(warns, fmt.Sprintf("%s: %s is empty", all[i].File, all[i].Field))
		}
	}
	return all, warns, nil
}

// Result is the outcome of comparing the sources.
type Result struct {
	Sources    []Source         `json:"sources"`
	Groups     map[string][]int `json:"-"`
	Versions   []string         `json:"versions"`
	Expected   string           `json:"expected,omitempty"`
	Consistent bool             `json:"consistent"`
	Offenders  []Source         `json:"offenders,omitempty"`
}

// Analyze compares normalized versions. If expect is set, every source must equal it;
// otherwise all sources must equal each other.
func Analyze(src []Source, expect string) Result {
	r := Result{Sources: src, Groups: map[string][]int{}, Expected: expect}
	for i, s := range src {
		n := Normalize(s.Version)
		r.Groups[n] = append(r.Groups[n], i)
	}
	for v := range r.Groups {
		r.Versions = append(r.Versions, v)
	}
	sort.Strings(r.Versions)
	if expect != "" {
		want := Normalize(expect)
		for _, s := range src {
			if Normalize(s.Version) != want {
				r.Offenders = append(r.Offenders, s)
			}
		}
		r.Consistent = len(r.Offenders) == 0
		return r
	}
	r.Consistent = len(r.Versions) <= 1
	if !r.Consistent {
		// the majority version is treated as the reference; ties list everything
		best, bestN, tie := "", 0, false
		for v, idx := range r.Groups {
			if len(idx) > bestN {
				best, bestN, tie = v, len(idx), false
			} else if len(idx) == bestN {
				tie = true
			}
		}
		for _, s := range src {
			if tie || Normalize(s.Version) != best {
				r.Offenders = append(r.Offenders, s)
			}
		}
	}
	return r
}
