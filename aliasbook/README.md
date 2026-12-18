# aliasbook

## Problem

After a few years a shell setup holds dozens of aliases and functions spread over `.bashrc`, `.bash_aliases`, `.zshrc` and friends. Nobody remembers what they are called, the same name gets defined twice, and some quietly hide a real program. A recurring wish in Hacker News threads about small terminal tools is a way to search your own aliases without writing a one-off fzf script.

## Solution

`aliasbook` is a small Go command-line tool that reads your shell config files, collects every alias and function along with the comment that describes it, and lets you list, search and sanity-check them.

## Features

- Parses bash/zsh style `alias name='...'`, `name() { ... }`, `function name`, and fish style `alias name 'cmd'`.
- Uses the comment directly above an entry, or a trailing comment on an alias, as its description.
- `search` matches every term against name, description and body, case-insensitively, with name matches ranked first.
- `check` reports:
  - duplicates (same name, same body) and conflicts (same name, different body)
  - shadows: an alias or function with the same name as a program on your PATH (a wrapper such as `alias ls='ls --color'` is not reported)
  - missing: an alias whose first command is not on PATH and not defined elsewhere in your files
- Standard library only.

## Install

Needs Go 1.21 or newer.

    cd aliasbook
    go build -o aliasbook ./cmd

## Usage

    ./aliasbook list
    ./aliasbook search git push
    ./aliasbook -v search docker      # also show file and line
    ./aliasbook check
    ./aliasbook -f ~/dotfiles/aliases.sh -f ~/.zshrc list

Flags go before the command. With no `-f`, these files are read if they exist: `~/.bashrc`, `~/.bash_aliases`, `~/.bash_profile`, `~/.zshrc`, `~/.zsh_aliases`, `~/.profile`, `~/.config/fish/config.fish`.

Exit codes: 0 fine; 1 for `check` with problems or `search` with no hits; 2 for usage errors, unreadable files, or no config file found.

## Configuration

None. No environment variables are used apart from `PATH`, which `check` reads.

## Project structure

    aliasbook.go        parser, search, checks (library package)
    aliasbook_test.go   unit tests for the library
    cmd/main.go         command-line front end
    cmd/main_test.go    tests for argument handling and exit codes

## Tests

    cd aliasbook
    go test ./...

The tests cover normal parsing, empty files, junk lines, unterminated quotes, blank lines separating comments from entries, fish syntax, search ranking, duplicate/conflict/shadow/missing detection (with a fake PATH lookup), missing files and bad arguments.

## Limitations

- It reads text; it does not run your shell. Aliases created by `eval`, loops, `source`d files, plugin managers or conditionals are not seen, and an alias defined in an `if` block is treated as always defined.
- Multi-line functions only record the first line of the body.
- The `missing` check ignores first words containing `$`, backticks, `/` or `~`, and a built-in list of common shell builtins; other builtins or keywords may produce false reports.
- Only tested on Linux with synthetic config files, not on macOS, Windows or against a large real-world dotfiles collection. Fish function bodies and zsh global aliases are only lightly handled.

## Future improvements

- Follow `source` and `.` lines.
- Show the full function body on request.
- Export to a markdown cheat sheet.
