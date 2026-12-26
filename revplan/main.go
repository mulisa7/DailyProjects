package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, time.Now()))
}

const usage = `usage: revplan [--format text|md|ics] [--start YYYY-MM-DD] FILE
Reads exams and topics from FILE ("-" for stdin) and prints a day by day
revision plan with spaced reviews. Exit codes: 0 plan fits, 1 some study time
does not fit before its exam, 2 bad input or usage.`

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, now time.Time) int {
	fs := flag.NewFlagSet("revplan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text, md or ics")
	startFlag := fs.String("start", "", "first day of the plan (default: start setting in the file, else today)")
	fs.Usage = func() { fmt.Fprintln(stderr, usage); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	switch *format {
	case "text", "md", "ics":
	default:
		fmt.Fprintf(stderr, "revplan: unknown format %q (use text, md or ics)\n", *format)
		return 2
	}
	var data []byte
	var err error
	if fs.Arg(0) == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(fs.Arg(0))
	}
	if err != nil {
		fmt.Fprintf(stderr, "revplan: cannot read input: %v\n", err)
		return 2
	}
	if strings.TrimSpace(string(data)) == "" {
		fmt.Fprintln(stderr, "revplan: input is empty")
		return 2
	}
	cfg, errs := Parse(string(data))
	if len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintf(stderr, "revplan: %v\n", e)
		}
		return 2
	}
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if cfg.HasStart {
		start = cfg.Start
	}
	if *startFlag != "" {
		start, err = parseDate(*startFlag)
		if err != nil {
			fmt.Fprintf(stderr, "revplan: --start: %v\n", err)
			return 2
		}
	}
	res, err := Schedule(cfg, start)
	if err != nil {
		fmt.Fprintf(stderr, "revplan: %v\n", err)
		return 2
	}
	switch *format {
	case "md":
		renderMarkdown(stdout, cfg, res)
	case "ics":
		renderICS(stdout, cfg, res, start)
	default:
		renderText(stdout, cfg, res)
	}
	if len(res.Short) > 0 {
		if *format != "text" {
			// Keep stdout clean for md/ics; say it on stderr.
			summarizeShort(stderr, res)
		}
		return 1
	}
	return 0
}

func summarizeShort(w io.Writer, res *Result) {
	fmt.Fprintln(w, "revplan: not enough time before the exam for:")
	for _, s := range res.Short {
		fmt.Fprintf(w, "  %s / %s: %s short\n", s.Exam, s.Topic, FmtMinutes(s.Minutes))
	}
}

func dayTotals(res *Result) (days []time.Time, by map[time.Time][]Session) {
	by = map[time.Time][]Session{}
	for _, s := range res.Sessions {
		if _, ok := by[s.Date]; !ok {
			days = append(days, s.Date)
		}
		by[s.Date] = append(by[s.Date], s)
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Before(days[j]) })
	return
}

func examSummary(w io.Writer, cfg *Config, res *Result, prefix string) {
	for _, e := range cfg.Exams {
		total := 0
		for _, t := range e.Topics {
			total += t.Minutes
		}
		short := 0
		for _, s := range res.Short {
			if s.Exam == e.Name {
				short += s.Minutes
			}
		}
		rv := res.Reviews[e.Name]
		line := fmt.Sprintf("%s%s (%s): %s of study planned", prefix, e.Name, e.Date.Format(dateLayout), FmtMinutes(total-short))
		if short > 0 {
			line += fmt.Sprintf(", %s DOES NOT FIT", FmtMinutes(short))
		}
		line += fmt.Sprintf("; reviews %d placed", rv[0])
		if rv[1] > 0 {
			line += fmt.Sprintf(", %d left out for lack of time", rv[1])
		}
		fmt.Fprintln(w, line)
	}
}

func renderText(w io.Writer, cfg *Config, res *Result) {
	days, by := dayTotals(res)
	if len(days) == 0 {
		fmt.Fprintln(w, "No sessions scheduled.")
	}
	for _, d := range days {
		sum := 0
		for _, s := range by[d] {
			sum += s.Minutes
		}
		fmt.Fprintf(w, "%s %s  (%s of %s)\n", d.Format("Mon"), d.Format(dateLayout), FmtMinutes(sum), FmtMinutes(cfg.DayMinutes))
		for _, s := range by[d] {
			fmt.Fprintf(w, "  %-6s %s: %s  %s\n", s.Kind, s.Exam, s.Topic, FmtMinutes(s.Minutes))
		}
	}
	fmt.Fprintln(w)
	examSummary(w, cfg, res, "")
}

func renderMarkdown(w io.Writer, cfg *Config, res *Result) {
	days, by := dayTotals(res)
	fmt.Fprintln(w, "# Revision plan")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Exams")
	fmt.Fprintln(w)
	examSummary(w, cfg, res, "- ")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Schedule")
	for _, d := range days {
		fmt.Fprintf(w, "\n### %s %s\n\n", d.Format("Mon"), d.Format(dateLayout))
		for _, s := range by[d] {
			fmt.Fprintf(w, "- [ ] %s: %s, %s (%s)\n", s.Exam, s.Topic, FmtMinutes(s.Minutes), s.Kind)
		}
	}
}

func icsEscape(s string) string {
	r := strings.NewReplacer("\\", "\\\\", ";", "\\;", ",", "\\,", "\n", "\\n")
	return r.Replace(s)
}

func renderICS(w io.Writer, cfg *Config, res *Result, start time.Time) {
	stamp := start.Format("20060102") + "T000000Z"
	event := func(uid string, d time.Time, summary string) {
		fmt.Fprint(w, "BEGIN:VEVENT\r\n")
		fmt.Fprintf(w, "UID:%s@revplan\r\n", uid)
		fmt.Fprintf(w, "DTSTAMP:%s\r\n", stamp)
		fmt.Fprintf(w, "DTSTART;VALUE=DATE:%s\r\n", d.Format("20060102"))
		fmt.Fprintf(w, "DTEND;VALUE=DATE:%s\r\n", d.AddDate(0, 0, 1).Format("20060102"))
		fmt.Fprintf(w, "SUMMARY:%s\r\n", icsEscape(summary))
		fmt.Fprint(w, "END:VEVENT\r\n")
	}
	fmt.Fprint(w, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//revplan//EN\r\nCALSCALE:GREGORIAN\r\n")
	for i, e := range cfg.Exams {
		event(fmt.Sprintf("exam-%d-%s", i, e.Date.Format("20060102")), e.Date, "EXAM: "+e.Name)
	}
	for i, s := range res.Sessions {
		label := "Study"
		if s.Kind == "review" {
			label = "Review"
		}
		event(fmt.Sprintf("s-%d-%s", i, s.Date.Format("20060102")), s.Date,
			fmt.Sprintf("%s: %s / %s (%s)", label, s.Exam, s.Topic, FmtMinutes(s.Minutes)))
	}
	fmt.Fprint(w, "END:VCALENDAR\r\n")
}
