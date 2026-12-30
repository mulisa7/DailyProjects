# vercheck

Checks that the version number declared in different files of one project all agree.

## Problem
A project often states its version in several places: `package.json`, `package-lock.json`, `Cargo.toml`, `pyproject.toml`, a `VERSION` file, a Helm `Chart.yaml`, a Python `__version__`. Bumping one and forgetting another is a common way to publish a release whose artifacts disagree about what they are. Most ecosystems have a bump tool for their own file, but nothing small checks across them.

## Solution
A single Go binary with no dependencies. It reads the files it knows about, lists every version it found, and exits non-zero if they differ. In CI you can pass the git tag with `--expect` so a release only goes out when every file matches the tag.

## Features
- Reads: `package.json`, `package-lock.json` (root entry only, not dependencies), `Cargo.toml` (`[package]` and `[workspace.package]`), `pyproject.toml` (`[project]` and `[tool.poetry]`), `setup.cfg`, `VERSION` / `VERSION.txt` / `version.txt`, `Chart.yaml` (`version`, not `appVersion`), and `__version__` in `__init__.py`, `_version.py`, `version.py`, `__version__.py` up to two directories deep.
- A leading `v` is ignored, so tag `v1.4.0` matches `1.4.0`.
- Marks the odd one out with `!` (the minority version; on a tie everything is marked).
- `--expect VERSION` compares every source to a given version instead of to each other.
- `--json` for scripts. Several directories can be given at once.
- Exit codes: 0 consistent, 1 mismatch, 2 usage error, unreadable directory or nothing found.

## Install
Needs Go 1.21 or newer.

    cd vercheck
    go build -o vercheck .

## Usage

    ./vercheck                     # check the current directory
    ./vercheck path/to/project another/project
    ./vercheck --expect "$GITHUB_REF_NAME"   # in CI, compare with the tag
    ./vercheck --json .

Example output:

      package.json  version          1.4.0
    ! Cargo.toml    package.version  1.3.9
      VERSION       (whole file)     1.4.0
    MISMATCH: 2 different versions found: 1.3.9, 1.4.0

## Configuration
None. There are no config files or environment variables.

## Project structure
- `scan.go` - finding versions in each file type, normalising and comparing
- `main.go` - flags, output, exit codes
- `vercheck_test.go` - tests

## Tests

    cd vercheck
    go test ./...

The tests build temporary project directories and cover: consistent and mismatched projects, majority and tie reporting, `--expect`, Cargo dependency tables and `version.workspace = true`, dynamic pyproject versions, `setup.cfg` `attr:`, Python depth limits and skipped folders, `appVersion`, invalid JSON, empty files, BOM and CRLF, empty and missing directories, bad flags and JSON output.

## Limitations
- TOML and YAML are read with line patterns, not real parsers. Multi-line strings, inline tables like `package = { version = "1" }`, or unusual formatting can be missed.
- Versions are compared as text after removing a leading `v`. `1.0.0rc1` and `1.0.0-rc.1` are reported as different even though they mean the same thing.
- Only the project root is scanned (plus the shallow Python search). It does not walk a monorepo, so run it once per package directory.
- `pom.xml`, `build.gradle`, `go.mod` (Go has no version in it), `.csproj` and others are not supported.
- Only run on Linux here, with Go 1.27; not tried on Windows or macOS.
- It only reads; it never changes a file.

## Future improvements
- A `--set` option to rewrite all sources to one version.
- Support for `pom.xml`, `.csproj` and `gradle.properties`.
- Semantic-version aware comparison for pre-release spellings.
- Automatic per-package checks in monorepos.
