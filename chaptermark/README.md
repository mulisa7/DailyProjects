# chaptermark

## The problem

YouTube only shows chapters when the timestamps in the description follow a few rules: the list must start at 0:00, have at least three entries, and every chapter must be at least 10 seconds long. If you break one rule nothing tells you; the chapters just do not appear. Meanwhile the timestamps usually start life somewhere else: Audacity labels, a subtitle file, a CUE sheet, or a rough list typed while watching the edit.

## The solution

`chaptermark` reads those inputs, checks the rules, and prints lines you can paste into a description. If a rule is broken it says which chapter and why, prints nothing, and exits with code 1.

## Features

- Input formats: plain text lists (`1:30 Title`, with optional `-`, `*`, brackets or a dash after the time), Audacity label tracks, SRT subtitles (uses each cue's start), and CUE sheets (`INDEX 01`, 75 frames per second).
- Format is detected automatically, or set with `--format`.
- Checks: at least 3 chapters, first at 0:00, ascending order, no duplicate start times, at least 10 s per chapter, titles present. Duplicate titles give a warning only.
- `--duration` also checks that the last chapter starts before the video ends and is at least 10 s long.
- `--shift` moves everything by an offset (for example after cutting an intro).
- `--fix` sorts by time and adds a `0:00 Intro` line if the first chapter starts later.
- Output uses `m:ss` below one hour and `h:mm:ss` from one hour up.
- No dependencies. Needs Node.js 18 or newer (developed on Node 22).

## Install and usage

```
cd chaptermark
node bin/chaptermark.js notes.txt
cat labels.txt | node bin/chaptermark.js -f audacity
node bin/chaptermark.js captions.srt --shift -0:12 --duration 1:02:30
node bin/chaptermark.js notes.txt --check
```

Optionally `npm link` to get a `chaptermark` command.

Example:

```
$ printf '0:05 Hello\n1:30 Setup\n2:00 Demo\n' | node bin/chaptermark.js
error: the first chapter must start at 0:00, but it starts at 0:05
1 problem found, nothing printed

$ printf '0:05 Hello\n1:30 Setup\n2:00 Demo\n' | node bin/chaptermark.js --fix
fixed: added "0:00 Intro" because the first chapter started later
0:00 Intro
0:05 Hello
```

(The second command would still fail: "Intro" would be only 5 s long. Fix the list or use `--shift -0:05`.)

Options: `-f/--format`, `-s/--shift`, `-d/--duration`, `--fix`, `--intro-title`, `-c/--check`, `-h/--help`. Offsets accept seconds (`5`, `1.5`) or clock form (`-1:30`).

Exit codes: 0 fine, 1 rules broken, 2 unreadable input or bad arguments. Problems go to stderr, chapter lines to stdout.

## Configuration

None. No environment variables, no config file.

## Project structure

```
bin/chaptermark.js   command line entry point
src/time.js          parsing and formatting times
src/parse.js         the four input parsers and format detection
src/chapters.js      shift, fix, validate, render
test/                node:test unit tests and CLI tests
```

## Tests

```
cd chaptermark
npm test
```

34 tests cover each parser, bad timestamps, empty input, BOM and CRLF files, every validation rule including the 9 s / 10 s boundary, shifting below zero, `--fix`, and the CLI exit codes.

## Limitations

- The rules encoded here are the ones YouTube documents and that I know of; YouTube may change them and I did not test against a real upload.
- Fractions are rounded to the nearest second for output and for the length checks.
- SRT and CUE files give one chapter per cue or track, so a full subtitle file will produce far too many; it is meant for marker-style files.
- Titles are copied as they are; no length limit or character check.
- Text input must start each line with the time. "Title - 1:30" is rejected.
- Only the first `INDEX 01` per CUE track is used; multi-file CUE sheets are treated as one timeline.

## Future improvements

- Chapter lists from ffmpeg metadata and Reaper/Premiere marker exports.
- Merging chapters that are too short instead of only reporting them.
- A `--json` output.
