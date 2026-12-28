# dupkeys

Finds duplicate keys in JSON files.

## The problem

The JSON spec says keys "should" be unique but does not forbid repeats, so parsers pick their own behaviour. `JSON.parse`, Python's `json` and `jq` all keep the last value and say nothing. A copy-pasted block in a config file, a merge that kept both sides, or a generated file with a repeated field then quietly overrides an earlier setting. People report this regularly as a bug in config files long after the fact, and by then the first value is gone from every tool's view of the file.

## The solution

`dupkeys` is a small strict JSON scanner. It walks the document itself instead of building a map, so it sees every key. It prints each repeat with the line and column of the repeat, the path to the object, and where the key first appeared.

## Features

- Reports duplicate keys with `file:line:column`, the object path (for example `.servers[1]`) and the position of the first occurrence.
- Compares decoded keys, so `"a"` and `"\u0061"` count as the same key.
- Optional `--ignore-case` to also flag keys that differ only by case (`Name` and `name`), which matters for consumers that match case-insensitively.
- `--ndjson` for newline-delimited JSON, one document per line.
- Reports syntax errors with positions (trailing commas, bad escapes, leading zeros, unterminated strings, data after the value). Duplicates found before the error are still printed.
- Reads files or stdin, accepts a UTF-8 BOM, refuses absurd nesting (over 512 levels) instead of overflowing the stack.
- Exit codes: 0 clean, 1 duplicates or syntax errors found, 2 usage or I/O error (missing file, empty input, invalid UTF-8).
- No dependencies.

## Install

Needs a Rust toolchain (edition 2021).

```
cd dupkeys
cargo build --release
# binary: target/release/dupkeys
```

## Usage

```
dupkeys [--ndjson] [--ignore-case] [--quiet] [FILE...]
```

```
$ dupkeys config.json
config.json:14:5: duplicate key "timeout" in .servers[1] (first at 11:5)
1 duplicate key(s) found

$ cat data.json | dupkeys --ignore-case
$ dupkeys --ndjson events.jsonl
```

Use `--quiet` to suppress the summary line, for example in a pre-commit hook where only the exit code matters.

## Configuration

None. No environment variables or config files.

## Project structure

```
src/lib.rs     the scanner (scan, scan_ndjson)
src/main.rs    argument handling, output, exit codes
tests/cli.rs   unit tests for the scanner and tests that run the built binary
```

## Tests

```
cd dupkeys
cargo test
```

20 tests cover clean input, nested objects and arrays, escaped and surrogate-pair keys, repeats three times, case folding, many kinds of invalid syntax, errors after duplicates, 100,000-level nesting, BOM, NDJSON, empty input, missing file, invalid UTF-8 and bad options.

## Limitations

- Strict JSON only. Comments and trailing commas (JSONC, JSON5) are reported as syntax errors.
- Only the first syntax error per document is reported; scanning stops there.
- Lone surrogate escapes are decoded as U+FFFD, so two different lone surrogates in key names would compare equal.
- Keys are compared as decoded text, with no Unicode normalisation.
- The whole file is read into memory.
- Not tested on files larger than a few megabytes, on Windows, or against any JSON test suite beyond my own cases.

## Future improvements

- A JSONC mode.
- Continue after a syntax error where it is safe to.
- A `--max-depth` option.
- YAML and TOML support (yamllint already covers the YAML case, so this is low priority).
