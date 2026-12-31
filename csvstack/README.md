# csvstack

Stack several CSV files into one, matching columns by name instead of position.

## The problem

Exports from different people, months or systems rarely have identical columns. One file is `id,name`, the next is `name,id`, a third adds `email`. Pasting them together in a spreadsheet, or running `cat`, misaligns the data. Quick scripts tend to break on BOMs, semicolon-delimited files or quoted newlines.

## The solution

`csvstack` reads each file, finds its header, and writes one CSV with the union of all columns in first-seen order. Cells for columns a file does not have are left empty. It can add a column with the source file name.

## Features

- Matches columns by name, ignoring order; optional case-insensitive matching.
- Per-file delimiter detection (comma, semicolon, tab, pipe) and BOM removal; UTF-8 with a Windows-1252 fallback.
- Handles quoted commas and newlines.
- Reports new or missing columns and ragged rows on stderr.
- `--strict` turns column differences and ragged rows into errors.
- Refuses to overwrite an input file.
- Exit codes: 0 ok, 1 output written but rows were padded or trimmed, 2 error and nothing written.

## Install

Needs Python 3.8 or newer. No dependencies.

```
git clone https://github.com/mulisa7/DailyProjects.git
cd DailyProjects/csvstack
python3 csvstack.py --help
```

## Usage

```
python3 csvstack.py jan.csv feb.csv mar.csv -o q1.csv
python3 csvstack.py *.csv --source -i > all.csv
python3 csvstack.py a.csv b.csv --strict
```

Options:

| Option | Meaning |
|---|---|
| `-o FILE` | write to FILE instead of stdout |
| `-i` | match column names ignoring case (names are always trimmed) |
| `--strict` | error on differing columns or wrong cell counts |
| `--source` | add a column with each row's file name |
| `--source-name NAME` | name for that column (default `source_file`) |
| `-d CHAR` | force the input delimiter for all files |
| `--out-delimiter CHAR` | output delimiter (default comma) |

Example: `a.csv` is `id,name` / `1,Ann`, `b.csv` is `email,id` / `bob@example.com,2`. The output is:

```
id,name,email
1,Ann,
2,,bob@example.com
```

## Configuration

None. No environment variables.

## Project structure

```
csvstack/
  csvstack.py            the tool (single file)
  tests/test_csvstack.py unit and CLI tests
```

## Tests

```
cd csvstack
python3 -m unittest discover -s tests
```

29 tests cover reordered and extra columns, case matching, source column, header-only and blank-line files, ragged rows, quoted newlines, BOM, Windows-1252, delimiter detection, empty, missing and undecodable files, duplicate or empty headers, and exit codes.

## Limitations

- Whole files are held in memory; not meant for multi-gigabyte inputs.
- The delimiter is guessed from the first non-empty line by counting candidates, so a header with a comma-heavy name in a semicolon file can be misdetected; use `-d`.
- Files that are neither UTF-8 nor Windows-1252 are rejected.
- Rows are not de-duplicated and values are never converted or trimmed, apart from header names.
- Tested on Linux only, with small hand-written files. Not tested on very large files or Windows line-ending edge cases beyond what Python's csv module does.

## Future improvements

- Streaming output for large files.
- Column rename mapping (`--map "E-mail=email"`).
- XLSX input.
