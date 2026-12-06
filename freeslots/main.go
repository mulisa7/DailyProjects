package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

const usage = `freeslots - find times when everyone is free, from .ics calendar exports

usage: freeslots [flags] FILE.ics [FILE.ics ...]

flags:
`

type config struct {
	files        []string
	opts         Options
	asJSON       bool
	ignoreAllDay bool
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, time.Now()))
}

func parseArgs(args []string, stderr io.Writer, now time.Time) (*config, int) {
	fs := flag.NewFlagSet("freeslots", flag.ContinueOnError)
	fs.SetOutput(stderr)
	tzName := fs.String("tz", "", "time zone for the working window and for floating times (default: TZ or local)")
	from := fs.String("from", "", "first day, YYYY-MM-DD (default: today)")
	to := fs.String("to", "", "last day, YYYY-MM-DD, inclusive (default: 6 days after --from)")
	start := fs.String("start", "09:00", "working day start, HH:MM")
	end := fs.String("end", "17:00", "working day end, HH:MM")
	days := fs.String("days", "mon-fri", "days to consider, e.g. mon-fri or mon,wed,sat")
	minLen := fs.Duration("min", 30*time.Minute, "shortest slot to report, e.g. 45m or 1h")
	buffer := fs.Duration("buffer", 0, "gap to keep before and after every event, e.g. 10m")
	asJSON := fs.Bool("json", false, "print slots as JSON")
	ignoreAllDay := fs.Bool("ignore-all-day", false, "do not treat all-day events as busy")
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
		fmt.Fprint(stderr, "\nexit codes: 0 slots found, 1 no common free time, 2 bad input\n")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil, 0
		}
		return nil, 2
	}
	fail := func(format string, a ...any) (*config, int) {
		fmt.Fprintf(stderr, "freeslots: "+format+"\n", a...)
		return nil, 2
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(stderr, "freeslots: no calendar files given (see --help)")
		return nil, 2
	}

	loc := time.Local
	name := *tzName
	if name == "" {
		name = os.Getenv("TZ")
	}
	if name != "" {
		l, err := time.LoadLocation(name)
		if err != nil {
			return fail("unknown time zone %q", name)
		}
		loc = l
	}
	ds, err := ParseClock(*start)
	if err != nil {
		return fail("--start: %v", err)
	}
	de, err := ParseClock(*end)
	if err != nil {
		return fail("--end: %v", err)
	}
	if de <= ds {
		return fail("--end (%s) must be after --start (%s)", *end, *start)
	}
	wd, err := ParseDays(*days)
	if err != nil {
		return fail("--days: %v", err)
	}
	if *minLen <= 0 {
		return fail("--min must be positive")
	}
	if *buffer < 0 {
		return fail("--buffer cannot be negative")
	}
	n := now.In(loc)
	fromDay := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, loc)
	if *from != "" {
		fromDay, err = time.ParseInLocation("2006-01-02", *from, loc)
		if err != nil {
			return fail("--from: invalid date %q, expected YYYY-MM-DD", *from)
		}
	}
	toDay := fromDay.AddDate(0, 0, 6)
	if *to != "" {
		toDay, err = time.ParseInLocation("2006-01-02", *to, loc)
		if err != nil {
			return fail("--to: invalid date %q, expected YYYY-MM-DD", *to)
		}
	}
	if toDay.Before(fromDay) {
		return fail("--to is before --from")
	}
	if toDay.Sub(fromDay) > 366*24*time.Hour {
		return fail("range is longer than a year, narrow --from/--to")
	}
	return &config{
		files: fs.Args(),
		opts: Options{Loc: loc, FromDay: fromDay, ToDay: toDay, DayStart: ds, DayEnd: de,
			MinLen: *minLen, Buffer: *buffer, Weekdays: wd},
		asJSON:       *asJSON,
		ignoreAllDay: *ignoreAllDay,
	}, -1
}

func run(args []string, stdout, stderr io.Writer, now time.Time) int {
	cfg, code := parseArgs(args, stderr, now)
	if cfg == nil {
		return code
	}
	o := cfg.opts
	winStart := o.FromDay
	winEnd := o.ToDay.AddDate(0, 0, 1)
	var busy []Interval
	failed := false
	for _, path := range cfg.files {
		f, err := os.Open(path)
		if err != nil {
			fmt.Fprintf(stderr, "freeslots: %v\n", err)
			failed = true
			continue
		}
		evs, warns, err := ParseICS(f, o.Loc, winStart.Add(-o.Buffer), winEnd.Add(o.Buffer), cfg.ignoreAllDay)
		f.Close()
		if err != nil {
			fmt.Fprintf(stderr, "freeslots: %s: %v\n", path, err)
			failed = true
			continue
		}
		for _, w := range warns {
			fmt.Fprintf(stderr, "warning: %s: %s\n", path, w)
		}
		if len(evs) == 0 {
			fmt.Fprintf(stderr, "note: %s has no busy events in this range\n", path)
		}
		for _, e := range evs {
			busy = append(busy, Interval{e.Start, e.End})
		}
	}
	if failed {
		return 2
	}
	slots := FreeSlots(busy, o)
	if cfg.asJSON {
		return printJSON(stdout, slots, o)
	}
	return printText(stdout, slots, o, len(cfg.files))
}

func printText(w io.Writer, slots []Interval, o Options, nfiles int) int {
	if len(slots) == 0 {
		fmt.Fprintf(w, "No common free time of %s or more between %s and %s (%d calendars, %s).\n",
			FormatDuration(o.MinLen), o.FromDay.Format("2006-01-02"), o.ToDay.Format("2006-01-02"), nfiles, o.Loc)
		return 1
	}
	lastDay := ""
	for _, s := range slots {
		day := s.Start.Format("Mon 2006-01-02")
		label := "              "
		if day != lastDay {
			label = day
			lastDay = day
		}
		fmt.Fprintf(w, "%s  %s-%s  (%s)\n", label, s.Start.Format("15:04"), s.End.Format("15:04"), FormatDuration(s.End.Sub(s.Start)))
	}
	fmt.Fprintf(w, "\n%d slot(s) across %d calendars, times in %s\n", len(slots), nfiles, o.Loc)
	return 0
}

type jsonSlot struct {
	Start   string `json:"start"`
	End     string `json:"end"`
	Minutes int    `json:"minutes"`
}

func printJSON(w io.Writer, slots []Interval, o Options) int {
	out := make([]jsonSlot, 0, len(slots))
	for _, s := range slots {
		out = append(out, jsonSlot{s.Start.Format(time.RFC3339), s.End.Format(time.RFC3339), int(s.End.Sub(s.Start) / time.Minute)})
	}
	b, _ := json.MarshalIndent(map[string]any{"timezone": o.Loc.String(), "slots": out}, "", "  ")
	fmt.Fprintln(w, strings.TrimSpace(string(b)))
	if len(out) == 0 {
		return 1
	}
	return 0
}
