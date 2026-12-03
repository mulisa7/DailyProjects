package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("linkdoctor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var exclude multi
	asJSON := fs.Bool("json", false, "print findings as JSON")
	fix := fs.Bool("fix", false, "rewrite absolute links that point inside the tree as relative links")
	dry := fs.Bool("dry-run", false, "with --fix, show what would change without touching anything")
	strict := fs.Bool("strict", false, "also treat links that point outside the tree as problems")
	all := fs.Bool("all", false, "list healthy links too")
	fs.Var(&exclude, "exclude-dir", "directory name to skip, e.g. .git or node_modules (repeatable)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: linkdoctor [flags] DIR")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	root := fs.Arg(0)

	findings, err := Scan(root, Options{ExcludeDirs: exclude})
	var partial *PartialError
	if err != nil && !errors.As(err, &partial) {
		fmt.Fprintln(stderr, "linkdoctor:", err)
		return 2
	}
	if partial != nil {
		fmt.Fprintln(stderr, "linkdoctor: warning:", partial)
	}

	var fixed []Finding
	if *fix {
		fixed, err = Fix(root, findings, *dry)
		if err != nil {
			fmt.Fprintln(stderr, "linkdoctor:", err)
			return 2
		}
	}

	if *asJSON {
		out := findings
		if !*all {
			out = nil
			for _, f := range findings {
				if f.Kind != KindOK {
					out = append(out, f)
				}
			}
		}
		if out == nil {
			out = []Finding{}
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
	} else {
		printText(stdout, findings, fixed, *fix, *dry, *all)
	}

	if *fix && !*dry {
		// Fixed links are no longer problems.
		done := map[string]bool{}
		for _, f := range fixed {
			done[f.Path] = true
		}
		var rest []Finding
		for _, f := range findings {
			if !done[f.Path] {
				rest = append(rest, f)
			}
		}
		findings = rest
	}
	if hasProblems(findings, *strict) {
		return 1
	}
	return 0
}

func hasProblems(fs []Finding, strict bool) bool {
	for _, f := range fs {
		switch f.Kind {
		case KindBroken, KindLoop, KindAbsolute:
			return true
		case KindEscapes:
			if strict {
				return true
			}
		}
	}
	return false
}

func printText(w io.Writer, findings, fixed []Finding, fix, dry, all bool) {
	if len(findings) == 0 {
		fmt.Fprintln(w, "No symlinks found.")
		return
	}
	counts := map[string]int{}
	for _, f := range findings {
		counts[f.Kind]++
		if f.Kind == KindOK && !all {
			continue
		}
		line := fmt.Sprintf("%-8s %s -> %s", f.Kind, f.Path, f.Target)
		if f.Kind == KindAbsolute && f.Suggested != "" {
			line += fmt.Sprintf("   (relative: %s)", f.Suggested)
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintf(w, "\n%d symlinks: %d ok, %d broken, %d loop, %d absolute-inside, %d escape the tree\n",
		len(findings), counts[KindOK], counts[KindBroken], counts[KindLoop], counts[KindAbsolute], counts[KindEscapes])
	if fix {
		verb := "rewrote"
		if dry {
			verb = "would rewrite"
		}
		fmt.Fprintf(w, "%s %d link(s) as relative\n", verb, len(fixed))
	}
}
