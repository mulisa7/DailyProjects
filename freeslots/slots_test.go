package main

import (
	"testing"
	"time"
)

func opts() Options {
	wd, _ := ParseDays("mon-fri")
	return Options{
		Loc: time.UTC, FromDay: utc("2026-12-07 00:00"), ToDay: utc("2026-12-07 00:00"),
		DayStart: 9 * 60, DayEnd: 17 * 60, MinLen: 30 * time.Minute, Weekdays: wd,
	}
}

func iv(a, b string) Interval { return Interval{utc(a), utc(b)} }

func TestNoBusyGivesWholeDay(t *testing.T) {
	got := FreeSlots(nil, opts())
	if len(got) != 1 || got[0] != iv("2026-12-07 09:00", "2026-12-07 17:00") {
		t.Fatalf("%v", got)
	}
}

func TestBusyInMiddleSplitsDay(t *testing.T) {
	got := FreeSlots([]Interval{iv("2026-12-07 12:00", "2026-12-07 13:00")}, opts())
	if len(got) != 2 || got[0].End != utc("2026-12-07 12:00") || got[1].Start != utc("2026-12-07 13:00") {
		t.Fatalf("%v", got)
	}
}

func TestOverlappingBusyMerged(t *testing.T) {
	busy := []Interval{iv("2026-12-07 10:00", "2026-12-07 12:00"), iv("2026-12-07 09:00", "2026-12-07 11:00"), iv("2026-12-07 12:00", "2026-12-07 12:30")}
	got := FreeSlots(busy, opts())
	if len(got) != 1 || got[0] != iv("2026-12-07 12:30", "2026-12-07 17:00") {
		t.Fatalf("%v", got)
	}
}

func TestBusyCoversWholeDay(t *testing.T) {
	got := FreeSlots([]Interval{iv("2026-12-07 00:00", "2026-12-08 00:00")}, opts())
	if len(got) != 0 {
		t.Fatalf("%v", got)
	}
}

func TestBusyOutsideWorkingHoursIgnored(t *testing.T) {
	got := FreeSlots([]Interval{iv("2026-12-07 06:00", "2026-12-07 08:00"), iv("2026-12-07 18:00", "2026-12-07 19:00")}, opts())
	if len(got) != 1 || got[0] != iv("2026-12-07 09:00", "2026-12-07 17:00") {
		t.Fatalf("%v", got)
	}
}

func TestBusySpillingIntoWindow(t *testing.T) {
	got := FreeSlots([]Interval{iv("2026-12-07 08:00", "2026-12-07 09:45")}, opts())
	if len(got) != 1 || got[0].Start != utc("2026-12-07 09:45") {
		t.Fatalf("%v", got)
	}
}

func TestMinLengthFilter(t *testing.T) {
	o := opts()
	o.MinLen = time.Hour
	busy := []Interval{iv("2026-12-07 09:00", "2026-12-07 16:30")}
	if got := FreeSlots(busy, o); len(got) != 0 {
		t.Fatalf("30 minute gap should be dropped: %v", got)
	}
	o.MinLen = 30 * time.Minute
	if got := FreeSlots(busy, o); len(got) != 1 {
		t.Fatalf("30 minute gap should be kept: %v", got)
	}
}

func TestBuffer(t *testing.T) {
	o := opts()
	o.Buffer = 15 * time.Minute
	got := FreeSlots([]Interval{iv("2026-12-07 12:00", "2026-12-07 13:00")}, o)
	if len(got) != 2 || got[0].End != utc("2026-12-07 11:45") || got[1].Start != utc("2026-12-07 13:15") {
		t.Fatalf("%v", got)
	}
}

func TestWeekendSkipped(t *testing.T) {
	o := opts()
	o.FromDay, o.ToDay = utc("2026-12-12 00:00"), utc("2026-12-13 00:00") // Sat, Sun
	if got := FreeSlots(nil, o); len(got) != 0 {
		t.Fatalf("%v", got)
	}
	o.Weekdays, _ = ParseDays("sat")
	if got := FreeSlots(nil, o); len(got) != 1 {
		t.Fatalf("%v", got)
	}
}

func TestMultipleDays(t *testing.T) {
	o := opts()
	o.ToDay = utc("2026-12-09 00:00")
	if got := FreeSlots(nil, o); len(got) != 3 {
		t.Fatalf("%v", got)
	}
}

func TestOtherTimeZoneWindow(t *testing.T) {
	loc, _ := time.LoadLocation("America/New_York")
	o := opts()
	o.Loc = loc
	o.FromDay = time.Date(2026, 12, 7, 0, 0, 0, 0, loc)
	o.ToDay = o.FromDay
	// 09:00-10:00 New York is 14:00-15:00 UTC.
	got := FreeSlots([]Interval{iv("2026-12-07 14:00", "2026-12-07 15:00")}, o)
	if len(got) != 1 || got[0].Start.In(loc).Format("15:04") != "10:00" {
		t.Fatalf("%v", got)
	}
}

func TestParseClock(t *testing.T) {
	ok := map[string]int{"09:00": 540, "9:30": 570, "00:00": 0, "24:00": 1440, "17:05": 1025}
	for in, want := range ok {
		if got, err := ParseClock(in); err != nil || got != want {
			t.Errorf("%s: %d %v", in, got, err)
		}
	}
	for _, in := range []string{"", "9", "abc", "25:00", "12:60", "24:30", "-1:00", "12.30"} {
		if _, err := ParseClock(in); err == nil {
			t.Errorf("%q should fail", in)
		}
	}
}

func TestParseDays(t *testing.T) {
	s, err := ParseDays("mon-wed,sat")
	if err != nil || len(s) != 4 || !s[time.Saturday] || s[time.Thursday] {
		t.Errorf("%v %v", s, err)
	}
	s, err = ParseDays("Fri-Mon") // wraps over the weekend
	if err != nil || len(s) != 4 || !s[time.Sunday] {
		t.Errorf("%v %v", s, err)
	}
	for _, in := range []string{"", "funday", "mon-xyz", "mon,,tue"} {
		if _, err := ParseDays(in); err == nil {
			t.Errorf("%q should fail", in)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	cases := map[time.Duration]string{30 * time.Minute: "30m", time.Hour: "1h", 90 * time.Minute: "1h30m", 8 * time.Hour: "8h", 65 * time.Minute: "1h05m"}
	for d, want := range cases {
		if got := FormatDuration(d); got != want {
			t.Errorf("%v: %s want %s", d, got, want)
		}
	}
}
