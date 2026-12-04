# exitwhy

Explains what a process exit code means.

## The problem

A CI job, a container or a shell script ends with `exit status 137` or `127` or `255` and you have to search the web to find out what it means. The answer is spread over several conventions: shells report death-by-signal as 128 plus the signal number, 64-78 come from `sysexits.h`, and tools such as curl and rsync define their own tables. Values outside 0-255 get silently truncated, and Windows reports 32-bit status values like `0xC0000005`.

## What it does

`exitwhy` takes one or more codes and prints every standard meaning that applies, labelled by source (bash, signal, sysexits, windows, or a specific tool). Nothing is looked up online.

```
$ exitwhy 137
exit 137
  [signal] 128 + 9 = SIGKILL: killed and cannot be caught; commonly the Linux OOM killer, `kill -9`, or a container memory limit
  note: Shells report death-by-signal as 128 + signal number; a program may also exit(137) on its own.

$ exitwhy --tool curl 28
exit 28
  [curl] operation timed out
```

## Features

- Shell conventions: 0, 1, 2, 126, 127, 128, 255.
- Signals for 129-254 (Linux numbering), with a generic answer for unnamed ones.
- sysexits 64-78.
- Tool tables for curl, rsync, grep, diff, ssh, git, timeout, make, docker, python and node (`--tool NAME`).
- Accepts decimal, hex (`0x89`) and negative numbers; values outside 0-255 are reduced mod 256 and the output says so.
- Recognises a few common Windows NTSTATUS values.
- Several codes at once, or read from stdin (`echo $? | exitwhy`).
- `--json` output and `--list` to print the whole table.
- Codes with no standard meaning are reported as application-defined rather than guessed.

## Install and run

Needs a Rust toolchain (no other dependencies).

```
cd exitwhy
cargo build --release
./target/release/exitwhy 137
```

Options: `--tool NAME` (`-t`), `--json`, `--list`, `-h`.

Exit status of `exitwhy`: 0 on success, 1 if any code could not be parsed (the others are still printed), 2 for bad usage or an unknown tool.

## Configuration

None. No environment variables or files.

## Project structure

```
exitwhy/
  Cargo.toml
  src/lib.rs      lookup tables, parsing, text and JSON rendering
  src/main.rs     argument handling and stdin
  tests/cli.rs    unit tests of the lookup plus a few end-to-end runs of the binary
```

## Tests

```
cd exitwhy
cargo test
```

The tests cover signals, shell codes, sysexits, wrapping of out-of-range and negative values, hex input, Windows values, tool tables, invalid and empty input, stdin handling and exit statuses of the binary.

## Limitations

- Signal numbers are the Linux x86/ARM ones. macOS and BSD differ for some (for example SIGUSR1 is 30 there, SIGBUS is 10), so 128+n answers can be wrong on those systems.
- The tool tables list the common codes, not every code. Check the tool's manual for the rest.
- The meaning of a code is a convention; a program is free to use 137 for something else. The output says "may" where this matters.
- Only six Windows NTSTATUS values are known. Ordinary Windows error codes (like 5 for access denied) are not covered.
- Table contents were written from memory of the man pages and docs and checked only for internal consistency, not diffed against the upstream sources.

## Future improvements

- A macOS/BSD signal table behind a flag.
- More tools (systemd, npm, cargo, pytest, ffmpeg).
- A larger Windows status table.
