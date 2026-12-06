# freeslots

Reads several `.ics` calendar exports and prints the times when everyone is free.

## The problem

Finding a meeting time across people who use different calendar apps usually means opening each calendar side by side and squinting. Scheduling polls need everyone to sign up, and the free/busy views inside one calendar product do not help when the other people are on another one. Most calendar apps can export an `.ics` file, so the data is available; there is just no small offline tool to combine it. Recurring events, time zones and all-day events are what make doing it by hand error-prone.

## What it does

`freeslots` loads every file you give it, expands recurring events over the date range you ask about, merges all busy time into one set, and prints the gaps inside your working hours.

- Handles `DTSTART`/`DTEND`/`DURATION`, UTC times, `TZID` zones, floating times and all-day events.
- Recurrence: `FREQ=DAILY|WEEKLY|MONTHLY|YEARLY` with `INTERVAL`, `COUNT`, `UNTIL`, `BYDAY` (weekly), `BYMONTHDAY`, and `EXDATE`.
- Recurring events keep their local wall-clock time across daylight saving changes.
- Skips events marked `TRANSP:TRANSPARENT` (shown as free) and `STATUS:CANCELLED`.
- Working hours, working days, minimum slot length and a buffer around events are all options.
- Text or JSON output.
- Unsupported or broken events produce a warning on stderr and are skipped; the rest of the file is still used.

## Install

Needs Go 1.21 or newer. No dependencies.

```
cd freeslots
go build -o freeslots .
```

## Usage

```
freeslots [flags] FILE.ics [FILE.ics ...]

  --tz ZONE          time zone for working hours and floating times (default: TZ or local)
  --from YYYY-MM-DD  first day (default: today)
  --to YYYY-MM-DD    last day, inclusive (default: 6 days after --from)
  --start HH:MM      working day start (default 09:00)
  --end HH:MM        working day end (default 17:00)
  --days LIST        days to consider, e.g. mon-fri or mon,wed,sat (default mon-fri)
  --min DURATION     shortest slot to report, e.g. 45m, 1h (default 30m)
  --buffer DURATION  gap to keep before and after every event (default 0)
  --json             print JSON
  --ignore-all-day   do not treat all-day events as busy
```

Example, using the files in `testdata/`:

```
$ freeslots --tz Europe/London --from 2026-12-07 --to 2026-12-09 testdata/alice.ics testdata/bob.ics
Mon 2026-12-07  12:00-13:00  (1h)
                14:00-17:00  (3h)
Tue 2026-12-08  09:00-13:00  (4h)
                14:00-17:00  (3h)

4 slot(s) across 2 calendars, times in Europe/London
```

Wednesday is missing because one calendar has an all-day "Out of office" event.

Exit codes: 0 at least one slot found, 1 no common free time, 2 bad arguments or unreadable file.

## Configuration

No config file. The `TZ` environment variable is used as the default time zone if `--tz` is not given.

## Project structure

- `main.go` - flags, file loading, output
- `ics.go` - iCalendar parsing and recurrence expansion
- `slots.go` - merging busy time and computing free intervals, plus small parsers for times and day lists
- `*_test.go` - unit tests and CLI tests
- `testdata/` - invented sample calendars

## Tests

```
cd freeslots
go test ./...
```

The tests cover plain events, folded lines, durations, time zones, floating times, all-day events, every supported recurrence rule including DST and month-length edge cases, exceptions, cancelled and transparent events, malformed events, empty and non-calendar files, the free-slot arithmetic (overlaps, buffers, minimum length, weekends, other zones) and the CLI (flags, JSON, exit codes, error cases).

## Limitations

- Not implemented: `BYDAY` with a position such as `2TU` or `-1FR`, `BYSETPOS`, `BYMONTH`, `BYYEARDAY`, `HOURLY` and finer frequencies, `RDATE`, `WKST` other than Monday. Events using these are skipped with a warning, which means they will not block any time. Check the warnings.
- Edited single occurrences of a recurring event (`RECURRENCE-ID` overrides) are read as separate events, so the original occurrence is still treated as busy.
- Only `.ics` files are read; there is no fetching from calendar URLs.
- Tentative events count as busy.
- Tested only against hand-written sample files and the RFC 5545 rules as I understand them, not against real exports from Google, Outlook or Apple calendars. Real files may use constructs that are not handled (for example Windows time zone names in `TZID`, which are reported as unknown zones).
- Daylight saving gaps (a working window that does not exist on one day) were not tested specifically.

## Future improvements

- Positional `BYDAY`, `RECURRENCE-ID` overrides and `RDATE`.
- Windows time zone name mapping.
- Per-person working hours in different zones.
- Show who is busy in the nearly-free slots ("everyone but one person").
