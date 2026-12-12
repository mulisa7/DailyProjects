package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func wstr(b []byte) []byte {
	out := make([]byte, 4, 4+len(b))
	binary.BigEndian.PutUint32(out, uint32(len(b)))
	return append(out, b...)
}

func mpint(n *big.Int) []byte {
	b := n.Bytes()
	if len(b) > 0 && b[0]&0x80 != 0 {
		b = append([]byte{0}, b...)
	}
	return wstr(b)
}

func rsaKey(bits int) string {
	n := new(big.Int).Lsh(big.NewInt(1), uint(bits-1)) // exactly `bits` bits
	n.Add(n, big.NewInt(12345))
	blob := append(wstr([]byte("ssh-rsa")), mpint(big.NewInt(65537))...)
	blob = append(blob, mpint(n)...)
	return "ssh-rsa " + base64.StdEncoding.EncodeToString(blob)
}

func edKey(seed byte) string {
	pub := bytes.Repeat([]byte{seed}, 32)
	blob := append(wstr([]byte("ssh-ed25519")), wstr(pub)...)
	return "ssh-ed25519 " + base64.StdEncoding.EncodeToString(blob)
}

func codes(f []Finding) []string {
	var c []string
	for _, x := range f {
		c = append(c, x.Code)
	}
	return c
}

func has(f []Finding, code string) bool {
	for _, x := range f {
		if x.Code == code {
			return true
		}
	}
	return false
}

func TestCleanEd25519WithRestriction(t *testing.T) {
	n, f := Audit("f", `from="10.0.0.0/8" `+edKey(1)+" alice@laptop\n")
	if n != 1 || len(f) != 0 {
		t.Fatalf("keys=%d findings=%v", n, codes(f))
	}
}

func TestUnrestrictedAndNoComment(t *testing.T) {
	_, f := Audit("f", edKey(1)+"\n")
	if !has(f, "unrestricted") || !has(f, "no-comment") {
		t.Fatalf("got %v", codes(f))
	}
}

func TestRSASizes(t *testing.T) {
	cases := []struct {
		bits int
		code string
	}{{1024, "weak-rsa"}, {2047, "weak-rsa"}, {2048, "rsa-2048"}, {3072, ""}, {4096, ""}}
	for _, c := range cases {
		_, f := Audit("f", `restrict `+rsaKey(c.bits)+" me\n")
		if c.code == "" {
			if len(f) != 0 {
				t.Errorf("%d bits: unexpected %v", c.bits, codes(f))
			}
		} else if !has(f, c.code) {
			t.Errorf("%d bits: want %s got %v", c.bits, c.code, codes(f))
		}
	}
}

func TestRSABitsParsed(t *testing.T) {
	k, err := ParseLine(rsaKey(3072)+" x", 1)
	if err != nil || k.Bits != 3072 {
		t.Fatalf("%v %v", k, err)
	}
}

func TestDSA(t *testing.T) {
	blob := append(wstr([]byte("ssh-dss")), wstr([]byte{1, 2, 3})...)
	_, f := Audit("f", "ssh-dss "+base64.StdEncoding.EncodeToString(blob)+" old\n")
	if !has(f, "dsa-key") {
		t.Fatalf("got %v", codes(f))
	}
}

func TestDuplicateKeys(t *testing.T) {
	_, f := Audit("f", "restrict "+edKey(2)+" a\n# note\n\nrestrict "+edKey(2)+" b\n")
	if !has(f, "duplicate") {
		t.Fatalf("got %v", codes(f))
	}
	for _, x := range f {
		if x.Code == "duplicate" && (x.Line != 4 || !strings.Contains(x.Message, "line 1")) {
			t.Errorf("bad duplicate finding %+v", x)
		}
	}
}

func TestDifferentKeysNotDuplicates(t *testing.T) {
	_, f := Audit("f", "restrict "+edKey(2)+" a\nrestrict "+edKey(3)+" b\n")
	if has(f, "duplicate") {
		t.Fatal("false duplicate")
	}
}

func TestFromAny(t *testing.T) {
	for _, v := range []string{"*", "0.0.0.0/0", "::/0", "*.*", "!bad.example,*"} {
		_, f := Audit("f", `from="`+v+`" `+edKey(1)+" a\n")
		if !has(f, "from-any") {
			t.Errorf("from=%q not flagged", v)
		}
	}
	_, f := Audit("f", `from="*.example.com,!evil.example.com" `+edKey(1)+" a\n")
	if has(f, "from-any") {
		t.Error("narrow from flagged")
	}
}

func TestOptionsWithSpacesAndCommasInQuotes(t *testing.T) {
	line := `command="echo \"hi there, you\"",no-pty,from="1.2.3.4" ` + edKey(1) + " bob smith"
	k, err := ParseLine(line, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(k.Options) != 3 || k.Options[0].Value != `echo "hi there, you"` {
		t.Fatalf("options %+v", k.Options)
	}
	if k.Comment != "bob smith" {
		t.Fatalf("comment %q", k.Comment)
	}
}

func TestCertAuthority(t *testing.T) {
	_, f := Audit("f", "cert-authority "+edKey(1)+" ca\n")
	if !has(f, "cert-authority") || has(f, "unrestricted") {
		t.Fatalf("got %v", codes(f))
	}
}

func TestMalformed(t *testing.T) {
	cases := map[string]string{
		"garbage":      "this is not a key",
		"bad base64":   "ssh-ed25519 !!!notbase64 c",
		"no data":      "ssh-ed25519",
		"unterminated": `command="oops ssh-ed25519 AAAA c`,
		"unknown type": "from=\"1.1.1.1\" ssh-foo AAAA c",
		"truncated":    "ssh-ed25519 " + base64.StdEncoding.EncodeToString([]byte{0, 0, 0, 50, 1}),
		"empty option": "a,,b " + edKey(1),
		"only options": `from="1.1.1.1"`,
	}
	for name, line := range cases {
		n, f := Audit("f", line+"\n")
		if n != 0 || !has(f, "malformed") {
			t.Errorf("%s: keys=%d findings=%v", name, n, codes(f))
		}
	}
}

func TestTypeMismatch(t *testing.T) {
	k := strings.Replace(edKey(1), "ssh-ed25519", "ssh-rsa", 1)
	_, f := Audit("f", k+"\n")
	if !has(f, "malformed") || !strings.Contains(f[0].Message, "declared type") {
		t.Fatalf("got %+v", f)
	}
}

func TestEmptyAndCommentOnly(t *testing.T) {
	for _, in := range []string{"", "\n\n", "# only comments\n  # more\n"} {
		n, f := Audit("f", in)
		if n != 0 || len(f) != 0 {
			t.Errorf("%q: %d %v", in, n, f)
		}
	}
}

func TestCRLFAndBOM(t *testing.T) {
	_, f := Audit("f", "\ufeffrestrict "+edKey(1)+" a\r\nrestrict "+edKey(2)+" b\r\n")
	if len(f) != 0 {
		t.Fatalf("got %v", codes(f))
	}
}

func TestFingerprintFormat(t *testing.T) {
	k, _ := ParseLine(edKey(1)+" a", 1)
	if !strings.HasPrefix(k.Fingerprint, "SHA256:") || strings.Contains(k.Fingerprint, "=") {
		t.Fatalf("fingerprint %q", k.Fingerprint)
	}
}

func TestParseLevel(t *testing.T) {
	if l, err := ParseLevel("WARN"); err != nil || l != Warn {
		t.Fatal("warn")
	}
	if _, err := ParseLevel("loud"); err == nil {
		t.Fatal("expected error")
	}
}

func runCLI(t *testing.T, stdin string, args ...string) (int, string, string) {
	var o, e bytes.Buffer
	code := run(args, strings.NewReader(stdin), &o, &e)
	return code, o.String(), e.String()
}

func writeTemp(t *testing.T, content string) string {
	p := filepath.Join(t.TempDir(), "authorized_keys")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCLIExitCodes(t *testing.T) {
	clean := writeTemp(t, "restrict "+edKey(1)+" a\n")
	if c, _, _ := runCLI(t, "", clean); c != 0 {
		t.Errorf("clean exit %d", c)
	}
	dup := writeTemp(t, "restrict "+edKey(1)+" a\nrestrict "+edKey(1)+" b\n")
	if c, out, _ := runCLI(t, "", dup); c != 1 || !strings.Contains(out, "duplicate") {
		t.Errorf("dup exit %d out %s", c, out)
	}
	if c, _, _ := runCLI(t, "", "--fail-on", "never", dup); c != 0 {
		t.Errorf("never exit %d", c)
	}
	if c, _, _ := runCLI(t, "", "--fail-on", "error", dup); c != 0 {
		t.Errorf("fail-on error exit %d", c)
	}
}

func TestCLIUsageErrors(t *testing.T) {
	if c, _, _ := runCLI(t, ""); c != 2 {
		t.Errorf("no args: %d", c)
	}
	if c, _, e := runCLI(t, "", "/no/such/file"); c != 2 || !strings.Contains(e, "cannot read") {
		t.Errorf("missing: %d %s", c, e)
	}
	if c, _, _ := runCLI(t, "", "--min-level", "bogus", "-"); c != 2 {
		t.Errorf("bad level: %d", c)
	}
	if c, _, _ := runCLI(t, "", "--nope"); c != 2 {
		t.Errorf("bad flag: %d", c)
	}
	bin := writeTemp(t, "ssh\x00\x01")
	if c, _, e := runCLI(t, "", bin); c != 2 || !strings.Contains(e, "binary") {
		t.Errorf("binary: %d %s", c, e)
	}
}

func TestCLIEmptyFileWarnsOnStderr(t *testing.T) {
	c, out, e := runCLI(t, "", writeTemp(t, ""))
	if c != 0 || !strings.Contains(e, "no keys") || !strings.Contains(out, "0 key(s)") {
		t.Fatalf("%d %q %q", c, out, e)
	}
}

func TestCLIStdinAndJSON(t *testing.T) {
	c, out, _ := runCLI(t, edKey(1)+"\n", "--json", "--fail-on", "info", "-")
	if c != 1 {
		t.Fatalf("exit %d", c)
	}
	var res struct {
		Keys     int
		Findings []Finding
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err, out)
	}
	if res.Keys != 1 || len(res.Findings) == 0 || res.Findings[0].File != "<stdin>" {
		t.Fatalf("%+v", res)
	}
}

func TestCLIMinLevelHidesInfo(t *testing.T) {
	_, out, _ := runCLI(t, edKey(1)+"\n", "--min-level", "warn", "-")
	if strings.Contains(out, "unrestricted") {
		t.Fatalf("info shown: %s", out)
	}
}

func TestCLIJSONEmptyFindingsIsArray(t *testing.T) {
	_, out, _ := runCLI(t, "restrict "+edKey(1)+" a\n", "--json", "-")
	if !strings.Contains(out, `"findings": []`) {
		t.Fatalf("%s", out)
	}
}
