# linkdoctor

Scan a directory tree for symlinks that are broken, looping, or will break when the tree is moved, and optionally make the movable ones relative.

## The problem

Symlinks fail quietly. A tree gets copied to another machine, unpacked from a tarball, mounted into a container or renamed, and links that used absolute paths now point at nothing (or worse, at the old location's files). `find -xtype l` finds broken links, but it does not tell you which links are fine today and will break on the next move, and it does not help fix them. The search for existing tools did not turn up one that covers the "absolute link into my own tree" case; people mostly suggest `find` one-liners or `symlinks -c`, which is Linux-only and not always installed.

## What it does

`linkdoctor DIR` walks DIR (without following symlinked directories) and puts each symlink in one category:

| Kind | Meaning | Counts as a problem |
|------|---------|---------------------|
| `ok` | Resolves to something inside the tree | no |
| `broken` | Target does not exist (or a path component is not a directory) | yes |
| `loop` | Symlink chain loops, including a link to itself | yes |
| `absolute` | Absolute target that is inside the tree. Works now, breaks if the tree moves | yes |
| `escapes` | Resolves to something outside the tree | only with `--strict` |

For `absolute` links it prints the relative target it would use instead. `--fix` rewrites those links; the other kinds are never modified.

## Install

Needs Go 1.21 or newer. No dependencies.

```
cd linkdoctor
go build -o linkdoctor .
```

## Usage

```
linkdoctor [flags] DIR

  --json              print findings as JSON
  --all               also list healthy links
  --strict            treat links that point outside the tree as problems
  --exclude-dir NAME  skip directories with this name, repeatable (e.g. .git, node_modules)
  --fix               rewrite absolute links that point inside the tree as relative links
  --dry-run           with --fix, only show what would change
```

Example:

```
$ linkdoctor --exclude-dir .git ./site
broken   assets/old-logo -> ../img/logo-v1.png
absolute bin/tool -> /home/me/site/vendor/tool   (relative: ../vendor/tool)

12 symlinks: 10 ok, 1 broken, 0 loop, 1 absolute-inside, 0 escape the tree
```

Exit codes: 0 nothing wrong, 1 problems found, 2 usage error or unreadable directory. After a successful `--fix` the fixed links no longer count, so a fix run on a tree with only absolute links exits 0.

## Configuration

None. No environment variables or config files.

## Project structure

```
main.go        flags, output, exit codes
scan.go        scanning, classification, fixing
scan_test.go   tests
```

## Tests

```
cd linkdoctor
go test ./...
```

The tests build real symlinks in temporary directories: ok, broken, looping, self-referencing, absolute inside, escaping, links to directories, a root passed through a symlink, excluded directories, empty and missing directories, the dry-run and real fix, JSON output and exit codes.

## Limitations

- Tested on Linux only. Windows symlinks (and junctions) were not tried; the code uses `syscall.ELOOP`, which may not behave the same there.
- A link counts as "inside" by comparing paths textually after resolving the root. Bind mounts and hardlinked directories are not understood.
- `--fix` is per link and not transactional: if it fails halfway, earlier links stay rewritten. Each link is replaced atomically (temp link, then rename).
- It does not repair broken links or guess where they should point.
- Files you cannot read are reported as a warning on stderr and skipped.
- A link that points to a relative path that climbs out of the tree and back in (`../root/a`) is classed `ok` if it resolves inside, since it survives a move only if the directory name stays the same; this is not flagged.

## Future improvements

- Flag relative links that only work because the root directory has a particular name.
- `--rewrite-prefix OLD NEW` for repointing broken links after a known move.
- Windows support.
