package main

import (
	"strings"
	"testing"
	"time"
)

func utc(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t
}

func parse(t *testing.T, body string, from, to string) ([]Event, []string) {
	t.Helper()
	src := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" + body + "END:VCALENDAR\r\n"
	evs, warns, err := ParseICS(strings.NewReader(src), time.UTC, utc(from), utc(to), false)
	if err != nil {
		t.Fatal(err)
	}
	return evs, warns
}

func TestSimpleEvent(t *testing.T) {
	evs, w := parse(t, "BEGIN:VEVENT\r\nDTSTART:20261207T090000Z\r\nDTEND:20261207T100000Z\r\nSUMMARY:x\r\nEND:VEVENT\r\n", "2026-12-07 00:00", "2026-12-08 00:00")
	if len(evs) != 1 || len(w) != 0 {
		t.Fatalf("got %v %v", evs, w)
	}
	if !evs[0].Start.Equal(utc("2026-12-07 09:00")) || !evs[0].End.Equal(utc("2026-12-07 10:00")) {
		t.Errorf("wrong times %v", evs[0])
	}
}

func TestEventOutsideWindowDropped(t *testing.T) {
	evs, _ := parse(t, "BEGIN:VEVENT\r\nDTSTART:20261201T090000Z\r\nDTEND:20261201T100000Z\r\nEND:VEVENT\r\n", "2026-12-07 00:00", "2026-12-08 00:00")
	if len(evs) != 0 {
		t.Errorf("expected none, got %v", evs)
	}
}

func TestFoldedLinesAndDuration(t *testing.T) {
	evs, _ := parse(t, "BEGIN:VEVENT\r\nDTSTART:20261207T090000Z\r\nDURATION:PT1H30M\r\nSUMMARY:long\r\n  title\r\nEND:VEVENT\r\n", "2026-12-07 00:00", "2026-12-08 00:00")
	if len(evs) != 1 || evs[0].Summary != "long title" {
		t.Fatalf("got %+v", evs)
	}
	if evs[0].End.Sub(evs[0].Start) != 90*time.Minute {
		t.Errorf("duration %v", evs[0].End.Sub(evs[0].Start))
	}
}

func TestTZID(t *testing.T) {
	evs, w := parse(t, "BEGIN:VEVENT\r\nDTSTART;TZID=America/New_York:20261207T090000\r\nDTEND;TZID=America/New_York:20261207T100000\r\nEND:VEVENT\r\n", "2026-12-07 00:00", "2026-12-08 00:00")
	if len(w) != 0 || len(evs) != 1 {
		t.Fatalf("%v %v", evs, w)
	}
	if !evs[0].Start.Equal(utc("2026-12-07 14:00")) {
		t.Errorf("start %v", evs[0].Start.UTC())
	}
}

func TestUnknownTZIDWarnsAndKeepsOthers(t *testing.T) {
	body := "BEGIN:VEVENT\r\nSUMMARY:bad\r\nDTSTART;TZID=Mars/Olympus:20261207T090000\r\nDTEND:20261207T100000Z\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nDTSTART:20261207T110000Z\r\nDTEND:20261207T120000Z\r\nEND:VEVENT\r\n"
	evs, w := parse(t, body, "2026-12-07 00:00", "2026-12-08 00:00")
	if len(evs) != 1 || len(w) != 1 || !strings.Contains(w[0], "Mars/Olympus") {
		t.Fatalf("%v %v", evs, w)
	}
}

func TestFloatingTimeUsesDefaultZone(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Berlin")
	src := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nDTSTART:20261207T090000\r\nDTEND:20261207T100000\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	evs, _, err := ParseICS(strings.NewReader(src), loc, utc("2026-12-07 00:00"), utc("2026-12-08 00:00"), false)
	if err != nil || len(evs) != 1 {
		t.Fatal(err, evs)
	}
	if !evs[0].Start.Equal(utc("2026-12-07 08:00")) {
		t.Errorf("start %v", evs[0].Start.UTC())
	}
}

func TestAllDayEvent(t *testing.T) {
	body := "BEGIN:VEVENT\r\nDTSTART;VALUE=DATE:20261209\r\nDTEND;VALUE=DATE:20261211\r\nEND:VEVENT\r\n"
	evs, _ := parse(t, body, "2026-12-07 00:00", "2026-12-14 00:00")
	if len(evs) != 1 || !evs[0].AllDay {
		t.Fatalf("%v", evs)
	}
	if !evs[0].Start.Equal(utc("2026-12-09 00:00")) || !evs[0].End.Equal(utc("2026-12-11 00:00")) {
		t.Errorf("%v - %v", evs[0].Start, evs[0].End)
	}
}

func TestAllDayWithoutEndIsOneDay(t *testing.T) {
	evs, _ := parse(t, "BEGIN:VEVENT\r\nDTSTART;VALUE=DATE:20261209\r\nEND:VEVENT\r\n", "2026-12-07 00:00", "2026-12-14 00:00")
	if len(evs) != 1 || !evs[0].End.Equal(utc("2026-12-10 00:00")) {
		t.Fatalf("%v", evs)
	}
}

func TestIgnoreAllDayFlag(t *testing.T) {
	src := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nDTSTART;VALUE=DATE:20261209\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	evs, _, _ := ParseICS(strings.NewReader(src), time.UTC, utc("2026-12-07 00:00"), utc("2026-12-14 00:00"), true)
	if len(evs) != 0 {
		t.Errorf("expected none, got %v", evs)
	}
}

func TestTransparentAndCancelledSkipped(t *testing.T) {
	body := "BEGIN:VEVENT\r\nDTSTART:20261207T090000Z\r\nDTEND:20261207T100000Z\r\nTRANSP:TRANSPARENT\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nDTSTART:20261207T110000Z\r\nDTEND:20261207T120000Z\r\nSTATUS:CANCELLED\r\nEND:VEVENT\r\n"
	evs, _ := parse(t, body, "2026-12-07 00:00", "2026-12-08 00:00")
	if len(evs) != 0 {
		t.Errorf("got %v", evs)
	}
}

func TestMissingDTSTARTWarns(t *testing.T) {
	evs, w := parse(t, "BEGIN:VEVENT\r\nSUMMARY:oops\r\nEND:VEVENT\r\n", "2026-12-07 00:00", "2026-12-08 00:00")
	if len(evs) != 0 || len(w) != 1 || !strings.Contains(w[0], "no DTSTART") {
		t.Fatalf("%v %v", evs, w)
	}
}

func TestEndBeforeStartWarns(t *testing.T) {
	evs, w := parse(t, "BEGIN:VEVENT\r\nDTSTART:20261207T100000Z\r\nDTEND:20261207T090000Z\r\nEND:VEVENT\r\n", "2026-12-07 00:00", "2026-12-08 00:00")
	if len(evs) != 0 || len(w) != 1 {
		t.Fatalf("%v %v", evs, w)
	}
}

func TestNotACalendar(t *testing.T) {
	_, _, err := ParseICS(strings.NewReader("hello\n"), time.UTC, utc("2026-12-07 00:00"), utc("2026-12-08 00:00"), false)
	if err == nil || !strings.Contains(err.Error(), "not an iCalendar") {
		t.Errorf("err = %v", err)
	}
}

func TestEmptyFile(t *testing.T) {
	_, _, err := ParseICS(strings.NewReader(""), time.UTC, utc("2026-12-07 00:00"), utc("2026-12-08 00:00"), false)
	if err == nil {
		t.Error("expected error for empty input")
	}
}

func TestCalendarWithNoEvents(t *testing.T) {
	src := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\n"
	evs, w, err := ParseICS(strings.NewReader(src), time.UTC, utc("2026-12-07 00:00"), utc("2026-12-08 00:00"), false)
	if err != nil || len(evs) != 0 || len(w) != 0 {
		t.Errorf("%v %v %v", evs, w, err)
	}
}

func TestDailyCount(t *testing.T) {
	body := "BEGIN:VEVENT\r\nDTSTART:20261207T090000Z\r\nDTEND:20261207T100000Z\r\nRRULE:FREQ=DAILY;COUNT=3\r\nEND:VEVENT\r\n"
	evs, _ := parse(t, body, "2026-12-01 00:00", "2026-12-31 00:00")
	if len(evs) != 3 {
		t.Fatalf("got %d", len(evs))
	}
}

func TestDailyIntervalUntil(t *testing.T) {
	body := "BEGIN:VEVENT\r\nDTSTART:20261207T090000Z\r\nDTEND:20261207T100000Z\r\nRRULE:FREQ=DAILY;INTERVAL=2;UNTIL=20261213T090000Z\r\nEND:VEVENT\r\n"
	evs, _ := parse(t, body, "2026-12-01 00:00", "2026-12-31 00:00")
	// 7, 9, 11, 13
	if len(evs) != 4 {
		t.Fatalf("got %d", len(evs))
	}
}

func TestUntilDateIncludesThatDay(t *testing.T) {
	body := "BEGIN:VEVENT\r\nDTSTART:20261207T090000Z\r\nDTEND:20261207T100000Z\r\nRRULE:FREQ=DAILY;UNTIL=20261209\r\nEND:VEVENT\r\n"
	evs, _ := parse(t, body, "2026-12-01 00:00", "2026-12-31 00:00")
	if len(evs) != 3 {
		t.Fatalf("got %d", len(evs))
	}
}

func TestWeeklyByDay(t *testing.T) {
	// Start on Monday 2026-12-07, Mon/Wed/Fri, 2 weeks.
	body := "BEGIN:VEVENT\r\nDTSTART:20261207T090000Z\r\nDTEND:20261207T100000Z\r\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR;COUNT=6\r\nEND:VEVENT\r\n"
	evs, _ := parse(t, body, "2026-12-01 00:00", "2027-01-31 00:00")
	if len(evs) != 6 {
		t.Fatalf("got %d", len(evs))
	}
	want := []string{"2026-12-07", "2026-12-09", "2026-12-11", "2026-12-14", "2026-12-16", "2026-12-18"}
	for i, e := range evs {
		if e.Start.Format("2006-01-02") != want[i] {
			t.Errorf("%d: %s want %s", i, e.Start.Format("2006-01-02"), want[i])
		}
	}
}

func TestWeeklyStartMidWeekSkipsEarlierDays(t *testing.T) {
	// Start Wednesday; BYDAY includes Monday, which must not occur before the start.
	body := "BEGIN:VEVENT\r\nDTSTART:20261209T090000Z\r\nDTEND:20261209T100000Z\r\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE;COUNT=3\r\nEND:VEVENT\r\n"
	evs, _ := parse(t, body, "2026-12-01 00:00", "2027-01-31 00:00")
	want := []string{"2026-12-09", "2026-12-14", "2026-12-16"}
	if len(evs) != 3 {
		t.Fatalf("got %d", len(evs))
	}
	for i, e := range evs {
		if e.Start.Format("2006-01-02") != want[i] {
			t.Errorf("%d: %s want %s", i, e.Start.Format("2006-01-02"), want[i])
		}
	}
}

func TestWeeklyInterval(t *testing.T) {
	body := "BEGIN:VEVENT\r\nDTSTART:20261207T090000Z\r\nDTEND:20261207T100000Z\r\nRRULE:FREQ=WEEKLY;INTERVAL=2;COUNT=3\r\nEND:VEVENT\r\n"
	evs, _ := parse(t, body, "2026-12-01 00:00", "2027-03-01 00:00")
	want := []string{"2026-12-07", "2026-12-21", "2027-01-04"}
	for i, e := range evs {
		if e.Start.Format("2006-01-02") != want[i] {
			t.Errorf("%d: %s", i, e.Start.Format("2006-01-02"))
		}
	}
}

func TestMonthlySkipsShortMonths(t *testing.T) {
	body := "BEGIN:VEVENT\r\nDTSTART:20261231T090000Z\r\nDTEND:20261231T100000Z\r\nRRULE:FREQ=MONTHLY;COUNT=3\r\nEND:VEVENT\r\n"
	evs, _ := parse(t, body, "2026-12-01 00:00", "2027-12-31 00:00")
	want := []string{"2026-12-31", "2027-01-31", "2027-03-31"}
	if len(evs) != 3 {
		t.Fatalf("got %d", len(evs))
	}
	for i, e := range evs {
		if e.Start.Format("2006-01-02") != want[i] {
			t.Errorf("%d: %s", i, e.Start.Format("2006-01-02"))
		}
	}
}

func TestYearly(t *testing.T) {
	body := "BEGIN:VEVENT\r\nDTSTART:20240229T090000Z\r\nDTEND:20240229T100000Z\r\nRRULE:FREQ=YEARLY;COUNT=2\r\nEND:VEVENT\r\n"
	evs, _ := parse(t, body, "2024-01-01 00:00", "2040-01-01 00:00")
	if len(evs) != 2 || evs[1].Start.Year() != 2028 {
		t.Fatalf("%v", evs)
	}
}

func TestExdate(t *testing.T) {
	body := "BEGIN:VEVENT\r\nDTSTART:20261207T090000Z\r\nDTEND:20261207T100000Z\r\nRRULE:FREQ=DAILY;COUNT=3\r\nEXDATE:20261208T090000Z\r\nEND:VEVENT\r\n"
	evs, _ := parse(t, body, "2026-12-01 00:00", "2026-12-31 00:00")
	if len(evs) != 2 {
		t.Fatalf("got %d", len(evs))
	}
}

func TestRecurrenceStopsAtWindowEnd(t *testing.T) {
	body := "BEGIN:VEVENT\r\nDTSTART:20261207T090000Z\r\nDTEND:20261207T100000Z\r\nRRULE:FREQ=DAILY\r\nEND:VEVENT\r\n"
	evs, _ := parse(t, body, "2026-12-07 00:00", "2026-12-10 00:00")
	if len(evs) != 3 {
		t.Fatalf("got %d", len(evs))
	}
}

func TestRecurringKeepsWallClockAcrossDST(t *testing.T) {
	// US clocks went forward on 2027-03-14; a 09:00 New York event stays at 09:00 local.
	body := "BEGIN:VEVENT\r\nDTSTART;TZID=America/New_York:20270312T090000\r\nDTEND;TZID=America/New_York:20270312T100000\r\nRRULE:FREQ=DAILY;COUNT=4\r\nEND:VEVENT\r\n"
	evs, _ := parse(t, body, "2027-03-01 00:00", "2027-04-01 00:00")
	if len(evs) != 4 {
		t.Fatalf("got %d", len(evs))
	}
	if evs[0].Start.UTC().Hour() != 14 || evs[3].Start.UTC().Hour() != 13 {
		t.Errorf("UTC hours %d and %d", evs[0].Start.UTC().Hour(), evs[3].Start.UTC().Hour())
	}
}

func TestUnsupportedRuleWarns(t *testing.T) {
	body := "BEGIN:VEVENT\r\nDTSTART:20261207T090000Z\r\nDTEND:20261207T100000Z\r\nRRULE:FREQ=MONTHLY;BYDAY=2TU\r\nEND:VEVENT\r\n"
	evs, w := parse(t, body, "2026-12-01 00:00", "2027-01-31 00:00")
	if len(evs) != 0 || len(w) != 1 || !strings.Contains(w[0], "not supported") {
		t.Fatalf("%v %v", evs, w)
	}
}

func TestBadRuleValues(t *testing.T) {
	for _, r := range []string{"FREQ=HOURLY", "FREQ=DAILY;INTERVAL=0", "FREQ=DAILY;COUNT=x", "FREQ=WEEKLY;BYDAY=XX", "INTERVAL=2"} {
		body := "BEGIN:VEVENT\r\nDTSTART:20261207T090000Z\r\nDTEND:20261207T100000Z\r\nRRULE:" + r + "\r\nEND:VEVENT\r\n"
		evs, w := parse(t, body, "2026-12-01 00:00", "2027-01-31 00:00")
		if len(evs) != 0 || len(w) != 1 {
			t.Errorf("%s: %v %v", r, evs, w)
		}
	}
}

func TestParseDuration(t *testing.T) {
	good := map[string]time.Duration{
		"PT30M": 30 * time.Minute, "PT1H": time.Hour, "P1D": 24 * time.Hour,
		"P1W": 7 * 24 * time.Hour, "P1DT2H": 26 * time.Hour, "PT90S": 90 * time.Second,
	}
	for in, want := range good {
		got, err := parseDuration(in)
		if err != nil || got != want {
			t.Errorf("%s: %v %v", in, got, err)
		}
	}
	for _, in := range []string{"", "P", "PT", "30M", "PT1X", "P1H", "PTM", "PT5"} {
		if _, err := parseDuration(in); err == nil {
			t.Errorf("%q should fail", in)
		}
	}
}

func TestQuotedParamWithColon(t *testing.T) {
	p, ok := parseProperty(`ATTENDEE;CN="Doe: John":mailto:j@example.com`)
	if !ok || p.params["CN"] != "Doe: John" || p.value != "mailto:j@example.com" {
		t.Errorf("%+v", p)
	}
}
