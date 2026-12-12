package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Level is how serious a finding is. Higher is worse.
type Level int

const (
	Info Level = iota + 1
	Warn
	Error
)

func (l Level) String() string {
	switch l {
	case Info:
		return "info"
	case Warn:
		return "warn"
	case Error:
		return "error"
	}
	return "unknown"
}

// ParseLevel turns a flag value into a Level.
func ParseLevel(s string) (Level, error) {
	switch strings.ToLower(s) {
	case "info":
		return Info, nil
	case "warn", "warning":
		return Warn, nil
	case "error":
		return Error, nil
	}
	return 0, fmt.Errorf("unknown level %q (use info, warn or error)", s)
}

// Finding is one problem or note about one line.
type Finding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Level   string `json:"level"`
	Code    string `json:"code"`
	Message string `json:"message"`
	level   Level
}

// Key is one parsed authorized_keys entry.
type Key struct {
	Line        int
	Options     []Option
	Type        string
	Blob        []byte
	Comment     string
	Fingerprint string
	Bits        int // RSA only, 0 otherwise
}

// Option is one name or name="value" item from the options field.
type Option struct {
	Name     string
	Value    string
	HasValue bool
}

var knownTypes = map[string]bool{
	"ssh-rsa":                            true,
	"ssh-dss":                            true,
	"ssh-ed25519":                        true,
	"ecdsa-sha2-nistp256":                true,
	"ecdsa-sha2-nistp384":                true,
	"ecdsa-sha2-nistp521":                true,
	"sk-ssh-ed25519@openssh.com":         true,
	"sk-ecdsa-sha2-nistp256@openssh.com": true,
}

func isKnownType(t string) bool {
	if knownTypes[t] {
		return true
	}
	// Certificates, e.g. ssh-ed25519-cert-v01@openssh.com
	return strings.HasSuffix(t, "-cert-v01@openssh.com") && knownTypes[strings.TrimSuffix(t, "-cert-v01@openssh.com")]
}

// splitOptions reads an options field from the start of s. It returns the
// options text and the remainder of the line. Whitespace inside double
// quotes does not end the field.
func splitOptions(s string) (string, string, error) {
	inQuote := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && inQuote && i+1 < len(s):
			i++
		case c == '"':
			inQuote = !inQuote
		case (c == ' ' || c == '\t') && !inQuote:
			return s[:i], strings.TrimLeft(s[i:], " \t"), nil
		}
	}
	if inQuote {
		return "", "", errors.New("unterminated quote in options")
	}
	return s, "", nil
}

func parseOptions(s string) ([]Option, error) {
	var opts []Option
	var cur strings.Builder
	inQuote := false
	flush := func() error {
		item := cur.String()
		cur.Reset()
		if item == "" {
			return errors.New("empty option")
		}
		name, val, has := strings.Cut(item, "=")
		if name == "" {
			return fmt.Errorf("option %q has no name", item)
		}
		if has {
			if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
				val = val[1 : len(val)-1]
				val = strings.ReplaceAll(val, `\"`, `"`)
			}
		}
		opts = append(opts, Option{Name: strings.ToLower(name), Value: val, HasValue: has})
		return nil
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' && inQuote && i+1 < len(s) {
			cur.WriteByte(c)
			i++
			cur.WriteByte(s[i])
			continue
		}
		if c == '"' {
			inQuote = !inQuote
		}
		if c == ',' && !inQuote {
			if err := flush(); err != nil {
				return nil, err
			}
			continue
		}
		cur.WriteByte(c)
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return opts, nil
}

// readString reads one SSH wire-format string (uint32 length + bytes).
func readString(b []byte) (data, rest []byte, err error) {
	if len(b) < 4 {
		return nil, nil, errors.New("key data is truncated")
	}
	n := binary.BigEndian.Uint32(b)
	if uint64(n) > uint64(len(b)-4) {
		return nil, nil, errors.New("key data is truncated")
	}
	return b[4 : 4+n], b[4+n:], nil
}

func bitLength(mpint []byte) int {
	i := 0
	for i < len(mpint) && mpint[i] == 0 {
		i++
	}
	if i == len(mpint) {
		return 0
	}
	b := mpint[i]
	n := 0
	for b != 0 {
		n++
		b >>= 1
	}
	return (len(mpint)-i-1)*8 + n
}

// ParseLine parses one non-blank, non-comment authorized_keys line.
func ParseLine(line string, lineNo int) (*Key, error) {
	line = strings.TrimSpace(line)
	k := &Key{Line: lineNo}
	rest := line
	first := rest
	if i := strings.IndexAny(rest, " \t"); i >= 0 {
		first = rest[:i]
	}
	if !isKnownType(first) {
		optText, after, err := splitOptions(rest)
		if err != nil {
			return nil, err
		}
		if after == "" {
			return nil, fmt.Errorf("no key type found (first field %q is not a known key type)", truncate(first, 30))
		}
		k.Options, err = parseOptions(optText)
		if err != nil {
			return nil, err
		}
		rest = after
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return nil, errors.New("empty entry")
	}
	k.Type = fields[0]
	if !isKnownType(k.Type) {
		return nil, fmt.Errorf("unknown key type %q", truncate(k.Type, 40))
	}
	if len(fields) < 2 {
		return nil, errors.New("key type with no key data")
	}
	blob, err := base64.StdEncoding.DecodeString(fields[1])
	if err != nil {
		return nil, errors.New("key data is not valid base64")
	}
	k.Blob = blob
	embedded, body, err := readString(blob)
	if err != nil {
		return nil, err
	}
	if string(embedded) != k.Type {
		return nil, fmt.Errorf("declared type %s but key data says %s", k.Type, truncate(string(embedded), 40))
	}
	if k.Type == "ssh-rsa" {
		_, body, err = readString(body) // exponent
		if err != nil {
			return nil, err
		}
		n, _, err := readString(body)
		if err != nil {
			return nil, err
		}
		k.Bits = bitLength(n)
	}
	if len(fields) > 2 {
		// Comment is everything after the key data, spacing preserved as far as
		// possible.
		idx := strings.Index(rest, fields[1])
		k.Comment = strings.TrimSpace(rest[idx+len(fields[1]):])
	}
	sum := sha256.Sum256(blob)
	k.Fingerprint = "SHA256:" + strings.TrimRight(base64.StdEncoding.EncodeToString(sum[:]), "=")
	return k, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func (k *Key) option(name string) (Option, bool) {
	for _, o := range k.Options {
		if o.Name == name {
			return o, true
		}
	}
	return Option{}, false
}

// Audit checks the content of one authorized_keys file.
func Audit(file, content string) (keys int, findings []Finding) {
	add := func(line int, lv Level, code, format string, args ...any) {
		findings = append(findings, Finding{File: file, Line: line, Level: lv.String(), Code: code,
			Message: fmt.Sprintf(format, args...), level: lv})
	}
	content = strings.TrimPrefix(content, "\ufeff")
	content = strings.ReplaceAll(content, "\r\n", "\n")
	seen := map[string]*Key{}
	for i, raw := range strings.Split(content, "\n") {
		lineNo := i + 1
		t := strings.TrimSpace(raw)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		k, err := ParseLine(t, lineNo)
		if err != nil {
			add(lineNo, Error, "malformed", "%v", err)
			continue
		}
		keys++
		switch {
		case k.Type == "ssh-dss":
			add(lineNo, Error, "dsa-key", "DSA keys are disabled by default in OpenSSH 7.0 and later")
		case k.Type == "ssh-rsa" && k.Bits < 2048:
			add(lineNo, Error, "weak-rsa", "RSA key is only %d bits; use at least 2048 (3072 or ed25519 preferred)", k.Bits)
		case k.Type == "ssh-rsa" && k.Bits < 3072:
			add(lineNo, Info, "rsa-2048", "RSA key is %d bits; acceptable, but 3072 or ed25519 is the usual advice now", k.Bits)
		}
		if prev, ok := seen[k.Fingerprint]; ok {
			add(lineNo, Warn, "duplicate", "same key as line %d (%s)", prev.Line, k.Fingerprint)
		} else {
			seen[k.Fingerprint] = k
		}
		if from, ok := k.option("from"); ok {
			if broadFrom(from.Value) {
				add(lineNo, Warn, "from-any", "from=%q allows every host, so it restricts nothing", from.Value)
			}
		}
		_, hasFrom := k.option("from")
		_, hasCmd := k.option("command")
		_, hasRestrict := k.option("restrict")
		_, isCA := k.option("cert-authority")
		if isCA {
			add(lineNo, Info, "cert-authority", "this entry is a certificate authority: it lets anyone it signs for log in")
		} else if !hasFrom && !hasCmd && !hasRestrict {
			add(lineNo, Info, "unrestricted", "no from=, command= or restrict option; the key gives a full login from anywhere")
		}
		if _, ok := k.option("environment"); ok {
			add(lineNo, Info, "environment", "environment= only works if PermitUserEnvironment is enabled on the server")
		}
		if k.Comment == "" {
			add(lineNo, Info, "no-comment", "no comment, so it is hard to tell whose key this is")
		}
	}
	sort.SliceStable(findings, func(a, b int) bool { return findings[a].Line < findings[b].Line })
	return keys, findings
}

func broadFrom(v string) bool {
	positive := 0
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if p == "" || strings.HasPrefix(p, "!") {
			continue
		}
		positive++
		switch p {
		case "*", "*.*", "0.0.0.0/0", "::/0":
			return true
		}
	}
	return false
}
