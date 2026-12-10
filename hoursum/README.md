# hoursum

Adds up the time ranges in a plain text time log and reports hours per project and per day.

## The problem

Plenty of people keep their hours in a text file because it is faster than opening a tracking app: `9:00-12:30 acme homepage`. At the end of the week they still have to add it up by hand, or paste it into a spreadsheet and fight with time formats. Questions on forums about totalling ranges like `9:00-12:30` come up regularly, and the usual answers are one-off Perl or awk scripts that break on am/pm, shifts past midnight or typos.

## The solution

A small command line program that reads the log, checks every line, and prints totals by project, by day and overall. Lines it cannot read are reported with their line number instead of being silently skipped or counted as zero.

## Log format

```
# comments start with a hash
2026-03-02
9:00-12:30 acme homepage redesign
13:00-14:00 beta: standup and email
9-10am, 11:00-11:30 acme      # several ranges on one line
22:00-01:30 oncall            # end before start means past midnight

2026-03-03
9-17 acme
```

- A line holding only `YYYY-MM-DD` sets the date for the lines below it.
- A time is `H`, `H:MM`, `HH:MM`, or with `am`/`pm` (`9am`, `5:30pm`). `24:00` is accepted as an end time.
- A range is `start-end` with no spaces around the dash. Several ranges can share a line, separated by commas or spaces.
- The first word after the ranges is the project (a trailing colon is dropped). The rest is a free note. Project names are matched case-insensitively.
- If an end is earlier than its start the range is taken to cross midnight and 24 hours are added.
- Because of how ranges are detected, a note must not start with a digit when it follows a range.

## Install

Needs a Rust toolchain (tested with cargo 1.97). No dependencies.

```
cd hoursum
cargo build --release
# binary: target/release/hoursum
```

## Usage

```
hoursum [options] [FILE|-]
```

Reads standard input when no file is given.

| Option | Meaning |
|--------|---------|
| `--from DATE` / `--to DATE` | Only entries in that date range, inclusive. Entries with no date are left out when either is used. |
| `--project NAME` | Only this project |
| `--round N` | Round every range up to a multiple of N minutes before totalling |
| `--rate AMOUNT` | Also print total hours multiplied by AMOUNT |
| `--csv` | Print per-project totals as CSV (`project,minutes,hours`) |

Example:

```
$ hoursum --from 2026-03-02 --rate 60 week.txt
By project
  acme      5h00m     5.00
  beta      1h00m     1.00

By day
  2026-03-02     4h30m     4.50
  2026-03-03     1h30m     1.50

Total: 6h00m (6.00 hours)
At 60.00 per hour: 360.00
```

Exit codes: `0` success, `1` some lines could not be parsed (the rest are still totalled), `2` bad options or unreadable file. Parse errors, and warnings about overlapping ranges on the same day, go to stderr.

## Configuration

None. There are no environment variables or config files.

## Project structure

```
hoursum/
  Cargo.toml
  src/lib.rs     parsing, filtering, totals, rendering
  src/main.rs    argument handling and I/O
  tests/cli.rs   runs the built binary
```

## Tests

```
cd hoursum
cargo test
```

Unit tests cover time and date parsing, am/pm edge cases (12am, 12pm), midnight crossing, comments, blank input, malformed lines, non-ASCII text, rounding, filters, overlaps and CSV quoting. The CLI tests check exit codes, stdin input, a missing file and invalid options.

## Limitations

- Ranges are minutes only; seconds are not supported.
- A range that crosses midnight is counted entirely under the date it started on.
- Overlap checking is per date and only warns; overlapping time is still counted twice.
- A range with equal start and end is an error rather than 24 hours.
- Dates are only used for grouping and filtering. There is no weekly or monthly rollup yet.
- Only UTF-8 files are read.
- Tested on Linux only. Not tested on very large logs.

## Future improvements

- Weekly and monthly summaries
- Per-project rates
- A tag syntax for billable and non-billable time
- Optional unpaid break syntax such as `-30m`
