package main

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // so TZID lookups work on machines without a zoneinfo database
)

// Event is one busy interval after recurrences have been expanded.
type Event struct {
	Start   time.Time
	End     time.Time
	Summary string
	AllDay  bool
}

type property struct {
	name   string
	params map[string]string
	value  string
}

type rrule struct {
	freq     string
	interval int
	count    int
	until    time.Time
	hasUntil bool
	byday    []time.Weekday
	bymonthd []int
}

type rawEvent struct {
	start    time.Time
	end      time.Time
	hasEnd   bool
	duration time.Duration
	hasDur   bool
	allDay   bool
	summary  string
	rule     *rrule
	exdates  map[string]bool
	free     bool // TRANSP:TRANSPARENT
	canceled bool
}

// unfold joins continuation lines (a line starting with space or tab).
func unfold(r io.Reader) ([]string, error) {
	var lines []string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		l := strings.TrimRight(sc.Text(), "\r")
		if len(l) > 0 && (l[0] == ' ' || l[0] == '\t') && len(lines) > 0 {
			lines[len(lines)-1] += l[1:]
			continue
		}
		lines = append(lines, l)
	}
	return lines, sc.Err()
}

func parseProperty(line string) (property, bool) {
	// The first colon outside quotes ends the name+params part.
	inQ := false
	idx := -1
	for i, c := range line {
		if c == '"' {
			inQ = !inQ
		}
		if c == ':' && !inQ {
			idx = i
			break
		}
	}
	if idx < 0 {
		return property{}, false
	}
	head, val := line[:idx], line[idx+1:]
	parts := splitOutsideQuotes(head, ';')
	p := property{name: strings.ToUpper(parts[0]), params: map[string]string{}, value: val}
	for _, kv := range parts[1:] {
		if eq := strings.IndexByte(kv, '='); eq > 0 {
			p.params[strings.ToUpper(kv[:eq])] = strings.Trim(kv[eq+1:], `"`)
		}
	}
	return p, true
}

func splitOutsideQuotes(s string, sep rune) []string {
	var out []string
	inQ := false
	start := 0
	for i, c := range s {
		if c == '"' {
			inQ = !inQ
		}
		if c == sep && !inQ {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// parseTime reads a DATE or DATE-TIME value. def is used for floating times.
func parseTime(p property, def *time.Location) (t time.Time, allDay bool, err error) {
	v := strings.TrimSpace(p.value)
	if strings.EqualFold(p.params["VALUE"], "DATE") || (len(v) == 8 && !strings.Contains(v, "T")) {
		d, e := time.ParseInLocation("20060102", v, def)
		if e != nil {
			return t, false, fmt.Errorf("bad date %q", v)
		}
		return d, true, nil
	}
	if strings.HasSuffix(v, "Z") {
		d, e := time.ParseInLocation("20060102T150405", strings.TrimSuffix(v, "Z"), time.UTC)
		if e != nil {
			return t, false, fmt.Errorf("bad date-time %q", v)
		}
		return d, false, nil
	}
	loc := def
	if tz := p.params["TZID"]; tz != "" {
		l, e := time.LoadLocation(tz)
		if e != nil {
			return t, false, fmt.Errorf("unknown time zone %q", tz)
		}
		loc = l
	}
	d, e := time.ParseInLocation("20060102T150405", v, loc)
	if e != nil {
		return t, false, fmt.Errorf("bad date-time %q", v)
	}
	return d, false, nil
}

func parseDuration(s string) (time.Duration, error) {
	orig := s
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if !strings.HasPrefix(s, "P") {
		return 0, fmt.Errorf("bad duration %q", orig)
	}
	s = s[1:]
	var total time.Duration
	num := ""
	inTime := false
	if s == "" {
		return 0, fmt.Errorf("bad duration %q", orig)
	}
	parts := 0
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			num += string(c)
		case c == 'T':
			inTime = true
		default:
			n, err := strconv.Atoi(num)
			if err != nil {
				return 0, fmt.Errorf("bad duration %q", orig)
			}
			num = ""
			parts++
			switch {
			case c == 'W' && !inTime:
				total += time.Duration(n) * 7 * 24 * time.Hour
			case c == 'D' && !inTime:
				total += time.Duration(n) * 24 * time.Hour
			case c == 'H' && inTime:
				total += time.Duration(n) * time.Hour
			case c == 'M' && inTime:
				total += time.Duration(n) * time.Minute
			case c == 'S' && inTime:
				total += time.Duration(n) * time.Second
			default:
				return 0, fmt.Errorf("bad duration %q", orig)
			}
		}
	}
	if num != "" || parts == 0 {
		return 0, fmt.Errorf("bad duration %q", orig)
	}
	if neg {
		total = -total
	}
	return total, nil
}

var weekdayCodes = map[string]time.Weekday{
	"SU": time.Sunday, "MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday,
	"TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday,
}

func parseRRule(v string, def *time.Location, startLoc *time.Location) (*rrule, error) {
	r := &rrule{interval: 1}
	for _, part := range strings.Split(v, ";") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key, val := strings.ToUpper(kv[0]), kv[1]
		switch key {
		case "FREQ":
			r.freq = strings.ToUpper(val)
		case "INTERVAL":
			n, err := strconv.Atoi(val)
			if err != nil || n < 1 {
				return nil, fmt.Errorf("bad INTERVAL %q", val)
			}
			r.interval = n
		case "COUNT":
			n, err := strconv.Atoi(val)
			if err != nil || n < 1 {
				return nil, fmt.Errorf("bad COUNT %q", val)
			}
			r.count = n
		case "UNTIL":
			t, _, err := parseTime(property{value: val, params: map[string]string{}}, startLoc)
			if err != nil {
				return nil, fmt.Errorf("bad UNTIL %q", val)
			}
			if len(val) == 8 { // date only: include that whole day
				t = t.AddDate(0, 0, 1).Add(-time.Second)
			}
			r.until, r.hasUntil = t, true
		case "BYDAY":
			for _, d := range strings.Split(val, ",") {
				if len(d) > 2 {
					return nil, fmt.Errorf("BYDAY with a position (%s) is not supported", d)
				}
				wd, ok := weekdayCodes[strings.ToUpper(d)]
				if !ok {
					return nil, fmt.Errorf("bad BYDAY %q", d)
				}
				r.byday = append(r.byday, wd)
			}
		case "BYMONTHDAY":
			for _, d := range strings.Split(val, ",") {
				n, err := strconv.Atoi(d)
				if err != nil || n < 1 || n > 31 {
					return nil, fmt.Errorf("BYMONTHDAY %q is not supported", d)
				}
				r.bymonthd = append(r.bymonthd, n)
			}
		}
	}
	switch r.freq {
	case "DAILY", "WEEKLY", "MONTHLY", "YEARLY":
	default:
		return nil, fmt.Errorf("unsupported FREQ %q", r.freq)
	}
	return r, nil
}

// ParseICS reads one calendar and returns busy events overlapping [from, to).
// Problems with individual events are returned as warnings; the rest are kept.
func ParseICS(r io.Reader, def *time.Location, from, to time.Time, ignoreAllDay bool) ([]Event, []string, error) {
	lines, err := unfold(r)
	if err != nil {
		return nil, nil, err
	}
	sawCalendar := false
	for _, l := range lines {
		if strings.EqualFold(strings.TrimSpace(l), "BEGIN:VCALENDAR") {
			sawCalendar = true
			break
		}
	}
	if !sawCalendar {
		return nil, nil, fmt.Errorf("not an iCalendar file (no BEGIN:VCALENDAR)")
	}

	var events []Event
	var warns []string
	var cur *rawEvent
	var curWarn string
	n := 0
	for _, line := range lines {
		up := strings.ToUpper(strings.TrimSpace(line))
		if up == "BEGIN:VEVENT" {
			cur = &rawEvent{exdates: map[string]bool{}}
			curWarn = ""
			n++
			continue
		}
		if up == "END:VEVENT" && cur != nil {
			evs, w := finish(cur, curWarn, n, def, from, to, ignoreAllDay)
			events = append(events, evs...)
			if w != "" {
				warns = append(warns, w)
			}
			cur = nil
			continue
		}
		if cur == nil || curWarn != "" {
			continue
		}
		p, ok := parseProperty(line)
		if !ok {
			continue
		}
		switch p.name {
		case "DTSTART":
			t, ad, e := parseTime(p, def)
			if e != nil {
				curWarn = "DTSTART: " + e.Error()
				continue
			}
			cur.start, cur.allDay = t, ad
		case "DTEND":
			t, _, e := parseTime(p, def)
			if e != nil {
				curWarn = "DTEND: " + e.Error()
				continue
			}
			cur.end, cur.hasEnd = t, true
		case "DURATION":
			d, e := parseDuration(strings.TrimSpace(p.value))
			if e != nil {
				curWarn = e.Error()
				continue
			}
			cur.duration, cur.hasDur = d, true
		case "SUMMARY":
			cur.summary = p.value
		case "TRANSP":
			cur.free = strings.EqualFold(strings.TrimSpace(p.value), "TRANSPARENT")
		case "STATUS":
			cur.canceled = strings.EqualFold(strings.TrimSpace(p.value), "CANCELLED")
		case "EXDATE":
			for _, v := range strings.Split(p.value, ",") {
				t, ad, e := parseTime(property{name: p.name, params: p.params, value: strings.TrimSpace(v)}, def)
				if e == nil {
					cur.exdates[exKey(t, ad)] = true
				}
			}
		case "RRULE":
			loc := def
			if !cur.start.IsZero() {
				loc = cur.start.Location()
			}
			rr, e := parseRRule(p.value, def, loc)
			if e != nil {
				curWarn = "RRULE: " + e.Error()
				continue
			}
			cur.rule = rr
		}
	}
	return events, warns, nil
}

func exKey(t time.Time, allDay bool) string {
	if allDay {
		return t.Format("20060102")
	}
	return t.UTC().Format("20060102T150405")
}

func finish(e *rawEvent, warn string, n int, def *time.Location, from, to time.Time, ignoreAllDay bool) ([]Event, string) {
	label := fmt.Sprintf("event #%d", n)
	if e.summary != "" {
		label = fmt.Sprintf("event #%d (%s)", n, e.summary)
	}
	if warn != "" {
		return nil, fmt.Sprintf("skipped %s: %s", label, warn)
	}
	if e.start.IsZero() {
		return nil, fmt.Sprintf("skipped %s: no DTSTART", label)
	}
	if e.canceled || e.free || (e.allDay && ignoreAllDay) {
		return nil, ""
	}
	var dur time.Duration
	switch {
	case e.hasEnd:
		dur = e.end.Sub(e.start)
		if e.allDay {
			// DTEND is an exclusive date; recompute by calendar days so DST does not skew it.
			days := int(e.end.Sub(e.start).Hours()/24 + 0.5)
			dur = time.Duration(days) * 24 * time.Hour
		}
	case e.hasDur:
		dur = e.duration
	case e.allDay:
		dur = 24 * time.Hour
	default:
		dur = 0
	}
	if dur < 0 {
		return nil, fmt.Sprintf("skipped %s: ends before it starts", label)
	}
	if dur == 0 {
		return nil, "" // an instant blocks nothing
	}
	var starts []time.Time
	var w string
	if e.rule == nil {
		starts = []time.Time{e.start}
	} else {
		starts = expand(e.start, e.rule, to)
		if len(starts) >= maxOccurrences {
			w = fmt.Sprintf("%s: recurrence cut off after %d occurrences", label, maxOccurrences)
		}
	}
	var out []Event
	for _, s := range starts {
		if e.exdates[exKey(s, e.allDay)] {
			continue
		}
		end := s.Add(dur)
		if e.allDay {
			end = s.AddDate(0, 0, int(dur.Hours()/24+0.5))
		}
		if !end.After(from) || !s.Before(to) {
			continue
		}
		out = append(out, Event{Start: s, End: end, Summary: e.summary, AllDay: e.allDay})
	}
	return out, w
}

const maxOccurrences = 20000

// expand lists occurrence starts up to (not including) limit.
func expand(start time.Time, r *rrule, limit time.Time) []time.Time {
	var out []time.Time
	add := func(t time.Time) bool { // returns false to stop
		if t.Before(start) {
			return true
		}
		if r.hasUntil && t.After(r.until) {
			return false
		}
		if !t.Before(limit) {
			return false
		}
		out = append(out, t)
		if r.count > 0 && len(out) >= r.count {
			return false
		}
		return len(out) < maxOccurrences
	}
	h, mi, s := start.Clock()
	at := func(y int, m time.Month, d int) time.Time {
		return time.Date(y, m, d, h, mi, s, start.Nanosecond(), start.Location())
	}
	switch r.freq {
	case "DAILY":
		for i := 0; ; i++ {
			if !add(start.AddDate(0, 0, i*r.interval)) {
				break
			}
		}
	case "WEEKLY":
		days := r.byday
		if len(days) == 0 {
			days = []time.Weekday{start.Weekday()}
		}
		// Weeks start on Monday.
		sort.Slice(days, func(i, j int) bool { return (int(days[i])+6)%7 < (int(days[j])+6)%7 })
		offset := (int(start.Weekday()) + 6) % 7
		weekStart := start.AddDate(0, 0, -offset)
		for k := 0; ; k++ {
			base := weekStart.AddDate(0, 0, 7*k*r.interval)
			stop := false
			for _, d := range days {
				cand := base.AddDate(0, 0, (int(d)+6)%7)
				if !add(at(cand.Year(), cand.Month(), cand.Day())) {
					stop = true
					break
				}
			}
			if stop {
				break
			}
		}
	case "MONTHLY":
		mdays := r.bymonthd
		if len(mdays) == 0 {
			mdays = []int{start.Day()}
		}
		sort.Ints(mdays)
		for k := 0; ; k++ {
			first := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, start.Location()).AddDate(0, k*r.interval, 0)
			stop := false
			for _, d := range mdays {
				if d > daysIn(first.Year(), first.Month()) {
					continue
				}
				cand := at(first.Year(), first.Month(), d)
				if cand.Before(start) {
					continue
				}
				if !add(cand) {
					stop = true
					break
				}
			}
			if stop {
				break
			}
		}
	case "YEARLY":
		for k := 0; ; k++ {
			y := start.Year() + k*r.interval
			if start.Month() == time.February && start.Day() == 29 && daysIn(y, time.February) < 29 {
				if y > limit.Year()+1 {
					break
				}
				continue
			}
			if !add(at(y, start.Month(), start.Day())) {
				break
			}
		}
	}
	return out
}

func daysIn(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}
