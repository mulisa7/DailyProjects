package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
)

func defaultPath() string {
	if runtime.GOOS == "windows" {
		root := os.Getenv("SystemRoot")
		if root == "" {
			root = `C:\Windows`
		}
		return root + `\System32\drivers\etc\hosts`
	}
	return "/etc/hosts"
}

const usage = `hostslint - check a hosts file for mistakes

usage: hostslint [flags] [file ...]

With no file, checks the system hosts file. Use "-" to read standard input.

flags:
`

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

// run returns 0 when clean, 1 when problems were found, 2 on usage or I/O errors.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("hostslint", flag.ContinueOnError)
	fs.SetOutput(stderr)
	strict := fs.Bool("strict", false, "treat warnings as failures (exit 1)")
	quiet := fs.Bool("q", false, "print findings only, no summary")
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	files := fs.Args()
	if len(files) == 0 {
		files = []string{defaultPath()}
	}

	failed, ioErr := false, false
	for _, name := range files {
		var r io.Reader
		label := name
		if name == "-" {
			r, label = stdin, "<stdin>"
		} else {
			f, err := os.Open(name)
			if err != nil {
				fmt.Fprintf(stderr, "hostslint: %v\n", err)
				ioErr = true
				continue
			}
			defer f.Close()
			r = f
		}
		res, err := Lint(r)
		if err != nil {
			fmt.Fprintf(stderr, "hostslint: reading %s: %v\n", label, err)
			ioErr = true
			continue
		}
		if res.Lines == 0 || (len(res.Entries) == 0 && len(res.Findings) == 0) {
			fmt.Fprintf(stdout, "%s: no host entries found (file is empty or only comments)\n", label)
			continue
		}
		for _, f := range res.Findings {
			if f.Line == 0 {
				fmt.Fprintf(stdout, "%s: %s [%s] %s\n", label, f.Severity, f.Code, f.Message)
			} else {
				fmt.Fprintf(stdout, "%s:%d: %s [%s] %s\n", label, f.Line, f.Severity, f.Code, f.Message)
			}
		}
		errs, warns := res.Counts()
		if !*quiet {
			fmt.Fprintf(stdout, "%s: %d entries, %d errors, %d warnings\n", label, len(res.Entries), errs, warns)
		}
		if errs > 0 || (*strict && warns > 0) {
			failed = true
		}
	}
	switch {
	case ioErr:
		return 2
	case failed:
		return 1
	}
	return 0
}
