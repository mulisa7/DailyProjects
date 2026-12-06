package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Interval is a half-open time range [Start, End).
type Interval struct {
	Start time.Time
	End   time.Time
}

// Options controls the search.
type Options struct {
	Loc      *time.Location
	FromDay  time.Time // midnight in Loc, inclusive
	ToDay    time.Time // midnight in Loc, inclusive
	DayStart int       // minutes after midnight
	DayEnd   int
	MinLen   time.Duration
	Buffer   time.Duration
	Weekdays map[time.Weekday]bool
}

// mergeBusy sorts and merges overlapping or touching intervals.
func mergeBusy(in []Interval) []Interval {
	if len(in) == 0 {
		return nil
	}
	s := append([]Interval(nil), in...)
	sort.Slice(s, func(i, j int) bool { return s[i].Start.Before(s[j].Start) })
	out := []Interval{s[0]}
	for _, iv := range s[1:] {
		last := &out[len(out)-1]
		if !iv.Start.After(last.End) {
			if iv.End.After(last.End) {
				last.End = iv.End
			}
			continue
		}
		out = append(out, iv)
	}
	return out
}

// FreeSlots returns the intervals inside the working window of every allowed day
// that are not covered by busy time, keeping only those at least MinLen long.
func FreeSlots(busy []Interval, o Options) []Interval {
	padded := make([]Interval, 0, len(busy))
	for _, b := range busy {
		padded = append(padded, Interval{b.Start.Add(-o.Buffer), b.End.Add(o.Buffer)})
	}
	merged := mergeBusy(padded)
	var out []Interval
	for d := o.FromDay; !d.After(o.ToDay); d = d.AddDate(0, 0, 1) {
		if !o.Weekdays[d.Weekday()] {
			continue
		}
		ws := dayTime(d, o.DayStart, o.Loc)
		we := dayTime(d, o.DayEnd, o.Loc)
		cursor := ws
		for _, b := range merged {
			if !b.End.After(cursor) {
				continue
			}
			if !b.Start.Before(we) {
				break
			}
			if b.Start.After(cursor) {
				out = appendIf(out, Interval{cursor, b.Start}, o.MinLen)
			}
			if b.End.After(cursor) {
				cursor = b.End
			}
		}
		if cursor.Before(we) {
			out = appendIf(out, Interval{cursor, we}, o.MinLen)
		}
	}
	return out
}

func appendIf(out []Interval, iv Interval, min time.Duration) []Interval {
	if iv.End.Sub(iv.Start) >= min && iv.End.After(iv.Start) {
		return append(out, iv)
	}
	return out
}

func dayTime(day time.Time, minutes int, loc *time.Location) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, minutes, 0, 0, loc)
}

// ParseClock parses HH:MM (24 hour) into minutes after midnight. "24:00" is allowed.
func ParseClock(s string) (int, error) {
	var h, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil || !strings.Contains(s, ":") {
		return 0, fmt.Errorf("invalid time %q, expected HH:MM", s)
	}
	if h < 0 || h > 24 || m < 0 || m > 59 || (h == 24 && m != 0) {
		return 0, fmt.Errorf("invalid time %q, expected HH:MM between 00:00 and 24:00", s)
	}
	return h*60 + m, nil
}

// ParseDays parses "mon-fri", "mon,wed,fri" or "mon-wed,sat" into a weekday set.
func ParseDays(s string) (map[time.Weekday]bool, error) {
	names := map[string]int{"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6}
	set := map[time.Weekday]bool{}
	for _, part := range strings.Split(strings.ToLower(strings.TrimSpace(s)), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("invalid day list %q", s)
		}
		if i := strings.Index(part, "-"); i >= 0 {
			a, ok1 := names[part[:i]]
			b, ok2 := names[part[i+1:]]
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("invalid day range %q", part)
			}
			for d := a; ; d = (d + 1) % 7 {
				set[time.Weekday(d)] = true
				if d == b {
					break
				}
			}
			continue
		}
		d, ok := names[part]
		if !ok {
			return nil, fmt.Errorf("invalid day %q (use mon, tue, wed, thu, fri, sat, sun)", part)
		}
		set[time.Weekday(d)] = true
	}
	return set, nil
}

// FormatDuration renders 90m as "1h30m".
func FormatDuration(d time.Duration) string {
	m := int(d.Round(time.Minute) / time.Minute)
	if m < 60 {
		return fmt.Sprintf("%dm", m)
	}
	if m%60 == 0 {
		return fmt.Sprintf("%dh", m/60)
	}
	return fmt.Sprintf("%dh%02dm", m/60, m%60)
}
