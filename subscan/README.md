# subscan

## Problem

Forgotten subscriptions are easy to miss in a bank statement: the same small charge appears every month under a slightly different description ("NETFLIX.COM 881234", "NETFLIX.COM 559021"), buried among hundreds of other rows. Budgeting apps that solve this want a bank login. I wanted something that works on a CSV export, offline.

## Solution

`subscan` reads a transaction CSV, groups rows by a cleaned-up merchant name, and reports the merchants that charge on a regular schedule (weekly, biweekly, monthly, quarterly or yearly). For each one it shows the current amount, the yearly cost, the last charge, the expected next charge, and whether the price changed. Subscriptions whose last charge is too old are treated as lapsed and hidden unless you ask for them.

## Features

- Finds weekly, biweekly, monthly, quarterly and yearly charges; tolerates a few days of drift (weekends, month length).
- Merchant matching ignores reference numbers, card numbers, dates and common prefixes.
- Flags a price change when the latest charge differs from the typical amount by more than 2%.
- One-off purchases at the same merchant (a cafe, a supermarket) are not reported because the gaps are irregular.
- Auto-detects the delimiter (comma, semicolon, tab), a BOM, quoted fields, and amounts like `-12.99`, `(5.00)`, `$1,234.50`, `12,99`, `1.234,50`.
- Handles `YYYY-MM-DD`, and `dd/mm/yyyy` or `mm/dd/yyyy` when the file makes the order clear (or with `--day-first` / `--month-first`).
- Text or JSON output, exit codes for scripting.

## Install

Needs a Rust toolchain (tested with 1.97). No dependencies.

```
cd subscan
cargo build --release
# binary: target/release/subscan
```

## Usage

```
subscan [OPTIONS] <file.csv | ->

--min-count <n>       charges needed to call something recurring (default 3)
--today <YYYY-MM-DD>  reference date for active/lapsed (default: system date)
--tolerance <pct>     allowed amount variation in percent (default 10)
--day-first | --month-first
--date-col <name>  --desc-col <name>  --amount-col <name>
--all                 also list lapsed subscriptions
--json                JSON output
```

Example:

```
$ subscan --today 2025-03-20 statement.csv
MERCHANT    CADENCE       AMOUNT    PER YEAR  LAST        NEXT        NOTES
spotify ab  monthly         9.99      120.03  2025-03-03  2025-04-02

Active total: 120.03 per year (10.00 per month)
```

Exit codes: 0 found something, 1 nothing recurring found, 2 bad input or usage.

## Configuration

No config files or environment variables. Column names are matched case-insensitively against common names (date, description, payee, merchant, memo, amount, value, debit, ...). Use `--date-col`, `--desc-col`, `--amount-col` for anything else.

Spending is decided from the sign: if the file has any negative amount, only negative rows count as spending and positive rows (income, refunds) are ignored. If there are no negatives, all positive rows count.

## Project structure

```
src/lib.rs     dates, CSV and amount parsing, merchant cleanup, detection, output
src/main.rs    argument handling and exit codes
tests/cli.rs   unit-style tests of the library and end-to-end tests of the binary
```

## Tests

```
cargo test
```

13 tests cover monthly/weekly/yearly detection, price changes, lapsed subscriptions, irregular gaps, sign handling, delimiters, BOM, quoting, ambiguous dates, invalid dates and amounts, empty input, header-only input, missing columns, unterminated quotes, and the CLI exit codes.

## Limitations

- Tested only on small invented CSV files, not on real bank exports. Banks differ a lot in how they write descriptions; the merchant cleanup is simple (keeps up to three words that contain no digits).
- Two different services at one merchant (for example two plans from the same company) with similar amounts will be merged into one group.
- A subscription that was billed in several currencies or with a very variable amount (usage-based) may be missed with the default 10% tolerance.
- Charges with fewer than three occurrences are not reported by default, so a new subscription needs a few cycles to show up. Yearly ones need three years of data unless you lower `--min-count`.
- Input must be UTF-8.
- Charges on the same date with the same amount are counted once, which could hide a genuine double charge.

## Future improvements

- A list of merchant aliases supplied by the user.
- Separate groups for the same merchant by amount.
- Currency awareness.
- Reading the common bank formats with split debit/credit columns.
