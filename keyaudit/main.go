package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("keyaudit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print findings as JSON")
	minLevel := fs.String("min-level", "info", "hide findings below this level: info, warn or error")
	failOn := fs.String("fail-on", "warn", "exit 1 if a finding at this level or higher exists: info, warn, error or never")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: keyaudit [flags] FILE...   (use - for standard input)")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return 2
	}
	show, err := ParseLevel(*minLevel)
	if err != nil {
		fmt.Fprintln(stderr, "keyaudit:", err)
		return 2
	}
	var fail Level
	if strings.EqualFold(*failOn, "never") {
		fail = Error + 1
	} else if fail, err = ParseLevel(*failOn); err != nil {
		fmt.Fprintln(stderr, "keyaudit:", err)
		return 2
	}

	totalKeys := 0
	all := []Finding{}
	failed := false
	for _, path := range fs.Args() {
		var data []byte
		var rerr error
		name := path
		if path == "-" {
			name = "<stdin>"
			data, rerr = io.ReadAll(stdin)
		} else {
			data, rerr = os.ReadFile(path)
		}
		if rerr != nil {
			fmt.Fprintf(stderr, "keyaudit: cannot read %s: %v\n", name, rerr)
			return 2
		}
		if strings.IndexByte(string(data), 0) >= 0 {
			fmt.Fprintf(stderr, "keyaudit: %s looks like a binary file\n", name)
			return 2
		}
		n, fnds := Audit(name, string(data))
		totalKeys += n
		if n == 0 && len(fnds) == 0 {
			fmt.Fprintf(stderr, "keyaudit: %s has no keys\n", name)
		}
		for _, f := range fnds {
			if f.level >= fail {
				failed = true
			}
			if f.level >= show {
				all = append(all, f)
			}
		}
	}

	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.Encode(struct {
			Keys     int       `json:"keys"`
			Findings []Finding `json:"findings"`
		}{totalKeys, all})
	} else {
		for _, f := range all {
			fmt.Fprintf(stdout, "%s:%d: %-5s %-13s %s\n", f.File, f.Line, f.Level, f.Code, f.Message)
		}
		fmt.Fprintf(stdout, "%d key(s) checked, %d finding(s) shown\n", totalKeys, len(all))
	}
	if failed {
		return 1
	}
	return 0
}
