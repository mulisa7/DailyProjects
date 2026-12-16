# chartsvg

## Problem

Getting a simple chart out of a CSV usually means opening a spreadsheet, exporting a PNG, or installing matplotlib or a charting library just to put one picture in a README or report. The result is a bitmap that gets blurry and cannot be edited or diffed.

## Solution

A single-file Python script that reads a CSV (first column is the label, other columns are series) and writes a standalone SVG line or bar chart. It uses only the standard library, so it runs anywhere Python 3.8+ does.

## Features

- Line and grouped bar charts, several series per chart
- Axis ticks on round numbers (1, 2, 5 times a power of ten), bars always start at zero
- Blank cells become gaps in a line instead of dropping to zero
- Thousands separators like `"1,200"` are accepted; text-only columns are skipped
- Label thinning when there are too many to fit
- Titles and labels are XML-escaped, so the output is valid SVG
- Reads a file or stdin, writes a file or stdout; custom delimiter
- Exit codes: 0 ok, 1 bad input or I/O error, 2 usage error

## Install

No install. Copy `chartsvg.py` somewhere, or run it from a clone:

```
git clone https://github.com/mulisa7/DailyProjects
cd DailyProjects/chartsvg
```

## Usage

```
python3 chartsvg.py sales.csv -o sales.svg
python3 chartsvg.py sales.csv -k bar -t "Sales by month" -o sales.svg
python3 chartsvg.py sales.csv -c sales -c costs --zero -o out.svg
cat data.csv | python3 chartsvg.py - -d ';' > chart.svg
```

Example input:

```
month,sales,costs
Jan,10,4
Feb,25,8
Mar,18,9
```

Options: `-k line|bar`, `-t TITLE`, `-c COLUMN` (repeatable), `-d DELIM`, `--width`, `--height`, `--zero` (include 0 on a line chart's y axis), `-o FILE`.

## Configuration

None. No environment variables or config files.

## Project structure

```
chartsvg/
  chartsvg.py            the whole tool: parsing, tick maths, SVG, CLI
  tests/test_chartsvg.py unit and CLI tests
```

## Tests

```
cd chartsvg
python3 -m unittest discover -s tests
```

The tests cover tick calculation (including flat and negative data), CSV parsing errors, rendering (SVG parsed back with ElementTree), and the CLI (stdin, files, BOM, missing file, bad UTF-8, exit codes).

## Limitations

- Only line and bar charts. No pie, scatter, stacked bars or secondary axis.
- Labels are treated as text; a date column is not spaced by real time, each row is equally spaced.
- Legend width is estimated from character count, so very long series names can overlap.
- Only UTF-8 input. No colour customisation (fixed six-colour palette that repeats after six series).
- Tested by unit tests and by opening one generated bar chart in Chromium. Line charts and other browsers or SVG editors were not visually checked.

## Future improvements

- Date axes spaced by actual time
- Stacked bars and a scatter mode
- Custom colours and dark theme
- Axis titles
