package main

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// Entry is the format independent view of one archive member.
type Entry struct {
	Name   string
	Kind   string // file, dir, symlink, hardlink, device, other
	Target string // link target for symlink and hardlink
	Size   int64  // declared uncompressed size
	Mode   uint32 // unix permission bits plus setuid/setgid/sticky as 04000/02000/01000
}

type Severity string

const (
	Error Severity = "error"
	Warn  Severity = "warning"
)

type Finding struct {
	Severity Severity `json:"severity"`
	Code     string   `json:"code"`
	Entry    string   `json:"entry"`
	Message  string   `json:"message"`
}

type Limits struct {
	MaxEntries int
	MaxTotal   int64   // bytes declared uncompressed
	MaxRatio   float64 // declared uncompressed / archive size
}

// normalize converts backslashes so that names written by Windows tools are
// judged the way a Windows extractor would judge them.
func normalize(name string) string {
	return strings.ReplaceAll(name, "\\", "/")
}

func hasDriveLetter(n string) bool {
	return len(n) >= 2 && n[1] == ':' &&
		((n[0] >= 'a' && n[0] <= 'z') || (n[0] >= 'A' && n[0] <= 'Z'))
}

// escapes reports whether joining rel onto base (a relative dir, may be "")
// lands outside the extraction root.
func escapes(base, rel string) bool {
	if strings.HasPrefix(rel, "/") || hasDriveLetter(rel) {
		return true
	}
	depth := 0
	for _, p := range strings.Split(base+"/"+rel, "/") {
		switch p {
		case "", ".":
		case "..":
			depth--
			if depth < 0 {
				return true
			}
		default:
			depth++
		}
	}
	return false
}

func topLevel(n string) string {
	n = strings.TrimPrefix(n, "./")
	n = strings.TrimLeft(n, "/")
	if i := strings.Index(n, "/"); i >= 0 {
		return n[:i]
	}
	return n
}

// Check runs every rule over the entries. archiveSize is the size of the
// archive file on disk and is used for the ratio check.
func Check(entries []Entry, archiveSize int64, lim Limits) []Finding {
	var out []Finding
	add := func(s Severity, code, name, msg string, a ...any) {
		out = append(out, Finding{s, code, name, fmt.Sprintf(msg, a...)})
	}

	if len(entries) == 0 {
		add(Warn, "empty", "", "archive contains no entries")
		return out
	}

	var total int64
	seen := map[string]string{}
	tops := map[string]bool{}

	for _, e := range entries {
		n := normalize(e.Name)
		total += e.Size

		if e.Name == "" {
			add(Error, "empty-name", e.Name, "entry has an empty name")
			continue
		}
		if strings.ContainsAny(e.Name, "\x00\r\n") || hasControl(e.Name) {
			add(Warn, "control-char", printable(e.Name), "name contains control characters")
		}
		if strings.HasPrefix(n, "/") || hasDriveLetter(n) {
			add(Error, "absolute-path", e.Name, "absolute path, would be written outside the target folder")
		} else if escapes("", n) {
			add(Error, "path-traversal", e.Name, "'..' components climb out of the target folder")
		}
		if n != e.Name && strings.Contains(e.Name, "\\") && escapes("", n) {
			add(Warn, "backslash-path", e.Name, "uses backslashes; Windows extractors treat them as separators")
		}

		switch e.Kind {
		case "symlink":
			t := normalize(e.Target)
			dir := path.Dir(strings.TrimRight(n, "/"))
			if dir == "." {
				dir = ""
			}
			if e.Target == "" {
				add(Warn, "empty-link", e.Name, "symbolic link with an empty target")
			} else if escapes(dir, t) {
				add(Error, "symlink-escape", e.Name, "symbolic link points outside the target folder: %s", e.Target)
			}
		case "hardlink":
			t := normalize(e.Target)
			if escapes("", t) {
				add(Error, "hardlink-escape", e.Name, "hard link points outside the target folder: %s", e.Target)
			}
		case "device":
			add(Error, "device-file", e.Name, "device, fifo or socket entry")
		}

		if e.Mode&04000 != 0 || e.Mode&02000 != 0 {
			add(Warn, "setid", e.Name, "setuid or setgid bit is set (mode %04o)", e.Mode&07777)
		}

		clean := strings.ToLower(strings.Trim(path.Clean("/"+n), "/"))
		if clean != "" && e.Kind != "dir" {
			if prev, ok := seen[clean]; ok {
				if prev == e.Name {
					add(Warn, "duplicate", e.Name, "same name appears more than once; the later entry wins or the extractor fails")
				} else {
					add(Warn, "case-clash", e.Name, "differs only by case from %q; one overwrites the other on Windows and macOS", prev)
				}
			} else {
				seen[clean] = e.Name
			}
		}
		if t := topLevel(n); t != "" && t != "." {
			tops[t] = true
		}
	}

	if lim.MaxEntries > 0 && len(entries) > lim.MaxEntries {
		add(Warn, "many-entries", "", "%d entries, limit is %d", len(entries), lim.MaxEntries)
	}
	if lim.MaxTotal > 0 && total > lim.MaxTotal {
		add(Warn, "large-total", "", "declares %s uncompressed, limit is %s", HumanSize(total), HumanSize(lim.MaxTotal))
	}
	if lim.MaxRatio > 0 && archiveSize > 0 {
		r := float64(total) / float64(archiveSize)
		if r > lim.MaxRatio {
			add(Warn, "high-ratio", "", "expands %.0fx (%s from %s), limit is %.0fx; possible decompression bomb", r, HumanSize(total), HumanSize(archiveSize), lim.MaxRatio)
		}
	}
	if len(tops) > 1 {
		names := make([]string, 0, len(tops))
		for k := range tops {
			names = append(names, k)
		}
		sort.Strings(names)
		if len(names) > 3 {
			names = append(names[:3], "...")
		}
		add(Warn, "no-root-folder", "", "%d top level entries (%s); extracting will scatter files into the current folder", len(tops), strings.Join(names, ", "))
	}
	return out
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '?'
		}
		return r
	}, s)
}

func HumanSize(n int64) string {
	const u = "KMGT"
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	f := float64(n)
	i := -1
	for f >= 1024 && i < len(u)-1 {
		f /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %ciB", f, u[i])
}
