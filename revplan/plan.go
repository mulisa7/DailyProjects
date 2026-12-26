package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const dateLayout = "2006-01-02"

// Topic is one thing to study before an exam.
type Topic struct {
	Name      string
	Exam      string
	ExamDate  time.Time
	Minutes   int
	remaining int
	order     int
	line      int
}

// Exam is a dated exam with its topics.
type Exam struct {
	Name   string
	Date   time.Time
	Line   int
	Topics []*Topic
}

// Config holds the settings and data parsed from the input file.
type Config struct {
	Start         time.Time
	HasStart      bool
	DayMinutes    int
	DaysOffWeek   map[time.Weekday]bool
	DaysOffDate   map[string]bool
	ReviewGaps    []int
	ReviewMinutes int
	Exams         []*Exam
}

// Session is one block of work on one day.
type Session struct {
	Date    time.Time
	Kind    string // "study" or "review"
	Exam    string
	Topic   string
	Minutes int
}

// Result is the outcome of scheduling.
type Result struct {
	Sessions []Session
	Short    []ShortInfo       // topics that did not fit
	Reviews  map[string][2]int // exam -> {placed, dropped}
}

// ShortInfo describes study time that could not be scheduled.
type ShortInfo struct {
	Exam, Topic string
	Minutes     int
}

var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
	"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
}

var settingKeys = map[string]bool{
	"start": true, "hours-per-day": true, "days-off": true, "review-gaps": true, "review-minutes": true,
}

// ParseDuration reads "3", "1.5", "3h", "90m" or "1h30m" and returns minutes.
func ParseDuration(s string) (int, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return 0, fmt.Errorf("empty duration")
	}
	var total float64
	rest := s
	sawUnit := false
	for rest != "" {
		i := 0
		for i < len(rest) && (rest[i] >= '0' && rest[i] <= '9' || rest[i] == '.') {
			i++
		}
		if i == 0 {
			return 0, fmt.Errorf("bad duration %q", s)
		}
		n, err := strconv.ParseFloat(rest[:i], 64)
		if err != nil {
			return 0, fmt.Errorf("bad duration %q", s)
		}
		rest = rest[i:]
		switch {
		case rest == "":
			if sawUnit {
				return 0, fmt.Errorf("bad duration %q", s)
			}
			total += n * 60
		case rest[0] == 'h':
			total += n * 60
			sawUnit = true
			rest = rest[1:]
		case rest[0] == 'm':
			total += n
			sawUnit = true
			rest = rest[1:]
		default:
			return 0, fmt.Errorf("bad duration %q", s)
		}
	}
	m := int(total + 0.5)
	if m <= 0 {
		return 0, fmt.Errorf("duration %q must be more than zero", s)
	}
	if m > 100*60 {
		return 0, fmt.Errorf("duration %q is over 100 hours", s)
	}
	return m, nil
}

func parseDate(s string) (time.Time, error) {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return t, fmt.Errorf("bad date %q (use YYYY-MM-DD)", s)
	}
	return t, nil
}

// Parse reads the plan file. All problems are collected and returned together.
func Parse(text string) (*Config, []error) {
	cfg := &Config{
		DayMinutes:    240,
		DaysOffWeek:   map[time.Weekday]bool{},
		DaysOffDate:   map[string]bool{},
		ReviewGaps:    []int{1, 3, 7},
		ReviewMinutes: 30,
	}
	var errs []error
	bad := func(line int, format string, a ...interface{}) {
		errs = append(errs, fmt.Errorf("line %d: %s", line, fmt.Sprintf(format, a...)))
	}
	var cur *Exam
	order := 0
	for i, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		ln := i + 1
		if j := strings.Index(raw, "#"); j >= 0 {
			raw = raw[:j]
		}
		line := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		if line == "" {
			continue
		}
		if k := strings.Index(line, ":"); k > 0 && settingKeys[strings.ToLower(strings.TrimSpace(line[:k]))] {
			key := strings.ToLower(strings.TrimSpace(line[:k]))
			val := strings.TrimSpace(line[k+1:])
			switch key {
			case "start":
				t, err := parseDate(val)
				if err != nil {
					bad(ln, "%v", err)
				} else {
					cfg.Start, cfg.HasStart = t, true
				}
			case "hours-per-day":
				m, err := ParseDuration(val)
				if err != nil {
					bad(ln, "hours-per-day: %v", err)
				} else if m > 24*60 {
					bad(ln, "hours-per-day cannot be more than 24")
				} else {
					cfg.DayMinutes = m
				}
			case "review-minutes":
				if v := strings.TrimSpace(val); v != "" && v[len(v)-1] >= '0' && v[len(v)-1] <= '9' {
					val = v + "m" // a bare number means minutes for this setting
				}
				m, err := ParseDuration(val)
				if err != nil {
					bad(ln, "review-minutes: %v", err)
				} else {
					cfg.ReviewMinutes = m
				}
			case "review-gaps":
				cfg.ReviewGaps = nil
				if strings.EqualFold(val, "none") || val == "" {
					break
				}
				for _, p := range strings.Split(val, ",") {
					n, err := strconv.Atoi(strings.TrimSpace(p))
					if err != nil || n < 1 || n > 365 {
						bad(ln, "review-gaps: %q is not a whole number of days from 1 to 365", strings.TrimSpace(p))
						continue
					}
					cfg.ReviewGaps = append(cfg.ReviewGaps, n)
				}
				sort.Ints(cfg.ReviewGaps)
			case "days-off":
				for _, p := range strings.Split(val, ",") {
					p = strings.ToLower(strings.TrimSpace(p))
					if p == "" {
						continue
					}
					if wd, ok := parseWeekday(p); ok {
						cfg.DaysOffWeek[wd] = true
						continue
					}
					if _, err := parseDate(p); err != nil {
						bad(ln, "days-off: %q is neither a weekday nor a YYYY-MM-DD date", p)
						continue
					}
					cfg.DaysOffDate[p] = true
				}
			}
			continue
		}
		fields := strings.Fields(line)
		if strings.EqualFold(fields[0], "exam") {
			if len(fields) < 3 {
				bad(ln, "exam line needs a name and a date, like: exam Biology 2027-01-20")
				continue
			}
			d, err := parseDate(fields[len(fields)-1])
			if err != nil {
				bad(ln, "%v", err)
				cur = nil
				continue
			}
			cur = &Exam{Name: strings.Join(fields[1:len(fields)-1], " "), Date: d, Line: ln}
			for _, e := range cfg.Exams {
				if strings.EqualFold(e.Name, cur.Name) {
					bad(ln, "exam %q is listed twice", cur.Name)
				}
			}
			cfg.Exams = append(cfg.Exams, cur)
			continue
		}
		if cur == nil {
			bad(ln, "topic %q appears before any exam line", line)
			continue
		}
		if len(fields) < 2 {
			bad(ln, "topic needs a name and a time, like: Cell structure 3h")
			continue
		}
		m, err := ParseDuration(fields[len(fields)-1])
		if err != nil {
			bad(ln, "topic %q: %v", strings.Join(fields[:len(fields)-1], " "), err)
			continue
		}
		cur.Topics = append(cur.Topics, &Topic{
			Name: strings.Join(fields[:len(fields)-1], " "), Exam: cur.Name, ExamDate: cur.Date,
			Minutes: m, remaining: m, order: order, line: ln,
		})
		order++
	}
	if len(errs) == 0 && len(cfg.Exams) == 0 {
		errs = append(errs, fmt.Errorf("no exams found; add a line like: exam Biology 2027-01-20"))
	}
	if len(errs) == 0 {
		n := 0
		for _, e := range cfg.Exams {
			n += len(e.Topics)
		}
		if n == 0 {
			errs = append(errs, fmt.Errorf("no topics found; add indented lines like: Cell structure 3h"))
		}
	}
	return cfg, errs
}

func parseWeekday(p string) (time.Weekday, bool) {
	if wd, ok := weekdays[p]; ok {
		return wd, true
	}
	for _, full := range []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"} {
		if p == full {
			return weekdays[full[:3]], true
		}
	}
	return 0, false
}

func (c *Config) dayOff(d time.Time) bool {
	return c.DaysOffWeek[d.Weekday()] || c.DaysOffDate[d.Format(dateLayout)]
}

type review struct {
	topic *Topic
	due   time.Time
}

// Schedule builds the plan. Study time is placed earliest-exam-first; spaced
// reviews only use time left over after study on each day.
func Schedule(cfg *Config, start time.Time) (*Result, error) {
	var topics []*Topic
	last := start
	for _, e := range cfg.Exams {
		if !e.Date.After(start) {
			return nil, fmt.Errorf("exam %q on %s is not after the start date %s", e.Name, e.Date.Format(dateLayout), start.Format(dateLayout))
		}
		if e.Date.After(last) {
			last = e.Date
		}
		for _, t := range e.Topics {
			t.remaining = t.Minutes
			topics = append(topics, t)
		}
	}
	sort.SliceStable(topics, func(i, j int) bool {
		if !topics[i].ExamDate.Equal(topics[j].ExamDate) {
			return topics[i].ExamDate.Before(topics[j].ExamDate)
		}
		return topics[i].order < topics[j].order
	})
	res := &Result{Reviews: map[string][2]int{}}
	var pending []review
	if cfg.DayMinutes <= 0 {
		return nil, fmt.Errorf("hours-per-day must be more than zero")
	}
	add := func(d time.Time, kind string, t *Topic, m int) {
		for i := range res.Sessions {
			s := &res.Sessions[i]
			if s.Date.Equal(d) && s.Kind == kind && s.Topic == t.Name && s.Exam == t.Exam {
				s.Minutes += m
				return
			}
		}
		res.Sessions = append(res.Sessions, Session{d, kind, t.Exam, t.Name, m})
	}
	for d := start; d.Before(last); d = d.AddDate(0, 0, 1) {
		if cfg.dayOff(d) {
			continue
		}
		capm := cfg.DayMinutes
		for _, t := range topics {
			if capm == 0 {
				break
			}
			if t.remaining == 0 || !t.ExamDate.After(d) {
				continue
			}
			m := t.remaining
			if m > capm {
				m = capm
			}
			t.remaining -= m
			capm -= m
			add(d, "study", t, m)
			if t.remaining == 0 {
				for _, g := range cfg.ReviewGaps {
					pending = append(pending, review{t, d.AddDate(0, 0, g)})
				}
			}
		}
		sort.SliceStable(pending, func(i, j int) bool {
			if !pending[i].topic.ExamDate.Equal(pending[j].topic.ExamDate) {
				return pending[i].topic.ExamDate.Before(pending[j].topic.ExamDate)
			}
			return pending[i].due.Before(pending[j].due)
		})
		var keep []review
		for _, r := range pending {
			if r.due.After(d) {
				keep = append(keep, r)
				continue
			}
			if !r.topic.ExamDate.After(d) {
				continue // exam passed; counted as dropped below
			}
			if capm >= cfg.ReviewMinutes {
				capm -= cfg.ReviewMinutes
				add(d, "review", r.topic, cfg.ReviewMinutes)
				c := res.Reviews[r.topic.Exam]
				c[0]++
				res.Reviews[r.topic.Exam] = c
			} else {
				keep = append(keep, r)
			}
		}
		pending = keep
	}
	// Reviews never placed before their exam.
	for _, r := range pending {
		c := res.Reviews[r.topic.Exam]
		c[1]++
		res.Reviews[r.topic.Exam] = c
	}
	for _, t := range topics {
		if t.remaining > 0 {
			res.Short = append(res.Short, ShortInfo{t.Exam, t.Name, t.remaining})
		}
	}
	sort.SliceStable(res.Sessions, func(i, j int) bool {
		a, b := res.Sessions[i], res.Sessions[j]
		if !a.Date.Equal(b.Date) {
			return a.Date.Before(b.Date)
		}
		return a.Kind == "study" && b.Kind != "study"
	})
	return res, nil
}

// FmtMinutes prints minutes as "2h 30m", "2h" or "45m".
func FmtMinutes(m int) string {
	h, r := m/60, m%60
	switch {
	case h == 0:
		return fmt.Sprintf("%dm", r)
	case r == 0:
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dh %dm", h, r)
}
