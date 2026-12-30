package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const usage = `vercheck - check that every version number in a project agrees

usage: vercheck [--expect VERSION] [--json] [DIR...]

Looks in each DIR (default: current directory) for package.json,
package-lock.json, Cargo.toml, pyproject.toml, setup.cfg, VERSION,
Chart.yaml and __version__ in Python files, and compares them.

exit codes: 0 consistent, 1 mismatch, 2 usage error or nothing found
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("vercheck", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	expect := fs.String("expect", "", "version every source must match (for example a git tag)")
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprint(stdout, usage)
			return 0
		}
		fmt.Fprintf(stderr, "vercheck: %v\n\n%s", err, usage)
		return 2
	}
	if fs.NArg() > 0 && (fs.Arg(0) == "help") {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if strings.ContainsAny(*expect, " \t\n") {
		fmt.Fprintln(stderr, "vercheck: --expect must not contain whitespace")
		return 2
	}
	dirs := fs.Args()
	if len(dirs) == 0 {
		dirs = []string{"."}
	}
	code := 0
	type out struct {
		Dir string `json:"dir"`
		Result
		Warnings []string `json:"warnings,omitempty"`
	}
	var outs []out
	for _, d := range dirs {
		src, warns, err := Scan(d)
		if err != nil {
			fmt.Fprintf(stderr, "vercheck: %v\n", err)
			return 2
		}
		if len(src) == 0 {
			fmt.Fprintf(stderr, "vercheck: no version declarations found in %s\n", d)
			for _, w := range warns {
				fmt.Fprintf(stderr, "  warning: %s\n", w)
			}
			return 2
		}
		r := Analyze(src, *expect)
		if !r.Consistent {
			code = 1
		}
		if *asJSON {
			outs = append(outs, out{d, r, warns})
			continue
		}
		printText(stdout, d, r, warns, len(dirs) > 1)
	}
	if *asJSON {
		b, _ := json.MarshalIndent(outs, "", "  ")
		fmt.Fprintln(stdout, string(b))
	}
	return code
}

func printText(w io.Writer, dir string, r Result, warns []string, header bool) {
	if header {
		fmt.Fprintf(w, "%s\n", dir)
	}
	fw, vw := 0, 0
	for _, s := range r.Sources {
		if len(s.File) > fw {
			fw = len(s.File)
		}
		if len(s.Field) > vw {
			vw = len(s.Field)
		}
	}
	bad := map[Source]bool{}
	for _, o := range r.Offenders {
		bad[o] = true
	}
	for _, s := range r.Sources {
		mark := "  "
		if bad[s] {
			mark = "! "
		}
		fmt.Fprintf(w, "%s%-*s  %-*s  %s\n", mark, fw, s.File, vw, s.Field, s.Version)
	}
	for _, x := range warns {
		fmt.Fprintf(w, "warning: %s\n", x)
	}
	switch {
	case r.Consistent && r.Expected != "":
		fmt.Fprintf(w, "OK: all %d sources match %s\n", len(r.Sources), Normalize(r.Expected))
	case r.Consistent:
		fmt.Fprintf(w, "OK: %d source(s), version %s\n", len(r.Sources), r.Versions[0])
	case r.Expected != "":
		fmt.Fprintf(w, "MISMATCH: %d of %d sources differ from expected %s\n", len(r.Offenders), len(r.Sources), Normalize(r.Expected))
	default:
		fmt.Fprintf(w, "MISMATCH: %d different versions found: %s\n", len(r.Versions), strings.Join(r.Versions, ", "))
	}
}
