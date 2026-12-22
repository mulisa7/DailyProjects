package main

import (
	"bufio"
	"fmt"
	"io"
	"net/netip"
	"sort"
	"strings"
)

// Severity of a finding.
type Severity int

const (
	Warning Severity = iota
	Error
)

func (s Severity) String() string {
	if s == Error {
		return "error"
	}
	return "warning"
}

// Finding is one problem reported against a line of a hosts file.
type Finding struct {
	Line     int
	Severity Severity
	Code     string
	Message  string
}

// Entry is one parsed, valid-looking hosts line.
type Entry struct {
	Line  int
	Addr  netip.Addr
	Names []string // lower-cased
}

// Result holds everything learned from one hosts file.
type Result struct {
	Entries  []Entry
	Findings []Finding
	Lines    int
}

func (r *Result) add(line int, sev Severity, code, format string, args ...any) {
	r.Findings = append(r.Findings, Finding{line, sev, code, fmt.Sprintf(format, args...)})
}

// Counts returns the number of errors and warnings.
func (r *Result) Counts() (errs, warns int) {
	for _, f := range r.Findings {
		if f.Severity == Error {
			errs++
		} else {
			warns++
		}
	}
	return
}

// ValidHostname checks a name against RFC 952/1123 rules: labels of 1-63
// letters, digits or hyphens, not starting or ending with a hyphen, at most
// 253 characters in total. A single trailing dot is tolerated. The second
// return value is a reason when the name is invalid.
func ValidHostname(name string) (bool, string) {
	n := strings.TrimSuffix(name, ".")
	if n == "" {
		return false, "empty name"
	}
	if len(n) > 253 {
		return false, "longer than 253 characters"
	}
	for _, label := range strings.Split(n, ".") {
		if label == "" {
			return false, "empty label (two dots in a row or a leading dot)"
		}
		if len(label) > 63 {
			return false, fmt.Sprintf("label %q is longer than 63 characters", label)
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false, fmt.Sprintf("label %q starts or ends with a hyphen", label)
		}
		for _, c := range label {
			ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-'
			if !ok {
				return false, fmt.Sprintf("character %q is not allowed", c)
			}
		}
	}
	return true, ""
}

// Lint reads a hosts file and returns everything it found.
func Lint(r io.Reader) (*Result, error) {
	res := &Result{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)

	type seen struct {
		line int
		addr netip.Addr
	}
	exact := map[string]int{}           // "addr name" -> first line
	nameAddr := map[string][]seen{}     // name -> first mapping per family
	addrLines := map[netip.Addr][]int{} // addr -> lines
	n := 0

	for sc.Scan() {
		n++
		text := sc.Text()
		if n == 1 {
			text = strings.TrimPrefix(text, "\ufeff")
		}
		if i := strings.IndexByte(text, '#'); i >= 0 {
			text = text[:i]
		}
		fields := strings.Fields(text)
		if len(fields) == 0 {
			continue
		}
		addrText := fields[0]
		// Zone ids such as fe80::1%lo0 are legal in hosts files.
		addr, err := netip.ParseAddr(addrText)
		if err != nil {
			res.add(n, Error, "bad-ip", "%q is not a valid IP address", addrText)
			continue
		}
		if len(fields) == 1 {
			res.add(n, Error, "no-names", "address %s has no hostnames", addrText)
			continue
		}
		e := Entry{Line: n, Addr: addr}
		inLine := map[string]bool{}
		for _, raw := range fields[1:] {
			check := raw
			if strings.Contains(raw, "_") {
				check = strings.ReplaceAll(raw, "_", "-")
			}
			if ok, why := ValidHostname(check); !ok {
				res.add(n, Error, "bad-name", "invalid hostname %q: %s", raw, why)
				continue
			}
			if check != raw {
				res.add(n, Warning, "underscore", "hostname %q contains an underscore, which is not valid in a hostname and breaks some tools", raw)
			}
			if _, err := netip.ParseAddr(raw); err == nil {
				res.add(n, Warning, "ip-as-name", "hostname %q looks like an IP address; the columns may be swapped", raw)
			}
			name := strings.ToLower(strings.TrimSuffix(raw, "."))
			if inLine[name] {
				res.add(n, Warning, "dup-in-line", "hostname %q is listed twice on this line", raw)
				continue
			}
			inLine[name] = true
			key := addr.String() + " " + name
			if first, ok := exact[key]; ok {
				res.add(n, Warning, "duplicate", "%s -> %s already defined on line %d", name, addr, first)
				continue
			}
			exact[key] = n
			e.Names = append(e.Names, name)
			conflict := false
			for _, s := range nameAddr[name] {
				if s.addr.Is4() == addr.Is4() && s.addr != addr {
					res.add(n, Warning, "conflict", "%s maps to %s here but to %s on line %d; the resolver uses the first one", name, addr, s.addr, s.line)
					conflict = true
					break
				}
			}
			if !conflict {
				nameAddr[name] = append(nameAddr[name], seen{n, addr})
			}
		}
		if len(e.Names) > 0 {
			res.Entries = append(res.Entries, e)
			addrLines[addr] = append(addrLines[addr], n)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	res.Lines = n

	// The same address on several lines is legal but usually unintended.
	var addrs []netip.Addr
	for a, ls := range addrLines {
		if len(ls) > 1 && !a.IsUnspecified() {
			addrs = append(addrs, a)
		}
	}
	sort.Slice(addrs, func(i, j int) bool { return addrLines[addrs[i]][1] < addrLines[addrs[j]][1] })
	for _, a := range addrs {
		ls := addrLines[a]
		res.add(ls[1], Warning, "split-ip", "%s also appears on line %d; consider merging the entries", a, ls[0])
	}

	if n > 0 && len(res.Entries) > 0 {
		lo4, lo6 := false, false
		for _, e := range res.Entries {
			for _, nm := range e.Names {
				if nm == "localhost" {
					if e.Addr == netip.MustParseAddr("127.0.0.1") {
						lo4 = true
					}
					if e.Addr == netip.MustParseAddr("::1") {
						lo6 = true
					}
				}
			}
		}
		if !lo4 {
			res.add(0, Warning, "no-localhost", "no entry maps localhost to 127.0.0.1")
		}
		if !lo6 {
			res.add(0, Warning, "no-localhost6", "no entry maps localhost to ::1")
		}
	}

	sort.SliceStable(res.Findings, func(i, j int) bool { return res.Findings[i].Line < res.Findings[j].Line })
	return res, nil
}
