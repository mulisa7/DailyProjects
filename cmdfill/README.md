# cmdfill

Keep long, repeated shell commands as named templates and fill in the parts that change.

## The problem

Some commands are long and only a few values change between runs: an rsync with a dozen flags, a docker run, a test command with a path and a seed. People keep them in shell history, in a notes file, or in a Makefile that was never meant for it. Copying from notes means hand-editing, and pasting a value with a space or a semicolon into the middle of a command is how you get a broken or dangerous line. This is the kind of thing discussed in Hacker News threads about managing large and variable command lines.

## The solution

A plain text file of `name = command` lines. Placeholders in braces are filled from `name=value` arguments on the command line, and every value is shell-quoted, so a file name with spaces or `; rm -rf` stays one argument.

## Features

- `{name}` required value, `{name=default}` optional value, `{name!raw}` inserted without quoting (for flags)
- Values are quoted with `shlex.quote` unless `!raw` is given
- `{{` and `}}` give literal braces (handy for awk)
- Lines can continue with a trailing backslash; `#` starts a comment line
- `list`, `show`, `fill` (print only), `run` (execute with `/bin/sh -c`), and `run --dry-run`
- Missing variables, unknown variables, duplicate names and malformed lines are reported with line numbers, all at once
- Exit code 2 for usage or template errors; `run` returns the command's own exit code

## Install

Needs Python 3.8 or newer. No packages. Copy `cmdfill.py` somewhere on your PATH, or run it in place.

## Usage

```
python3 cmdfill.py -f example.txt list
python3 cmdfill.py -f example.txt show sync
python3 cmdfill.py -f example.txt fill backup out="my backup.tgz" src=/etc
python3 cmdfill.py -f example.txt run greet who=Sam
python3 cmdfill.py -f example.txt run -n sync src=./site host=example.org dest=/var/www
```

Output of the last one: `rsync -av -n ./site me@example.org:/var/www` (the default `-n` flag keeps the sync a dry run until you pass `flags=`).

## Configuration

The template file is chosen by `-f FILE`, then the `CMDFILL_FILE` environment variable, then `./cmdfill.txt`.

## Project structure

```
cmdfill.py        the program (parser, filler, CLI)
test_cmdfill.py   unit tests
example.txt       sample templates
```

## Tests

```
python3 -m unittest -v
```

33 tests cover parsing errors, continuation lines, quoting, defaults, raw values, literal braces, missing and unknown variables, shell-injection attempts, exit codes, dry run, an empty file, a missing file and a non-UTF-8 file.

## Limitations

- `run` uses `/bin/sh`, so it is for POSIX systems. It was only tested on Linux; Windows and macOS were not tried.
- `!raw` values are not quoted, so you are responsible for them. Do not feed untrusted input to a raw placeholder.
- A default value cannot contain `{`, `}` or `!`.
- A placeholder inside single quotes in the template, such as `'{x}'`, ends up double quoted by shlex and will not do what you expect. Put placeholders outside quotes.
- No tab completion, no prompting for missing values, no per-template descriptions.

## Future improvements

- Prompt for missing values when run in a terminal
- A comment line above a template shown as its description in `list`
- Shell completion for template names
