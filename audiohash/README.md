# audiohash

Hash or compare the audio inside a music file, ignoring tags.

## Problem

Retagging a song changes the file's bytes, so `sha256sum`, `cmp` and most duplicate finders treat two copies of the same recording as different files. People on Super User ask how to compare mp3 and flac files "ignoring header data (ID3 tag) etc." (about 20 votes, 12k views) and how to find folders whose contents match after retagging. The usual answer is an ffmpeg one-liner (`-map 0:a -f md5 -`), which needs ffmpeg installed and decodes the whole file.

## Solution

A small Node.js command line tool that finds where the audio data starts and ends in a file, then hashes only that range with SHA-256. Nothing is decoded, so it is fast and needs no codec libraries. Because the hash covers the compressed stream, it answers "is this the same encoded audio?", not "does this sound alike?".

## Features

- Formats: MP3, FLAC, WAV, M4A/MP4. The format is detected from content, not the file extension.
- MP3: skips ID3v2 tags (including several in a row and footers), ID3v1, and APEv2 tags at the end.
- FLAC: skips all metadata blocks (and any ID3v2 in front).
- WAV: hashes the `data` chunk plus the `fmt ` chunk, so the same samples at a different sample rate do not match. Other chunks (LIST, etc.) and chunk order are ignored. A streamed file with a bogus size field is clamped to the file length.
- M4A/MP4: hashes the `mdat` payload, so moving `moov` (faststart) or editing metadata does not matter.
- `hash`, `cmp` and `dupes` commands, text or JSON output.
- Large files are read in 1 MiB pieces; memory use stays flat.

## Install

Needs Node.js 18 or newer. No packages to install.

```
cd audiohash
node src/cli.js --help
```

Optionally `npm link` to get an `audiohash` command.

## Usage

```
node src/cli.js song.mp3 other.mp3          # hash (default command)
node src/cli.js --short --json song.flac
node src/cli.js cmp original.mp3 retagged.mp3
node src/cli.js dupes ~/Music ~/Downloads/old-music
```

Example:

```
$ node src/cli.js cmp a.mp3 b.mp3
same audio
$ node src/cli.js dupes Music
group 1 (c92791697f726a71):
  Music/one.mp3
  Music/old/one-copy.mp3
1 group(s), 1 redundant file(s), 2 hashed
```

Exit codes: `0` success (cmp: same; dupes: none found), `1` (cmp: different; dupes: duplicates found), `2` error or bad usage. For `hash`, a file that fails is reported on stderr, the others are still printed, and the exit code is 2.

`dupes` searches directories recursively and only looks at `.mp3 .flac .wav .m4a .mp4 .m4b`. Files named directly on the command line are always tried. It never deletes or moves anything.

## Configuration

None. No environment variables.

## Project structure

```
src/formats.js   locate the audio byte ranges per format
src/hash.js      stream the ranges through SHA-256
src/scan.js      directory walk and grouping for dupes
src/cli.js       argument handling and output
test/            node:test suites; fixtures are built in code
```

## Tests

```
cd audiohash
npm test
```

The tests build small fake MP3, FLAC, WAV and M4A files in a temp folder (valid container structure, random bytes as audio) and check that tag changes do not change the hash and that audio changes do. They also cover empty, tiny, truncated, missing, unsupported and malformed inputs, and the exit codes.

## Limitations

- Same audio re-encoded or converted (mp3 to flac, or two different mp3 encodes of one song) is not matched. Only an identical compressed stream is.
- MP3: a Xing/Info header frame at the start is part of the stream and is hashed. Rewriting it (for example with a tool that fixes the VBR header) changes the hash. Lyrics3 tags and "TAG+" extended ID3v1 are not recognised.
- Ogg/Vorbis/Opus, AIFF, WMA and DSD are not supported and are reported as unsupported.
- WAV: `fmt ` chunk bytes are included in the hash, so a header that differs only in its extension bytes will not match.
- Tested on synthetic files and on one real MP3 from my own library (hash unchanged after adding ID3v2 and ID3v1 tags). Real FLAC, WAV and M4A files from different taggers were not tested. Files over 4 GB were not tested.
- A file being written while it is hashed can give an error or a meaningless hash.

## Future improvements

- Ogg container support (hash everything except comment packets).
- Optional decode-based comparison through ffmpeg when it is installed.
- `--min-size` and `--ext` options for `dupes`.
- Print the space the redundant files take up.
