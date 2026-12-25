# csvcheck

## Problem

A CSV that "looks fine" often is not: one row has an extra comma, a field has an unescaped `"` in it (`15" monitor`), the file was saved as Windows-1252, or a header name appears twice. The importer then fails with an unhelpful message, or worse, loads shifted columns without complaint. Finding the bad row by eye in a 50,000-line file is slow, and a quoted field that contains a line break makes `awk` or `wc -l` line counts wrong.

## Solution

`csvcheck` reads one or more CSV files and reports each structural problem with the physical line number where its record starts. It does not load the data into anything or guess types; it only checks that the file is well formed. Zero dependencies, Node 18 or newer.

## Features

- Rows with too many or too few fields compared with the header
- Unterminated quotes, stray quotes inside unquoted fields, text after a closing quote
- Quoted fields that span lines are handled, and line numbers stay correct after them
- Duplicate headers (case-insensitive), empty header names, headers with surrounding spaces
- Invalid UTF-8 (with the line of the first bad byte), UTF-16 files, NUL bytes, UTF-8 BOM
- Mixed line endings (CRLF / LF / CR)
- Blank lines in the middle of the data (trailing blank lines are ignored)
- Delimiter detection for comma, semicolon, tab and pipe, or set it yourself
- Reads standard input, optional JSON output, exit codes for scripts

## Install

```
cd csvcheck
node cli.js --help
```

Optionally `npm link` to get a `csvcheck` command.

## Usage

```
node cli.js data.csv
node cli.js a.csv b.csv --json
cat export.csv | node cli.js -
node cli.js -d semicolon -n 0 europe.csv
node cli.js --no-warnings data.csv
```

Example output:

```
orders.csv: 3 issues
  line 1 error [duplicate-header] header "id" repeats column 1 (column 3)
  line 2 error [ragged] expected 3 fields, found 2
  line 7 warning [blank-line] blank line between records
```

Options:

| Option | Meaning |
|--------|---------|
| `-d, --delimiter X` | `comma`, `semicolon`, `tab`, `pipe`, or a single character. Default: detect |
| `-n, --max-issues N` | Show at most N issues per file (default 50, 0 for all) |
| `-w, --no-warnings` | Hide warnings (BOM, blank lines, mixed line endings, header spaces) |
| `--json` | JSON output |

Exit codes: `0` no issues, `1` issues found, `2` bad usage or a file could not be read.

## Configuration

None. No environment variables, no config files.

## Project structure

```
csvcheck/
  lib.js        decoding, delimiter detection, the record parser and the checks
  cli.js        argument parsing and output
  lib.test.js   tests for the checks
  cli.test.js   tests for arguments, exit codes and output
  package.json
```

## Tests

```
cd csvcheck
npm test        # or: node --test
```

38 tests cover clean files, ragged rows, quoted newlines, escaped quotes, each quote error, headers, line endings, BOM, invalid UTF-8, UTF-16, NUL bytes, empty and header-only files, delimiter detection, and the CLI error paths and exit codes. All pass on Node 22. Only Linux and Node 22 were tried.

## Limitations

- One unclosed quote makes everything after it ambiguous. The checker reports the line where the quote opened, but follow-on errors further down may be consequences of it rather than separate problems.
- Only the first 20 non-empty lines are used for delimiter detection; a file with a single column defaults to comma. Use `-d` when in doubt.
- Encoding check is "valid UTF-8 or not". It does not tell Latin-1 from Windows-1252, and a file that is valid UTF-8 but was meant as something else is not caught.
- It does not check values (types, dates, ranges), only structure.
- Files are read fully into memory; very large files (hundreds of MB) will use that much RAM.
- Backslash-escaped quotes (`\"`) are not RFC 4180 and are reported as quote errors.
- Not tested against real-world exports from specific tools such as Excel or database dumps; the tests use hand-made samples.

## Future improvements

- Streaming mode for very large files
- A `--fix` option for safe repairs such as stripping a BOM or normalising line endings
- Optional per-column checks (all numeric, no empty values)
