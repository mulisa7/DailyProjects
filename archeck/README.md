# archeck

Looks inside a zip, tar or tar.gz file and tells you whether it is safe and tidy to extract. Nothing is extracted.

## The problem

Unpacking an archive you did not make can go wrong in a few well known ways: entries named `../../something` or `/etc/something` write outside the folder you chose ("zip slip"), symbolic links point out of the folder and a later entry writes through them, or the archive has no top level folder and dumps hundreds of files into your current directory. Some archives are also tiny on disk and enormous once unpacked. Most extractors check some of this, not all of it, and none of them tell you before you start.

## The solution

`archeck` reads only the archive's table of entries, applies a fixed set of rules and prints findings with the entry name. Errors are things that can write outside the target folder. Warnings are things that are legal but usually unwanted.

## Features

- Reads zip, tar and tar.gz/tgz. The format is detected from the first bytes, not the file name.
- Errors: absolute paths (`/x`, `C:\x`), `..` that climbs out of the root (slashes or backslashes), symbolic links and hard links that point outside the root (resolved relative to the link's own folder), device, fifo and socket entries, empty names.
- Warnings: duplicate names, names that differ only by case, setuid/setgid bits, control characters in names, no single top level folder, too many entries, large declared total size, high expansion ratio, empty archive.
- Several archives in one run. Plain text or `--json` output.
- Exit codes suitable for scripts and CI.

## Install

Needs Go 1.21 or newer. No dependencies.

```
cd archeck
go build -o archeck .
```

## Usage

```
./archeck backup.zip
./archeck *.tar.gz
./archeck --strict --json download.tgz
./archeck --max-ratio 50 --max-size-mb 500 data.zip
```

Example output:

```
u.tar: tar, 4 entries, 2 finding(s)
  error   symlink-escape   r/l: symbolic link points outside the target folder: ../../etc
  warning no-root-folder   2 top level entries (b, r); extracting will scatter files into the current folder
```

Exit codes: `0` nothing at error level (or nothing at all with `--strict`), `1` at least one error (or any finding with `--strict`), `2` bad usage or an archive that could not be read.

## Configuration

| Option | Default | Meaning |
|---|---|---|
| `--max-entries N` | 100000 | warn above N entries, 0 disables |
| `--max-size-mb N` | 4096 | warn above N MiB declared uncompressed, 0 disables |
| `--max-ratio N` | 200 | warn when declared size / archive size exceeds N, 0 disables |
| `--strict` | off | exit 1 on warnings as well |
| `--json` | off | print results as JSON |

No environment variables are used.

## Project structure

- `check.go` - the rules, independent of any archive format
- `read.go` - turns zip, tar and tar.gz into a common list of entries
- `main.go` - flags, output, exit codes
- `archeck_test.go` - tests

## Tests

```
cd archeck
go test ./...
```

The tests cover each rule including near misses that must not be flagged (`a/../b`, `..name`), real zip, tar and tar.gz files built in a temp folder, unreadable, empty, truncated and non-archive files, flags, exit codes and JSON output.

## Limitations

- Sizes are the ones the archive declares. A hostile zip can declare small sizes and inflate larger, so the ratio check is a hint and not protection against decompression bombs. Use a size-limited extractor for untrusted files.
- Only the first 4096 bytes of a zip symlink target are read.
- Symlink checks look at each link on its own. A chain of links, or an entry written through a link that is itself inside the root, is not followed.
- Not supported: 7z, rar, xz, bz2 and zstd compressed tars, encrypted zips' contents (names are still listed), multi-part zips.
- The case-clash check assumes an extractor that is case-insensitive, which is the default on Windows and macOS.
- Tested on Linux only, and only with archives built by the Go standard library and the system `tar`. Not tested against archives from other tools or very large files.

## Future improvements

- Follow link chains across entries.
- Read and count the real decompressed bytes up to a cap, to check the declared sizes.
- Support tar.xz, tar.bz2 and tar.zst.
- A `--extract-safe` mode that extracts only entries without errors.
