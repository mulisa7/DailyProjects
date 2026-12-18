package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"aliasbook"
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

const usage = `aliasbook - find shell aliases and functions

usage:
  aliasbook [-f FILE]... list
  aliasbook [-f FILE]... search TERM...
  aliasbook [-f FILE]... check

Without -f it reads ~/.bashrc, ~/.bash_aliases, ~/.bash_profile, ~/.zshrc,
~/.zsh_aliases, ~/.profile and ~/.config/fish/config.fish if they exist.
Flags must come before the command.
exit codes: 0 ok, 1 check found problems or search found nothing, 2 usage or read error
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errw *os.File) int {
	fs := flag.NewFlagSet("aliasbook", flag.ContinueOnError)
	fs.SetOutput(errw)
	var files multi
	fs.Var(&files, "f", "config file to read (repeatable)")
	verbose := fs.Bool("v", false, "show file and line")
	fs.Usage = func() { fmt.Fprint(errw, usage) }
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fs.Usage()
		return 2
	}
	var entries []aliasbook.Entry
	var used []string
	var err error
	if len(files) > 0 {
		entries, used, err = aliasbook.LoadFiles(files, false)
	} else {
		home, herr := os.UserHomeDir()
		if herr != nil {
			fmt.Fprintln(errw, "cannot find home directory; use -f FILE")
			return 2
		}
		entries, used, err = aliasbook.LoadFiles(aliasbook.DefaultFiles(home), true)
	}
	if err != nil {
		fmt.Fprintln(errw, "error:", err)
		return 2
	}
	if len(used) == 0 {
		fmt.Fprintln(errw, "no shell config files found; use -f FILE")
		return 2
	}
	switch rest[0] {
	case "list":
		if len(entries) == 0 {
			fmt.Fprintln(out, "no aliases or functions found in", strings.Join(used, ", "))
			return 0
		}
		sort.SliceStable(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
		for _, e := range entries {
			fmt.Fprintln(out, aliasbook.Format(e, *verbose))
		}
	case "search":
		if len(rest) < 2 {
			fmt.Fprintln(errw, "search needs at least one term")
			return 2
		}
		res := aliasbook.Search(entries, rest[1:])
		if len(res) == 0 {
			fmt.Fprintln(out, "nothing matches", strings.Join(rest[1:], " "))
			return 1
		}
		for _, e := range res {
			fmt.Fprintln(out, aliasbook.Format(e, *verbose))
		}
	case "check":
		probs := aliasbook.Check(entries, aliasbook.DefaultLook)
		if len(probs) == 0 {
			fmt.Fprintf(out, "ok: %d entries, no problems\n", len(entries))
			return 0
		}
		for _, p := range probs {
			fmt.Fprintf(out, "%-9s %s\n", p.Kind, p.Message)
		}
		return 1
	default:
		fmt.Fprintf(errw, "unknown command %q\n", rest[0])
		fs.Usage()
		return 2
	}
	return 0
}
