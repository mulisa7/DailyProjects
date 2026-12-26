# revplan

Turns a list of exams and topics into a day by day revision plan with spaced reviews.

## The problem

Working out what to study on which day before several exams is a spreadsheet chore. It gets redone every time an exam moves or a day is lost. Most revision timetable tools are websites that want an account, or they only draw a blank grid and leave the arithmetic to you.

## The solution

You write the exams, the topics and how long each topic needs in a plain text file. `revplan` fills the days. It works on the earliest exam first and respects a daily hour limit and days off. It then uses any spare time to add short review sessions of topics you have already finished. If something cannot fit before its exam, it says which topic and by how much, and exits with code 1.

## Features

- Plain text input, no account and no network.
- Earliest exam first; topics are split across days when they are longer than a day's limit.
- No study is scheduled on or after an exam's date.
- Spaced reviews (default 1, 3 and 7 days after a topic is finished) that only use leftover time, so they never push out new study.
- Days off by weekday or by date.
- Output as text, Markdown checklist, or an `.ics` file of all-day events that any calendar app can import.
- Parse errors are reported together, with line numbers.

## Install

Needs Go 1.21 or newer.

```
cd revplan
go build -o revplan .
```

## Usage

```
revplan [--format text|md|ics] [--start YYYY-MM-DD] FILE
```

`FILE` can be `-` to read standard input.

Example input (`plan.txt`):

```
start: 2026-12-28
hours-per-day: 4
days-off: sun, 2027-01-01
review-gaps: 1, 3, 7
review-minutes: 30

exam Biology 2027-01-20
  Cell structure 3h
  Genetics 5h

exam Chemistry 2027-01-14
  Bonding 2h
  Acids and bases 90m
```

```
revplan plan.txt
revplan --format md plan.txt > plan.md
revplan --format ics plan.txt > plan.ics
```

Exit codes: 0 when everything fits, 1 when some study time does not fit (the plan is still printed), 2 for bad input or usage.

## Configuration

All settings are optional lines of the form `key: value` in the input file.

| Key | Default | Meaning |
|-----|---------|---------|
| `start` | today (UTC date) | First day of the plan. `--start` overrides it. |
| `hours-per-day` | 4 | Study time available on each working day. |
| `days-off` | none | Comma list of weekdays (`sat`, `sunday`) and dates (`2027-01-01`). |
| `review-gaps` | `1,3,7` | Days after finishing a topic to review it. `none` turns reviews off. |
| `review-minutes` | 30 | Length of one review. A bare number means minutes. |

An `exam NAME YYYY-MM-DD` line starts an exam. Every line after it, until the next `exam` line, is a topic: a name followed by a time. Times can be `3` or `3h` (hours), `1.5h`, `90m` or `1h30m`. A `#` starts a comment.

## Project structure

```
plan.go          parsing and scheduling
main.go          command line, text, Markdown and ICS output
revplan_test.go  tests
```

## Tests

```
cd revplan
go test ./...
```

The tests cover duration parsing, the input format and its errors, scheduling order, splitting, days off, shortfalls, review placement and dropping, and the command line including each output format and exit code.

## Limitations

- The scheduler is greedy: earliest exam first, topics in file order. It does not weigh difficulty or balance subjects across a day, so a day can be all one subject.
- Reviews are placed only in spare time. When the plan is tight you get few or no reviews, and the summary says how many were left out.
- Reviews fall a week after finishing a topic at the latest, so a topic finished early is not reviewed again near the exam.
- Sessions have no clock times, only a day and a length. Calendar export uses all-day events.
- "Today" is the UTC date, which can be a day off near midnight in other time zones. Use `--start` if it matters.
- Not tested: importing the `.ics` into real calendar apps (the output was only checked against the format by the tests), and very large inputs.

## Future improvements

- Per-topic priority or difficulty.
- Re-planning from a progress file that marks topics as done.
- Optional daily start time so sessions appear at set hours in the calendar.
