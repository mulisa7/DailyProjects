# leitner

Terminal flashcards that use a plain text deck and Leitner box scheduling.

## Problem

Flashcard apps keep your cards in their own database or sync service. If you
just want to drill vocabulary or exam facts from a text file that lives in a
git repo, there is nothing small that does it. Reviewing everything every day
is also a waste of time once you know most of the cards.

## Solution

A deck is a text file with one `question :: answer` per line. `leitner study`
quizzes the cards that are due and records how you did in a JSON state file
next to the deck. Correct answers move a card up a box, so it comes back less
often. A wrong answer sends it back to box 1.

| Box | Review every |
|-----|--------------|
| 1 | 1 day |
| 2 | 2 days |
| 3 | 4 days |
| 4 | 8 days |
| 5 | 16 days |

## Features

- Plain text decks, comments with `#`, blank lines allowed, `::` may appear inside the answer
- Card identity comes from the question text (case and spacing ignored), so editing an answer keeps your progress
- `study`, `stats` and `check` commands
- `--limit`, `--shuffle`, `--state`, `--today` options
- Progress is saved after every answer, so quitting early loses nothing
- `check` reports malformed lines and duplicate questions with line numbers
- No dependencies, Node 18 or newer

## Install and usage

```
git clone https://github.com/mulisa7/DailyProjects.git
cd DailyProjects/leitner
node cli.js study deck.txt
```

Optionally `npm link` to get a `leitner` command.

Example deck (`deck.txt`):

```
# Spanish
hola :: hello
gracias :: thank you
```

Commands:

```
leitner study deck.txt [--limit 20] [--shuffle]
leitner stats deck.txt
leitner check deck.txt
```

While studying, press enter to reveal the answer, then type `y` or `n`. `q`
stops the session. A missed card stays due and appears again next session
(not again in the same one).

Exit codes: 0 success, 1 problem with the deck, state or date (or `check`
found problems), 2 bad command line.

## Configuration

No environment variables. The state file defaults to `<deck>.state.json`;
change it with `--state`. `--today YYYY-MM-DD` overrides the date, which is
mainly useful for testing.

## Project structure

```
cli.js        argument parsing, commands, interactive loop (I/O is injected)
lib.js        deck parsing, scheduling, state validation
lib.test.js   unit tests for the library
cli.test.js   tests that drive the commands with scripted input
```

## Tests

```
cd leitner
npm test
```

Covers parsing (comments, BOM, CRLF, duplicates, empty answers), date math
across month and year ends, box promotion and reset, due selection, corrupt
state files, bad arguments and scripted study sessions.

## Limitations

- Dates are UTC, so near midnight in other time zones "today" may differ from your local day.
- One line per card; no multi-line answers, images or audio.
- A missed card is not repeated within the same session.
- Interactive input was tested with piped input and scripted tests, not in a variety of real terminals or on Windows.
- Cards with the same question are treated as duplicates, even if the answers differ.

## Future improvements

- Reverse mode (answer to question)
- Multi-line answers
- Local-time dates
- Repeat missed cards at the end of a session
