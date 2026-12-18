# longnames

## The problem

A folder that works fine on Linux or macOS can fail when it is copied to Windows, unpacked from a zip, or pushed to a sync service. The usual causes are paths over 260 characters, names that are reserved on Windows (`aux.txt`, `nul`), characters like `:` or `?`, names ending in a dot or space, and two files whose names differ only by case. The error you get is rarely helpful, and the top-voted Super User question on deleting directories with names that are too long for normal delete (433 votes at the time of writing) shows how often people run into it after the fact.

## The solution

`longnames` walks a folder before you move it and lists every entry that is likely to break. You can tell it where the tree is going (`--dest`), so the length of the destination folder counts toward the path limit.

## Features

- Total path length check against a configurable limit (default 260, the Windows `MAX_PATH`, which includes the terminating NUL, so 259 characters is the longest allowed).
- Component length check: 255 bytes (ext4, APFS) or 255 characters (NTFS).
- Windows reserved device names (`CON`, `PRN`, `AUX`, `NUL`, `COM1`-`COM9`, `LPT1`-`LPT9`), with or without an extension.
- Characters not allowed on Windows (`< > : " | ? * \`) and control characters.
- Names ending in a dot or space.
- Names in the same folder that collide on a case-insensitive file system, including Unicode composed versus decomposed forms (`é` vs `e` + combining accent).
- Symlinks are listed but never followed. Folders that cannot be read are reported as skipped.
- `--json` output for scripts.

## Install and use

Needs Node.js 18 or newer. No dependencies.

```
git clone https://github.com/mulisa7/DailyProjects.git
cd DailyProjects/longnames
node src/cli.js ~/photos
node src/cli.js ~/photos --dest "C:\Users\sam\Dropbox\Archive"
node src/cli.js ~/photos --max-path 200 --json
```

Or `npm link` to get a `longnames` command.

Exit codes: `0` nothing found, `1` problems found, `2` bad arguments or unreadable folder.

Example output:

```
reserved-name          docs/aux.txt
    "aux" is a reserved device name on Windows
path-too-long          docs/2019/scans/very/deep/.../file.pdf
    full path would be 263 characters (limit 259)
412 entries checked, 2 problem(s).
```

## Configuration

No config file and no environment variables. Options: `--dest <path>`, `--max-path <n>`, `--json`, `-h`.

## Project structure

```
src/checks.js   rules for a single name, a path length, and collisions
src/scan.js     directory walk
src/cli.js      argument parsing and output
test/           node:test tests
```

## Tests

```
cd longnames
npm test
```

The tests cover each rule, the exact length boundaries, multi-byte names, empty folders, missing paths, bad options and exit codes.

## Limitations

- Only checks names and lengths. It does not know about the rules of a specific sync service (Dropbox, OneDrive and others have their own extra limits).
- The path length is counted in UTF-16 code units of JavaScript strings, which matches Windows for normal text but is not checked for characters outside the basic plane.
- Windows long path support (the registry setting) is not detected; the limit is whatever you pass.
- Tested on Windows with Node 22. The symlink test is skipped if the OS refuses to create symlinks, so symlink handling was not exercised on a machine without that permission. Not tested on macOS or Linux.
- Case collisions are reported even if you are only moving between case-sensitive systems; ignore those findings in that case.

## Future improvements

- A `--fix` mode that proposes renamed files and shows the plan without applying it.
- Per-service profiles with their own limits.
- Ignore patterns.
