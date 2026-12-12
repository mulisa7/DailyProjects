# keyaudit

Audits SSH `authorized_keys` files offline.

## Problem

`authorized_keys` files grow for years. Old keys stay after people leave, the same key gets pasted twice, a 1024-bit RSA key from 2009 is still accepted, and `from="*"` gives a false sense of restriction. Reading the file by eye does not show key sizes or duplicates, because the keys are long base64 blobs. `ssh-keygen -l -f` prints fingerprints and sizes but does not judge them.

## Solution

A Go command line tool that parses each entry (including the options field, with quoted commas and spaces), decodes the key data, and reports problems per line. It only reads files and never contacts anything.

## Features

- Parses options such as `command="..."`, `from="..."`, `restrict`, `cert-authority`
- Errors: malformed lines, unknown key type, bad base64, truncated key data, declared type different from the type inside the key data, DSA keys, RSA keys under 2048 bits
- Warnings: duplicate keys (same key on different lines), `from=` patterns that match every host
- Info: RSA 2048, keys with no `from`/`command`/`restrict`, no comment, `environment=`, certificate authority entries
- SHA256 fingerprints computed the same way as `ssh-keygen -l`
- Text or JSON output, level filters, exit codes for scripts
- Reads files or standard input (`-`)

## Install

Needs Go 1.21 or newer. No third-party packages.

```
cd keyaudit
go build -o keyaudit .
```

## Usage

```
./keyaudit ~/.ssh/authorized_keys
./keyaudit --min-level warn /home/*/.ssh/authorized_keys
cat keys.txt | ./keyaudit --json -
```

Example output:

```
authorized_keys:3: error weak-rsa      RSA key is only 1024 bits; use at least 2048 (3072 or ed25519 preferred)
authorized_keys:7: warn  duplicate     same key as line 2 (SHA256:...)
authorized_keys:9: warn  from-any      from="*" allows every host, so it restricts nothing
3 key(s) checked, 3 finding(s) shown
```

## Configuration

Flags only, no environment variables.

| Flag | Default | Meaning |
|------|---------|---------|
| `--json` | off | print `{"keys": N, "findings": [...]}` |
| `--min-level` | `info` | hide findings below `info`, `warn` or `error` |
| `--fail-on` | `warn` | exit 1 when a finding at this level or higher exists; `never` always exits 0 |

Exit codes: 0 nothing at the fail level, 1 findings at or above it, 2 usage or read error. Note that `--min-level` only affects what is printed, not the exit code.

## Project structure

```
keyaudit/
  main.go        flags, file reading, output
  audit.go       line parsing and the checks
  audit_test.go  tests
  go.mod
```

## Tests

```
cd keyaudit
go test ./...
```

Tests build key blobs by hand (ed25519 and RSA of chosen sizes) so no real keys are used. They cover clean files, each finding, quoted options, CRLF and BOM input, empty and comment-only files, malformed lines, binary input, JSON output and exit codes.

## Limitations

- Only the `authorized_keys` format. `known_hosts` and `sshd_config` are not checked.
- The key data is parsed for type and RSA size only. It does not check that the key is mathematically valid or whether it is a known compromised key (such as the old Debian weak keys).
- ECDSA and ed25519 sizes are fixed by type, so they are not examined further.
- Options are not checked against the OpenSSH list; an unknown option name is accepted.
- Tested against hand-built keys, not against a collection of real-world files, and not on Windows.
- "unrestricted" is informational because most keys are legitimately unrestricted; use `--min-level warn` to hide it.

## Future improvements

- Check `known_hosts` for hashed vs plain entries and old key types
- A list of known-weak key fingerprints
- Compare two files to show added and removed keys
- Flag keys that have no comment and are not referenced elsewhere
