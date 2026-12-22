# hostslint

A command line checker for hosts files (`/etc/hosts` on Linux and macOS, `C:\Windows\System32\drivers\etc\hosts` on Windows).

## The problem

Hosts files grow by hand over the years. People paste in a line twice, point one name at two addresses, swap the columns, or leave an address with no names. The resolver does not complain: it uses the first matching line and quietly ignores what it cannot parse, so the symptom is usually "this name goes to the wrong machine" and the cause is a line you wrote months ago. PowerToys has a Hosts File Editor with duplicate warnings and Lynis has a duplicate-entries control, but there is no small, read-only command that you can run in a script or CI step and that reports every problem with a line number.

## The solution

`hostslint` parses one or more hosts files and prints each problem as `file:line: severity [code] message`. It never modifies the file. It exits non-zero when it finds errors, so it can sit in a provisioning script or a pre-commit hook.

## Features

- Invalid or malformed IP addresses (IPv4, IPv6, IPv6 with a zone id)
- Address lines with no hostnames
- Invalid hostnames: bad characters, empty labels, labels over 63 characters, names over 253, labels starting or ending with a hyphen
- Underscores in names are reported as warnings, since real files often contain them (container names, for example)
- Hostnames that look like IP addresses (usually swapped columns)
- Exact duplicates (case-insensitive), and the same name repeated on one line
- One name mapped to two different addresses of the same family, with the line of the one that wins. An IPv4 and an IPv6 address for the same name is normal and not reported
- The same address on several lines (not reported for `0.0.0.0`, which block lists repeat on purpose)
- No `localhost` entry for `127.0.0.1` or `::1`
- Handles CRLF line endings, a UTF-8 byte order mark, tabs, and trailing comments
- Reads files, several files, or standard input

## Install

Needs Go 1.21 or newer. No dependencies outside the standard library.

```
cd hostslint
go build -o hostslint .
```

## Usage

```
./hostslint                    # checks the system hosts file
./hostslint ./my-hosts         # checks a file
./hostslint a.txt b.txt        # checks several
cat hosts | ./hostslint -      # reads standard input
./hostslint -strict hosts      # warnings also make the exit code 1
./hostslint -q hosts           # findings only, no summary line
```

Example:

```
$ ./hostslint sample-hosts
sample-hosts: warning [no-localhost6] no entry maps localhost to ::1
sample-hosts:3: warning [conflict] db maps to 10.0.0.2 here but to 10.0.0.1 on line 2; the resolver uses the first one
sample-hosts:4: error [bad-ip] "web" is not a valid IP address
sample-hosts: 4 entries, 1 errors, 4 warnings
```

Exit codes: `0` nothing that fails the run, `1` errors found (or warnings with `-strict`), `2` usage error or a file could not be read.

## Configuration

None. There are no config files or environment variables.

## Project structure

```
hostslint/
  main.go       flag handling, file reading, output, exit codes
  lint.go       parser and all checks (Lint, ValidHostname)
  lint_test.go  unit tests for the checks and the CLI entry point
  go.mod
```

## Running the tests

```
cd hostslint
go vet ./... && go test ./...
```

The tests cover clean files, every check above, empty and comment-only input, CRLF/BOM input, a 100 KB line, a missing file, a directory passed as a file, an unknown flag, and the exit codes.

## Limitations

- Only checks syntax and internal consistency. It does not resolve names or check whether an address is reachable.
- The hostname rules are the strict RFC 1123 ones. Some systems accept more, so a name flagged as an error may still work on your machine.
- `conflict` and `duplicate` are warnings, not errors, because the file is still valid. Use `-strict` to fail on them.
- It does not look at file permissions or ownership.
- Tested on Linux only. The Windows default path is in the code but was never run on Windows.
- Lines longer than 1 MB are reported as a read error.

## Future improvements

- `-json` output for tooling
- An optional `-fix` that writes a tidied copy (merged lines, duplicates removed) to a new file
- Allow-list for names that are intentionally mapped twice
