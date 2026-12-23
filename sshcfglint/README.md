# sshcfglint

## The problem

OpenSSH uses the first value it finds for each option, reading `~/.ssh/config` from the top. A common result is a `Host *` block near the top that quietly overrides the `User` or `IdentityFile` set in a more specific block further down. Nothing warns you. ssh just connects as the wrong user, or the wrong key gets offered. Other mistakes are just as quiet: a typo in an option name only fails when ssh runs, an `Include` that matches nothing is ignored, and a `ProxyJump` loop only shows up as a hang.

## The solution

A read-only Python command line tool that parses the config (including `Include` files), applies ssh's first-match rules and reports problems with file, line, severity and code. It never modifies anything and never connects to anything.

## Features

- Flattens `Include` files (globs, `~`, relative to `~/.ssh`), with cycle and depth checks
- Shadowing: a specific `Host` option that is overridden by an earlier matching block or by options at the top of the file (W022)
- Duplicate `Host` patterns and repeated single-value options inside one block (W020, W021)
- Unknown keywords, honouring `IgnoreUnknown` (W010)
- `IdentityFile` that does not exist, is a `.pub` file, or has permissions ssh will reject (W030, W031, W032)
- `StrictHostKeyChecking no` and `UserKnownHostsFile /dev/null` (W040, W041), `ForwardAgent yes` as info (I070)
- `ProxyJump` loops between host aliases (E050)
- Syntax errors: missing argument, unbalanced quote (E001); config writable by group or others (E070)
- Text or JSON output, severity filter, exit codes for scripts

## Install and usage

Needs Python 3.8 or newer and nothing else.

```
python3 sshcfglint.py                       # lints ~/.ssh/config
python3 sshcfglint.py path/to/config
cat config | python3 sshcfglint.py -
python3 sshcfglint.py --json --min-severity warning
python3 sshcfglint.py --strict              # warnings also give exit code 1
```

Example:

```
$ python3 sshcfglint.py sample_config
sample_config:6: warning W022 'User' is overridden by line 2 ('Host *' at line 1), which comes first and also matches prod; move the specific block above it
sample_config:7: warning W040 StrictHostKeyChecking is off: changed or forged host keys are accepted
```

Exit codes: 0 no errors (or empty config), 1 errors found (or warnings with `--strict`), 2 usage problem or unreadable file.

## Configuration

No config file or environment variables. Options: `--home DIR` (what `~` means, default `$HOME`), `--base DIR` (where relative `Include` paths resolve, default `<home>/.ssh`), `--json`, `--min-severity {info,warning,error}`, `--strict`.

## Structure

```
sshcfglint.py        the tool (parser, checks, CLI)
test_sshcfglint.py   unittest suite
```

## Tests

```
cd sshcfglint
python3 -m unittest -v
```

45 tests cover clean configs, both `Keyword value` and `Keyword=value` syntax, quote and missing-argument errors, shadowing with wildcards, negation and the global section, includes (globs, missing, cycles), identity file checks with real temporary files and modes, proxy loops, the CLI exit codes, JSON output, stdin, a missing path, a directory argument and non-UTF-8 input.

## Limitations

- Shadowing is only checked for blocks whose patterns are all literal host names. Wildcard-versus-wildcard overlap is not analysed.
- `Match` blocks are parsed but their conditions are not evaluated, so options inside them are not checked for shadowing.
- The known-keyword list is written from the OpenSSH manual of recent releases. Options from newer or older versions, or from vendor patches, may be flagged W010; use `IgnoreUnknown` or ignore the line.
- `IdentityFile` paths containing `%` tokens or relative to the working directory are skipped.
- `ProxyJump` loop detection only follows hops that are literal `Host` names in the same config.
- File mode checks assume Unix permissions; the owner check ssh does is not repeated.
- Tested on Linux only, against configs written by hand for the tests, not against a large corpus of real configs, and not compared against `ssh -G` output.

## Future improvements

- Compare findings with `ssh -G host` when ssh is installed
- Evaluate simple `Match host` and `Match user` conditions
- Check `ProxyCommand` targets and `ControlPath` length limits
