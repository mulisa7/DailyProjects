# boilersync

Find and fix drift in boilerplate files that are supposed to be identical across several directories.

## The problem

Most teams copy the same files into every repo: `.editorconfig`, CI workflows, linter settings, PR templates. Over time the copies drift. Someone fixes the CI file in one repo and forgets the other four. People asked for a way to do this on the Ask HN thread "What small library or tool do you want that doesn't exist?" ("a tool that will find all files it manages and synchronise them with a canonical source") and on Stack Overflow ("Syncing linting and configuration files between git repositories"). Submodules and subtrees are overkill for a few loose files, and template tools only help when a repo is created.

## What it does

You keep one canonical directory with the files you want everywhere. `boilersync` compares each target directory against it by relative path and tells you which files are missing or modified. It can show diffs and copy the canonical version over.

## Features

- `check`: per-target report of in-sync, missing and modified files. Exit code 1 if anything drifted, so it works in CI or a pre-commit hook. `--json` for scripts.
- `diff`: unified diffs, with the target as the old side and canonical as the new side.
- `apply`: copies canonical files in. Options: `--dry-run`, `--backup` (writes `FILE.bak`), `--only-missing` (never overwrites).
- Several targets in one run.
- CRLF vs LF is ignored by default (`--strict-eol` turns that off), since git on Windows often changes line endings.
- `--include` / `--exclude` globs, plus a `.boilersyncignore` file inside the canonical directory (one glob per line, `#` comments).
- `.git`, `__pycache__` and `node_modules` inside the canonical directory are always skipped.

## Install

Needs Python 3.8 or newer. No dependencies. Copy `boilersync.py` somewhere on your path or run it in place.

## Usage

```
python boilersync.py check  CANONICAL TARGET [TARGET ...]
python boilersync.py diff   CANONICAL TARGET [TARGET ...]
python boilersync.py apply  CANONICAL TARGET [TARGET ...] [--dry-run] [--backup] [--only-missing]
```

Example:

```
$ python boilersync.py check ../templates ../api ../web
../api: 2/3 in sync
  modified .github/workflows/ci.yml
../web: 1/3 in sync
  missing  .editorconfig
  modified .github/workflows/ci.yml

$ python boilersync.py apply --dry-run ../templates ../api ../web
$ python boilersync.py apply --backup ../templates ../api ../web
```

Exit codes: 0 in sync (or apply finished), 1 drift found (check, diff), 2 usage or file error.

## Configuration

None beyond the flags above and the optional `.boilersyncignore`.

## Project structure

```
boilersync/
  boilersync.py            the whole tool
  tests/test_boilersync.py unittest suite
  README.md
```

## Tests

From this folder:

```
python -m unittest discover -s tests
```

24 tests cover in-sync, missing, modified, CRLF handling, JSON output, several targets, bad paths, empty canonical directory, ignore rules, diffs (including binary and missing files) and every apply option.

## Limitations

- Compares whole files only. There is no "managed block inside a file" mode, so a file that is partly shared and partly local cannot be synced.
- It never deletes files from targets, even if they were removed from the canonical directory.
- Files are matched by identical relative path. There is no renaming or per-target path mapping.
- Symlinks are followed, not preserved. File permissions (such as the executable bit) are not compared.
- Text diffs assume UTF-8. Not tested on very large files or network drives. Only tested on Windows 11 with Python 3.15.

## Future improvements

- Optional manifest with per-target path mapping.
- Marker-delimited managed blocks inside files.
- A `--git` mode that commits and opens a branch per target.
