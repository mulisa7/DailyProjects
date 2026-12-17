# pathcheck

Audits the `PATH` environment variable and tells you what is wrong with it.

## The problem

`PATH` collects entries over years of installers and shell rc edits. Nothing ever cleans it up. You end up with directories that no longer exist, the same directory listed three times (often under two names, such as `/bin` and `/usr/bin`), a `.` or an empty entry that makes the shell run whatever is in the current directory, and an older copy of a tool in an early directory that hides the new one you just installed. The usual symptom is "I installed the new version but the old one still runs". `which -a` shows one command at a time and says nothing about the rest.

## The solution

A single command that checks every entry, optionally lists every command that is hidden by an earlier directory, and can show all matches for one command in lookup order.

## Features

- Flags empty entries, relative entries, missing directories, entries that are files, directories that cannot be listed.
- Detects duplicates by resolved path, so symlinked and trailing-slash variants are caught.
- Warns about directories that anyone can write to (sticky-bit directories such as `/tmp` are accepted), with a stronger message when the directory comes before `/usr/bin` and could override system commands.
- `--shadows` lists commands that exist as different files in more than one directory and says which one runs. Two directories that resolve to the same file are not counted.
- `pathcheck which NAME` shows every match in order and where symlinks point.
- Exit codes for scripts: 0 clean, 1 problems, 2 usage error.

## Install

Needs a Rust toolchain (1.70 or newer should work; developed on 1.97). Unix only, because it reads permission bits.

```
cd pathcheck
cargo build --release
cp target/release/pathcheck ~/.local/bin/
```

## Usage

```
pathcheck                      # check $PATH
pathcheck --shadows            # also list hidden commands
pathcheck which python3        # every python3 on PATH, in lookup order
pathcheck --path "/a:/b:."     # check a string instead of $PATH
pathcheck --strict             # duplicates and shadows also make the exit code 1
```

Example:

```
$ pathcheck --path "/usr/bin::/nonexistent/bin"
warn  empty           #2: empty entry; the shell treats it as the current directory
warn  missing         #3: /nonexistent/bin does not exist

2 warning(s), 0 note(s)
```

Warnings (`warn`) are things that are wrong. Notes (`note`) are duplicates and shadowed commands, which are often intentional, so they only affect the exit code with `--strict`.

## Configuration

None. The only input is `$PATH`, or the string given to `--path`.

## Project structure

```
src/lib.rs      checks and command lookup
src/main.rs     argument parsing and output
tests/cli.rs    integration tests that run the binary against temporary directories
```

## Tests

```
cd pathcheck
cargo test
```

Tests build temporary directory trees (symlinks, odd permissions, executables and non-executables) and run the real binary.

## Limitations

- Unix only. Windows `PATH` uses `;` and different rules and is not handled.
- Shadowing is judged by file name only. It does not know whether two tools with the same name are meant to be compatible.
- On a real system `--shadows` can be noisy because distro and user installs overlap on purpose.
- "Executable" means any execute bit is set on a regular file. ACLs are not examined.
- The unreadable-directory test only asserts when the test user is actually denied listing the directory; as root it does nothing, so that branch is not verified when run as root. It was run as root here.
- It does not edit your shell configuration and does not tell you which rc file added an entry.

## Future improvements

- Report which startup file added each entry.
- A `--fix` output that prints a cleaned `PATH` string to paste.
- Windows support.
