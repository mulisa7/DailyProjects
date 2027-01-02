package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
)

const usage = `usage: archeck [options] ARCHIVE...

Lists a zip, tar or tar.gz file and reports entries that would be unsafe or
messy to extract. Nothing is extracted.

options:
`

type result struct {
	File     string    `json:"file"`
	Format   string    `json:"format,omitempty"`
	Entries  int       `json:"entries"`
	Error    string    `json:"error,omitempty"`
	Findings []Finding `json:"findings"`
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// Exit codes: 0 clean, 1 findings at error level (or warnings with --strict),
// 2 usage problem or unreadable archive.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("archeck", flag.ContinueOnError)
	fs.SetOutput(stderr)
	maxEntries := fs.Int("max-entries", 100000, "warn above this many entries (0 disables)")
	maxTotal := fs.Int64("max-size-mb", 4096, "warn above this many MiB declared uncompressed (0 disables)")
	maxRatio := fs.Float64("max-ratio", 200, "warn above this expansion ratio (0 disables)")
	strict := fs.Bool("strict", false, "exit 1 on warnings too")
	asJSON := fs.Bool("json", false, "machine readable output")
	fs.Usage = func() { fmt.Fprint(stderr, usage); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return 2
	}
	if *maxEntries < 0 || *maxTotal < 0 || *maxRatio < 0 {
		fmt.Fprintln(stderr, "archeck: limits cannot be negative")
		return 2
	}
	lim := Limits{*maxEntries, *maxTotal << 20, *maxRatio}

	code := 0
	var results []result
	for _, p := range fs.Args() {
		es, size, format, err := ReadArchive(p)
		r := result{File: p, Format: format, Entries: len(es), Findings: []Finding{}}
		if err != nil {
			r.Error = err.Error()
			if len(es) == 0 {
				code = max(code, 2)
				results = append(results, r)
				continue
			}
			code = max(code, 2)
		}
		r.Findings = append(r.Findings, Check(es, size, lim)...)
		for _, f := range r.Findings {
			if f.Severity == Error || *strict {
				code = max(code, 1)
			}
		}
		results = append(results, r)
	}

	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.Encode(results)
		return code
	}
	for _, r := range results {
		if r.Error != "" {
			fmt.Fprintf(stderr, "%s: %s\n", r.File, r.Error)
		}
		if r.Format == "" {
			continue
		}
		if len(r.Findings) == 0 {
			fmt.Fprintf(stdout, "%s: %s, %d entries, no problems found\n", r.File, r.Format, r.Entries)
			continue
		}
		fmt.Fprintf(stdout, "%s: %s, %d entries, %d finding(s)\n", r.File, r.Format, r.Entries, len(r.Findings))
		for _, f := range r.Findings {
			if f.Entry != "" {
				fmt.Fprintf(stdout, "  %-7s %-16s %s: %s\n", f.Severity, f.Code, f.Entry, f.Message)
			} else {
				fmt.Fprintf(stdout, "  %-7s %-16s %s\n", f.Severity, f.Code, f.Message)
			}
		}
	}
	return code
}
