# cmdmemo

Run a slow command once, then replay its output for a while.

## Problem

Some commands are slow or rate limited (`gh api`, `kubectl get`, `aws ... list`, a heavy `git log`), and shell scripts, prompts and status bars call them over and over. People end up writing the same temp-file-and-timestamp wrapper by hand. A comment in a Hacker News thread about favourite tiny tools describes a `memo(1)` that memoizes command output for exactly this reason. I could not reach the HN and Stack Exchange APIs from the build environment, so that web search result is the only evidence I have for this need.

## Solution

`cmdmemo` wraps a command. The first call runs it and stores stdout, stderr and the exit code. Later calls within the time limit print the stored result and exit with the stored code, without running the command.

## Features

- Cache key built from the full argument list, the working directory, and optionally chosen environment variables and watched files (size and mtime).
- Configurable freshness: `--ttl 90`, `30s`, `10m`, `2h`, `1d`, `1h30m` (default 10 minutes).
- Only successful runs (exit 0) are cached unless `--cache-failures` is given.
- stdout and stderr are kept separate and replayed to the right stream.
- `--refresh` forces a re-run, `--list`, `--clear` and `--prune` manage the cache.
- Corrupt cache files are treated as a miss. Cache writes are atomic (temp file then rename).
- Node.js standard library only, no dependencies.

## Install

Needs Node.js 18 or newer.

```
cd cmdmemo
npm link          # optional: puts `cmdmemo` on your PATH
```

Without linking, run `node bin/cmdmemo.js ...`.

## Usage

```
cmdmemo [options] -- COMMAND [ARGS...]
cmdmemo --list | --clear | --prune [--ttl DURATION]
```

Examples:

```
cmdmemo --ttl 5m -- gh api /user/repos          # slow API call, reused for 5 minutes
cmdmemo --env AWS_PROFILE -- aws s3 ls          # separate cache per profile
cmdmemo --watch package-lock.json -- npm ls     # re-run when the lock file changes
cmdmemo --refresh -- kubectl get pods           # re-run now, update the cache
cmdmemo --verbose -- date                       # stderr says "cached (12s old)" or "fresh run"
cmdmemo --list
cmdmemo --prune --ttl 1d
```

Exit codes: the wrapped command's own code (cached or fresh); 127 if the command cannot be started; 2 for usage errors. A command killed by a signal is reported as 128 plus the signal number for the common signals.

## Configuration

| Variable | Meaning |
| --- | --- |
| `CMDMEMO_DIR` | Cache directory. Default: `$XDG_CACHE_HOME/cmdmemo`, else `~/.cache/cmdmemo`. |

Environment variables are not part of the key unless named with `--env`. If the output depends on one (a profile, a token, a region), name it, otherwise you may replay another context's result.

## Project structure

```
bin/cmdmemo.js    entry point
src/args.js       option parsing and usage text
src/duration.js   duration parsing and age formatting
src/cache.js      key hashing and cache file storage
src/run.js        run, replay, list, clear, prune
test/             unit tests and end-to-end CLI tests
```

## Tests

```
cd cmdmemo
npm test
```

25 tests using `node --test`. They cover duration parsing, option parsing, key differences, expiry, corrupt entries, replay of stdout/stderr/exit codes, failure caching, `--env`, `--watch`, `--refresh`, list/clear/prune, usage errors, a missing command and empty output. The CLI tests use a temporary cache directory.

## Limitations

- stdin is not passed through (the command gets no stdin), so it is not suited to pipelines that read input.
- Output is captured fully and buffered in memory (64 MB limit), so it is not for streaming or interactive commands. Output is stored as UTF-8 text, so binary output will be damaged.
- Output containing secrets is stored in plain text in the cache directory with default file permissions. Do not wrap commands that print tokens on a shared machine.
- Expiry is checked on read only; run `--prune` to clean up. There is no locking, so two simultaneous first runs both execute the command.
- Signal names are mapped for common signals only. Not tested on Windows or macOS.
- The ttl is compared at millisecond precision, not whole seconds.

## Future improvements

- Pass stdin through and include it in the key.
- Restrict cache file permissions, optional `--no-store-stderr`.
- Stale-while-revalidate mode: replay the old result and refresh in the background.
- Locking to avoid duplicate first runs.
