# unseen

Finds invisible and direction-changing Unicode characters hidden in source files.

## The problem

Some characters take up no space on screen but still change what a compiler or interpreter reads. Bidirectional overrides (U+202E and friends) can make code display in a different order than it executes; this is the "Trojan Source" issue, CVE-2021-42574. Zero-width characters, tag characters and variation selectors can hide text or whole payloads inside what looks like an ordinary line. Pull request reviews cannot catch these by eye, and many editors render them as nothing. People keep re-implementing small one-off scanners for this in CI, and tend to hit the same problems: false positives on emoji, a BOM at the start of files, and tools that print the hidden character back into the terminal.

## The solution

`unseen` is a small Rust command line tool, with no dependencies, that walks files or directories, flags suspicious code points with file, line and column, and prints the line with each hidden character replaced by a visible `<U+XXXX>` marker. It never echoes the raw character. It exits 1 when it finds something, so it can gate a CI job.

## Features

- Bidi embeddings, overrides and isolates (U+202A-202E, U+2066-2069), reported as high.
- Variation selectors (including the supplement block), tag characters (U+E0000-E007F) and private use characters, reported as high.
- Zero-width space, word joiner, soft hyphen, invisible operators, Hangul fillers, direction marks, stray control characters, line/paragraph separators, reported as medium.
- Non-breaking and other unusual spaces, reported as low.
- Fewer false positives: ZWJ inside emoji sequences, emoji variation selectors (including keycaps like `1` + U+FE0F) and a BOM at the very start of a file (low) are not treated as medium or high. ZWNJ between non-ASCII letters (Persian and similar) is low.
- Skips `.git`, `node_modules`, `target`, `.hg`, `.svn`, symlinked directories, binary files (containing NUL) and files that are not valid UTF-8, and reports how many were skipped.
- `--json` output and `--min` severity threshold.

## Install

Requires a Rust toolchain (tested with cargo 1.97).

```
cd unseen
cargo build --release
# binary: target/release/unseen
```

## Usage

```
unseen [--min low|medium|high] [--json] [--quiet] PATH [PATH...]
```

Example:

```
$ unseen src/
src/auth.js:14:31: U+202E RIGHT-TO-LEFT OVERRIDE [high]
    if (user.role != "admin<U+202E> <U+2066>") {
scanned 42 file(s), skipped 0 binary or non-UTF-8, 1 finding(s) in 1 file(s)
```

Options:

| Option | Meaning |
|--------|---------|
| `--min LEVEL` | Lowest severity to report. Default `medium`. Use `low` to also see non-breaking spaces and a leading BOM. |
| `--json` | Print a JSON array of findings on stdout instead of text. |
| `-q`, `--quiet` | Print no findings, only the summary on stderr. The exit code is still set. |

Exit codes: 0 nothing found, 1 findings, 2 usage error or a path could not be read.

In CI: `unseen --min medium .` as a step; a non-zero exit fails the job.

## Configuration

None. There are no config files or environment variables.

## Project structure

```
unseen/
  Cargo.toml
  src/lib.rs      character classification and line scanning
  src/main.rs     argument parsing, directory walk, output
  tests/scan.rs   unit-level tests of the scanner
  tests/cli.rs    tests that run the built binary
```

## Tests

```
cd unseen
cargo test
```

31 tests cover clean and empty input, each severity class, line/column accuracy with multi-byte text, emoji and keycap exemptions, BOM position, long-line truncation, binary and non-UTF-8 skipping, `.git` skipping, JSON output, the severity filter, bad options, missing paths and exit codes.

## Limitations

- It does not detect homoglyphs (for example a Cyrillic "a" in place of a Latin one). That needs a confusables table and is a different problem.
- It checks code points, not whether a bidi sequence actually reorders anything, so every bidi control is reported even in a legitimate right-to-left comment or string. Expect to review those.
- The emoji check is a rough range test, not the full Unicode emoji data, so rare sequences may be flagged and unusual ones may be missed.
- Only UTF-8 text is read. UTF-16 files are counted as skipped.
- Column numbers count characters, not display width or bytes.
- It only reports. It does not remove anything.
- Tested on Linux only. Reading very large files loads them fully into memory.

## Future improvements

- A `--fix` mode that strips high and medium characters after confirmation.
- Scanning only the added lines of a git diff.
- UTF-16 support and an allowlist file for known-good paths.
- Homoglyph detection for identifiers.
