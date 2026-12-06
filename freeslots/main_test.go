package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var fixedNow = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

func runCLI(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb, fixedNow)
	return code, out.String(), errb.String()
}

func TestCLITwoCalendars(t *testing.T) {
	code, out, errs := runCLI("--tz", "UTC", "--from", "2026-12-07", "--to", "2026-12-07",
		"testdata/alice.ics", "testdata/bob.ics")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	// Busy: 09:00-10:30 (alice), 10:00-12:00 (bob), 13:00-14:00 (alice daily sync).
	for _, want := range []string{"12:00-13:00", "14:00-17:00"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "09:00") || strings.Contains(out, "10:00-") {
		t.Errorf("busy time leaked into output:\n%s", out)
	}
}

func TestCLIAllDayBlocksWholeDay(t *testing.T) {
	code, out, _ := runCLI("--tz", "UTC", "--from", "2026-12-09", "--to", "2026-12-09", "testdata/bob.ics")
	if code != 1 || !strings.Contains(out, "No common free time") {
		t.Fatalf("code %d out %q", code, out)
	}
	code, out, _ = runCLI("--tz", "UTC", "--from", "2026-12-09", "--to", "2026-12-09", "--ignore-all-day", "testdata/bob.ics")
	if code != 0 {
		t.Fatalf("code %d out %q", code, out)
	}
}

func TestCLIJSON(t *testing.T) {
	code, out, _ := runCLI("--tz", "UTC", "--from", "2026-12-07", "--to", "2026-12-07", "--json", "testdata/alice.ics")
	if code != 0 {
		t.Fatal(code)
	}
	var v struct {
		Timezone string
		Slots    []struct {
			Start, End string
			Minutes    int
		}
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("bad json: %v\n%s", err, out)
	}
	if v.Timezone != "UTC" || len(v.Slots) != 2 || v.Slots[0].Minutes != 150 {
		t.Errorf("%+v", v)
	}
}

func TestCLIJSONEmptyIsArray(t *testing.T) {
	code, out, _ := runCLI("--tz", "UTC", "--from", "2026-12-09", "--to", "2026-12-09", "--json", "testdata/bob.ics")
	if code != 1 || !strings.Contains(out, `"slots": []`) {
		t.Errorf("code %d out %s", code, out)
	}
}

func TestCLIDefaultsToToday(t *testing.T) {
	code, out, _ := runCLI("--tz", "UTC", "testdata/alice.ics")
	// fixedNow is Sunday 2026-12-06, so the first listed working day is Monday the 7th.
	if code != 0 || !strings.Contains(out, "Mon 2026-12-07") {
		t.Errorf("code %d out %s", code, out)
	}
}

func TestCLIErrors(t *testing.T) {
	cases := [][]string{
		{},
		{"--tz", "UTC", "nosuchfile.ics"},
		{"--tz", "UTC", "testdata/notcal.ics"},
		{"--tz", "Nowhere/Land", "testdata/alice.ics"},
		{"--start", "9am", "testdata/alice.ics"},
		{"--start", "17:00", "--end", "09:00", "testdata/alice.ics"},
		{"--from", "07/12/2026", "testdata/alice.ics"},
		{"--from", "2026-12-08", "--to", "2026-12-07", "testdata/alice.ics"},
		{"--from", "2020-01-01", "--to", "2026-01-01", "testdata/alice.ics"},
		{"--days", "someday", "testdata/alice.ics"},
		{"--min", "0s", "testdata/alice.ics"},
		{"--min", "abc", "testdata/alice.ics"},
		{"--buffer", "-5m", "testdata/alice.ics"},
		{"--nope", "testdata/alice.ics"},
	}
	for _, args := range cases {
		code, _, errs := runCLI(args...)
		if code != 2 {
			t.Errorf("%v: code %d, want 2 (stderr %q)", args, code, errs)
		}
	}
}

func TestCLIOneBadFileStillReportsError(t *testing.T) {
	code, _, errs := runCLI("--tz", "UTC", "testdata/alice.ics", "missing.ics")
	if code != 2 || !strings.Contains(errs, "missing.ics") {
		t.Errorf("code %d stderr %q", code, errs)
	}
}

func TestCLIHelp(t *testing.T) {
	code, _, errs := runCLI("--help")
	if code != 0 || !strings.Contains(errs, "usage: freeslots") {
		t.Errorf("code %d %q", code, errs)
	}
}

func TestCLIMinFilter(t *testing.T) {
	// The longest gap on the 7th is 14:00-17:00 (3h), so --min 4h leaves nothing.
	code, out, _ := runCLI("--tz", "UTC", "--from", "2026-12-07", "--to", "2026-12-07", "--min", "4h", "testdata/alice.ics", "testdata/bob.ics")
	if code != 1 || !strings.Contains(out, "No common free time of 4h") {
		t.Errorf("code %d out %s", code, out)
	}
}
