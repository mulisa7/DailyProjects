# bigblobs

List the biggest files stored anywhere in a git repository's history, including ones that were deleted long ago.

## The problem

A repository gets slow to clone and `.git` grows to hundreds of megabytes, but `du` on the working tree shows nothing big. Someone committed a video, a database dump or a build artifact once and deleted it, and git still carries it. The most popular answer to "How can I find/identify large commits in Git history?" on Stack Overflow (700+ votes) is a long pipeline of `git rev-list`, `git cat-file`, `sort` and `awk` that people paste and tweak each time. It also does not tell you who added the file, when, or whether it is still in the current tree.

## The solution

`bigblobs` runs the same plumbing commands for you, ranks every blob reachable from any branch or tag by size, and for each one shows whether it is still in HEAD or only in history, plus the oldest commit that introduced it.

## Features

- Scans all refs, not just the current branch.
- Marks each blob as `in HEAD` or `history only`.
- Shows date, author, short hash and subject of the commit that first added the blob.
- `--history-only` to see just the files that are already deleted (the ones you would need to rewrite history to remove).
- `--by-path` adds up every stored version of the same path, useful for a file that changes often.
- `--min-size`, `-n/--top`, `--json`.
- `--fail-over SIZE` exits 1 if any blob is larger than SIZE, for a CI check.
- Python standard library only. Needs `git` 2.16 or newer on PATH (for `log --find-object`).

## Install

Needs Python 3.8 or newer. No packages to install. Copy `bigblobs.py` somewhere on your path or run it in place.

## Usage

```
python bigblobs.py [REPO] [-n N] [--min-size SIZE] [--history-only] [--by-path] [--json] [--fail-over SIZE]
```

Sizes accept `500k`, `2M`, `1.5G` or a plain byte count (powers of 1024).

Example (invented repository):

```
$ python bigblobs.py ../shop -n 2 --min-size 1M
   48.2 MB  history only  3f9a1c07b2  assets/demo-recording.mov
            added 2023-06-14 by Dana Reyes in a81c3de: add demo recording
    7.9 MB  in HEAD       c20de48a11  data/products.sqlite
            added 2024-01-09 by Dana Reyes in 5be0172: seed product db

$ python bigblobs.py ../shop --by-path --min-size 1M
   61.3 MB    3 versions  in HEAD       data/products.sqlite
   48.2 MB    1 version   history only  assets/demo-recording.mov

$ python bigblobs.py ../shop --fail-over 20M; echo $?
```

Exit codes: 0 ok, 1 a blob exceeded `--fail-over`, 2 usage error, not a git repository, or git failure.

## Configuration

None. There are no environment variables or config files.

## Project structure

```
bigblobs/
  bigblobs.py              the whole tool
  tests/test_bigblobs.py   unittest suite, builds throwaway repos with git
README.md
```

## Running the tests

```
python -m unittest discover -s tests
```

The tests create temporary git repositories, so they need `git` installed. They are slow on machines where `git init` is slow (about 90 seconds here).

## Limitations

- Sizes are the uncompressed blob size. The `.git` directory is smaller because of compression and packing; the on-disk size is collected but not displayed yet (it is in `--json` as `disk`).
- Only objects reachable from refs are counted. Unreachable objects waiting for `git gc` and reflog-only commits are not.
- For blobs only in history, the path shown is the one `git rev-list --objects` reports first; if the same content was stored under several names, the others are not listed. For blobs in HEAD all current paths are listed.
- The "introduced by" lookup runs `git log` once per listed blob, so a very large `-n` on a huge repository is slow.
- Does not rewrite history or remove anything. Use `git filter-repo` or BFG for that.
- Tested on Windows with git 2.53 only. The example output above is invented, and the tool was only run against small throwaway repos; submodules, shallow clones, partial clones and large real-world repositories were not tested.

## Future improvements

- Show packed size next to the raw size.
- Group by directory or file extension.
- Optional `--since` limit for the commit lookup to speed up huge repos.
