package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func d(s string) time.Time {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return t
}

func mustParse(t *testing.T, text string) *Config {
	t.Helper()
	cfg, errs := Parse(text)
	if len(errs) > 0 {
		t.Fatalf("unexpected parse errors: %v", errs)
	}
	return cfg
}

func TestParseDuration(t *testing.T) {
	ok := map[string]int{"3": 180, "1.5": 90, "3h": 180, "90m": 90, "1h30m": 90, "0.5h": 30, " 2H ": 120}
	for in, want := range ok {
		got, err := ParseDuration(in)
		if err != nil || got != want {
			t.Errorf("ParseDuration(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "0", "0h", "-2", "2x", "1h30", "h", "101h", "1..5"} {
		if _, err := ParseDuration(in); err == nil {
			t.Errorf("ParseDuration(%q) should fail", in)
		}
	}
}

func TestParseValid(t *testing.T) {
	cfg := mustParse(t, "\ufeffstart: 2026-12-28\nhours-per-day: 3\ndays-off: Sunday, sat, 2027-01-01\nreview-gaps: 2, 5\nreview-minutes: 20m\n# note\nexam Organic Chemistry 2027-01-14 # trailing\n  Bonding: basics 2h\n")
	if !cfg.HasStart || cfg.Start != d("2026-12-28") || cfg.DayMinutes != 180 || cfg.ReviewMinutes != 20 {
		t.Fatalf("settings wrong: %+v", cfg)
	}
	if !cfg.DaysOffWeek[time.Sunday] || !cfg.DaysOffWeek[time.Saturday] || !cfg.DaysOffDate["2027-01-01"] {
		t.Errorf("days off wrong: %+v %+v", cfg.DaysOffWeek, cfg.DaysOffDate)
	}
	if len(cfg.ReviewGaps) != 2 || cfg.ReviewGaps[1] != 5 {
		t.Errorf("gaps: %v", cfg.ReviewGaps)
	}
	if len(cfg.Exams) != 1 || cfg.Exams[0].Name != "Organic Chemistry" || cfg.Exams[0].Topics[0].Name != "Bonding: basics" {
		t.Errorf("exam parse wrong: %+v", cfg.Exams[0])
	}
}

func TestParseCRLFAndNoReviews(t *testing.T) {
	cfg := mustParse(t, "review-gaps: none\r\nexam A 2027-02-01\r\n x 1h\r\n")
	if len(cfg.ReviewGaps) != 0 {
		t.Errorf("gaps should be empty: %v", cfg.ReviewGaps)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"empty":          "",
		"only comments":  "# nothing\n",
		"no exam":        "hours-per-day: 3\n",
		"topic before":   "Bonding 2h\nexam A 2027-01-01\n x 1\n",
		"bad date":       "exam A 2027-13-45\n x 1\n",
		"exam no date":   "exam A\n",
		"bad duration":   "exam A 2027-01-01\n x lots\n",
		"topic no time":  "exam A 2027-01-01\n lonely\n",
		"exam no topics": "exam A 2027-01-01\n",
		"bad gap":        "review-gaps: 0\nexam A 2027-01-01\n x 1\n",
		"bad day off":    "days-off: funday\nexam A 2027-01-01\n x 1\n",
		"over 24h":       "hours-per-day: 25\nexam A 2027-01-01\n x 1\n",
		"duplicate exam": "exam A 2027-01-01\n x 1\nexam a 2027-01-02\n y 1\n",
		"bad start":      "start: tomorrow\nexam A 2027-01-01\n x 1\n",
	}
	for name, in := range cases {
		if _, errs := Parse(in); len(errs) == 0 {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestParseReportsLineNumbers(t *testing.T) {
	_, errs := Parse("exam A 2027-01-01\n x 1\n y nope\n")
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "line 3") {
		t.Errorf("want one error naming line 3, got %v", errs)
	}
}

func minutesFor(res *Result, kind string) int {
	n := 0
	for _, s := range res.Sessions {
		if s.Kind == kind {
			n += s.Minutes
		}
	}
	return n
}

func TestScheduleEarliestExamFirst(t *testing.T) {
	cfg := mustParse(t, "hours-per-day: 2\nreview-gaps: none\nexam Late 2027-01-10\n a 2h\nexam Soon 2027-01-05\n b 2h\n")
	res, err := Schedule(cfg, d("2027-01-01"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sessions) != 2 || res.Sessions[0].Exam != "Soon" || res.Sessions[0].Date != d("2027-01-01") {
		t.Errorf("sessions: %+v", res.Sessions)
	}
	if len(res.Short) != 0 {
		t.Errorf("unexpected shortfall %+v", res.Short)
	}
}

func TestScheduleSplitsTopicAcrossDays(t *testing.T) {
	cfg := mustParse(t, "hours-per-day: 2\nreview-gaps: none\nexam A 2027-01-10\n big 5h\n")
	res, _ := Schedule(cfg, d("2027-01-01"))
	if minutesFor(res, "study") != 300 || len(res.Sessions) != 3 {
		t.Errorf("sessions: %+v", res.Sessions)
	}
	for _, s := range res.Sessions {
		if s.Minutes > 120 {
			t.Errorf("day over capacity: %+v", s)
		}
	}
}

func TestScheduleShortfall(t *testing.T) {
	cfg := mustParse(t, "hours-per-day: 2\nreview-gaps: none\nexam A 2027-01-03\n big 10h\n")
	res, _ := Schedule(cfg, d("2027-01-01"))
	if len(res.Short) != 1 || res.Short[0].Minutes != 360 {
		t.Errorf("short: %+v", res.Short)
	}
}

func TestScheduleNoStudyOnExamDayOrAfter(t *testing.T) {
	cfg := mustParse(t, "hours-per-day: 8\nexam A 2027-01-03\n x 1h\nexam B 2027-01-08\n y 20h\n")
	res, _ := Schedule(cfg, d("2027-01-01"))
	for _, s := range res.Sessions {
		ed := d("2027-01-03")
		if s.Exam == "B" {
			ed = d("2027-01-08")
		}
		if !s.Date.Before(ed) {
			t.Errorf("session on or after exam day: %+v", s)
		}
	}
}

func TestScheduleDaysOff(t *testing.T) {
	cfg := mustParse(t, "hours-per-day: 1\ndays-off: sat, sun, 2027-01-04\nreview-gaps: none\nexam A 2027-01-10\n x 4h\n")
	res, _ := Schedule(cfg, d("2027-01-01")) // Friday
	for _, s := range res.Sessions {
		if wd := s.Date.Weekday(); wd == time.Saturday || wd == time.Sunday || s.Date == d("2027-01-04") {
			t.Errorf("session on a day off: %+v", s)
		}
	}
	if minutesFor(res, "study") != 240 {
		t.Errorf("not all study placed: %+v", res.Sessions)
	}
}

func TestScheduleReviewsUseSpareTimeOnly(t *testing.T) {
	cfg := mustParse(t, "hours-per-day: 2\nreview-gaps: 1,3\nreview-minutes: 30\nexam A 2027-01-20\n x 2h\n")
	res, _ := Schedule(cfg, d("2027-01-01"))
	if minutesFor(res, "review") != 60 {
		t.Fatalf("want two reviews, got %+v", res.Sessions)
	}
	for _, s := range res.Sessions {
		if s.Kind == "review" && !s.Date.After(d("2027-01-01")) {
			t.Errorf("review on the study day: %+v", s)
		}
	}
	if res.Reviews["A"] != [2]int{2, 0} {
		t.Errorf("review counts: %v", res.Reviews)
	}
}

func TestScheduleReviewsDroppedWhenNoTime(t *testing.T) {
	cfg := mustParse(t, "hours-per-day: 2\nreview-gaps: 1\nexam A 2027-01-03\n x 4h\n")
	res, _ := Schedule(cfg, d("2027-01-01"))
	if res.Reviews["A"][0] != 0 || res.Reviews["A"][1] != 1 {
		t.Errorf("review counts: %v", res.Reviews)
	}
	if len(res.Short) != 0 {
		t.Errorf("study should fit: %+v", res.Short)
	}
}

func TestScheduleRejectsPastExam(t *testing.T) {
	cfg := mustParse(t, "exam A 2027-01-01\n x 1h\n")
	if _, err := Schedule(cfg, d("2027-01-01")); err == nil {
		t.Error("exam on the start day should be rejected")
	}
	if _, err := Schedule(cfg, d("2027-02-01")); err == nil {
		t.Error("exam before the start day should be rejected")
	}
}

func TestScheduleAllDaysOff(t *testing.T) {
	cfg := mustParse(t, "days-off: mon,tue,wed,thu,fri,sat,sun\nexam A 2027-01-10\n x 1h\n")
	res, err := Schedule(cfg, d("2027-01-01"))
	if err != nil || len(res.Short) != 1 || len(res.Sessions) != 0 {
		t.Errorf("res=%+v err=%v", res, err)
	}
}

func TestFmtMinutes(t *testing.T) {
	for in, want := range map[int]string{45: "45m", 60: "1h", 150: "2h 30m", 0: "0m"} {
		if got := FmtMinutes(in); got != want {
			t.Errorf("FmtMinutes(%d)=%q want %q", in, got, want)
		}
	}
}

const sample = "start: 2026-12-28\nhours-per-day: 4\nexam Biology, part 1 2027-01-20\n  Cell structure 3h\n  Genetics 5h\n"

func runCLI(args []string, stdin string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errb, d("2026-12-26"))
	return code, out.String(), errb.String()
}

func TestRunTextFromStdin(t *testing.T) {
	code, out, errs := runCLI([]string{"-"}, sample)
	if code != 0 || errs != "" {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if !strings.Contains(out, "Mon 2026-12-28") || !strings.Contains(out, "study") || !strings.Contains(out, "8h of study planned") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestRunStartFlagOverrides(t *testing.T) {
	_, out, _ := runCLI([]string{"--start", "2027-01-05", "-"}, sample)
	if !strings.Contains(out, "2027-01-05") || strings.Contains(out, "2026-12-28") {
		t.Errorf("start flag ignored:\n%s", out)
	}
}

func TestRunDefaultsToToday(t *testing.T) {
	_, out, _ := runCLI([]string{"-"}, strings.Replace(sample, "start: 2026-12-28\n", "", 1))
	if !strings.Contains(out, "Sat 2026-12-26") {
		t.Errorf("should start on the injected today:\n%s", out)
	}
}

func TestRunShortfallExitCode(t *testing.T) {
	code, out, _ := runCLI([]string{"-"}, "start: 2027-01-01\nhours-per-day: 1\nexam A 2027-01-03\n x 10h\n")
	if code != 1 || !strings.Contains(out, "DOES NOT FIT") {
		t.Errorf("code=%d out=%s", code, out)
	}
	code, out, errs := runCLI([]string{"--format", "ics", "-"}, "start: 2027-01-01\nhours-per-day: 1\nexam A 2027-01-03\n x 10h\n")
	if code != 1 || !strings.Contains(errs, "A / x") || strings.Contains(out, "DOES NOT FIT") {
		t.Errorf("code=%d out=%s err=%s", code, out, errs)
	}
}

func TestRunMarkdown(t *testing.T) {
	code, out, _ := runCLI([]string{"--format", "md", "-"}, sample)
	if code != 0 || !strings.HasPrefix(out, "# Revision plan") || !strings.Contains(out, "- [ ] Biology, part 1: Genetics") {
		t.Errorf("code=%d out=%s", code, out)
	}
}

func TestRunICS(t *testing.T) {
	code, out, _ := runCLI([]string{"--format", "ics", "-"}, "start: 2027-01-01\nexam A; B 2027-01-03\n x, y 1h\n")
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	for _, want := range []string{"BEGIN:VCALENDAR\r\n", "DTSTART;VALUE=DATE:20270103\r\n", "SUMMARY:EXAM: A\\; B\r\n", "x\\, y", "END:VCALENDAR\r\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("ics missing %q:\n%s", want, out)
		}
	}
	if strings.Count(out, "BEGIN:VEVENT") != strings.Count(out, "END:VEVENT") {
		t.Error("unbalanced events")
	}
}

func TestRunErrors(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		stdin string
		want  string
	}{
		{"no args", nil, "", "usage"},
		{"two files", []string{"a", "b"}, "", "usage"},
		{"bad format", []string{"--format", "pdf", "-"}, sample, "unknown format"},
		{"missing file", []string{"/nonexistent/plan.txt"}, "", "cannot read"},
		{"empty stdin", []string{"-"}, "  \n\n", "input is empty"},
		{"bad content", []string{"-"}, "exam A nope\n", "line 1"},
		{"bad start flag", []string{"--start", "x", "-"}, sample, "--start"},
		{"past exam", []string{"--start", "2030-01-01", "-"}, sample, "not after the start"},
		{"unknown flag", []string{"--nope", "-"}, sample, "flag provided"},
	}
	for _, c := range cases {
		code, out, errs := runCLI(c.args, c.stdin)
		if code != 2 || !strings.Contains(errs, c.want) || out != "" {
			t.Errorf("%s: code=%d out=%q err=%q", c.name, code, out, errs)
		}
	}
}

func TestRunReadsFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "plan.txt")
	if err := os.WriteFile(p, []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCLI([]string{p}, "")
	if code != 0 || !strings.Contains(out, "Genetics") {
		t.Errorf("code=%d out=%s", code, out)
	}
}
