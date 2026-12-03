#!/usr/bin/env python3
"""boilersync: find and fix drift in shared boilerplate files across directories.

A "canonical" directory holds the files that should be identical everywhere
(CI config, linter settings, editorconfig...). Each target directory is compared
file by file against it.
"""
import argparse
import difflib
import fnmatch
import json
import os
import shutil
import sys

IGNORE_FILE = ".boilersyncignore"
ALWAYS_SKIP_DIRS = {".git", "__pycache__", "node_modules"}

OK, MISSING, MODIFIED = "ok", "missing", "modified"


class SyncError(Exception):
    """User-facing error (bad path, unreadable file, ...)."""


def read_ignore_patterns(canonical):
    path = os.path.join(canonical, IGNORE_FILE)
    if not os.path.isfile(path):
        return []
    patterns = []
    with open(path, encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if line and not line.startswith("#"):
                patterns.append(line)
    return patterns


def matches_any(rel, patterns):
    """Match a posix relative path against globs; a pattern without a slash
    also matches the file name alone (so '*.md' matches 'docs/a.md')."""
    name = rel.rsplit("/", 1)[-1]
    for pat in patterns:
        if fnmatch.fnmatchcase(rel, pat):
            return True
        if "/" not in pat and fnmatch.fnmatchcase(name, pat):
            return True
    return False


def list_canonical(canonical, include=None, exclude=None):
    """Return sorted posix-style relative paths of managed files."""
    if not os.path.isdir(canonical):
        raise SyncError("canonical directory not found: %s" % canonical)
    ignore = read_ignore_patterns(canonical) + [IGNORE_FILE] + list(exclude or [])
    found = []
    for root, dirs, files in os.walk(canonical):
        dirs[:] = [d for d in dirs if d not in ALWAYS_SKIP_DIRS]
        for f in files:
            full = os.path.join(root, f)
            rel = os.path.relpath(full, canonical).replace(os.sep, "/")
            if matches_any(rel, ignore):
                continue
            if include and not matches_any(rel, include):
                continue
            found.append(rel)
    return sorted(found)


def read_bytes(path):
    try:
        with open(path, "rb") as fh:
            return fh.read()
    except OSError as exc:
        raise SyncError("cannot read %s: %s" % (path, exc.strerror or exc))


def normalise(data, ignore_eol):
    if ignore_eol:
        return data.replace(b"\r\n", b"\n")
    return data


def compare(canonical, target, rels, ignore_eol=True):
    """Return list of (rel, status) for one target."""
    if not os.path.isdir(target):
        raise SyncError("target directory not found: %s" % target)
    results = []
    for rel in rels:
        src = read_bytes(os.path.join(canonical, rel))
        dst_path = os.path.join(target, rel)
        if not os.path.isfile(dst_path):
            results.append((rel, MISSING))
            continue
        dst = read_bytes(dst_path)
        same = normalise(src, ignore_eol) == normalise(dst, ignore_eol)
        results.append((rel, OK if same else MODIFIED))
    return results


def is_binary(data):
    return b"\x00" in data[:8192]


def make_diff(canonical, target, rel, ignore_eol=True):
    src = read_bytes(os.path.join(canonical, rel))
    dst_path = os.path.join(target, rel)
    dst = read_bytes(dst_path) if os.path.isfile(dst_path) else b""
    if is_binary(src) or is_binary(dst):
        return "Binary files differ: %s\n" % rel
    a = normalise(dst, ignore_eol).decode("utf-8", "replace").splitlines(keepends=True)
    b = normalise(src, ignore_eol).decode("utf-8", "replace").splitlines(keepends=True)
    return "".join(difflib.unified_diff(
        a, b, fromfile="%s (target)" % rel, tofile="%s (canonical)" % rel))


def apply_changes(canonical, target, results, backup=False, only_missing=False,
                  dry_run=False):
    """Copy canonical files over drifted ones. Returns list of (rel, action)."""
    actions = []
    for rel, status in results:
        if status == OK:
            continue
        if status == MODIFIED and only_missing:
            actions.append((rel, "skipped"))
            continue
        dst = os.path.join(target, rel)
        if dry_run:
            actions.append((rel, "would create" if status == MISSING else "would overwrite"))
            continue
        os.makedirs(os.path.dirname(dst) or ".", exist_ok=True)
        if status == MODIFIED and backup:
            shutil.copy2(dst, dst + ".bak")
        shutil.copyfile(os.path.join(canonical, rel), dst)
        actions.append((rel, "created" if status == MISSING else "overwritten"))
    return actions


def build_parser():
    p = argparse.ArgumentParser(
        prog="boilersync",
        description="Check or sync shared boilerplate files against a canonical directory.")
    sub = p.add_subparsers(dest="command", required=True)

    def common(sp):
        sp.add_argument("canonical", help="directory holding the canonical files")
        sp.add_argument("targets", nargs="+", help="directories to compare or update")
        sp.add_argument("--include", action="append", default=[], metavar="GLOB",
                        help="only manage files matching GLOB (repeatable)")
        sp.add_argument("--exclude", action="append", default=[], metavar="GLOB",
                        help="skip files matching GLOB (repeatable)")
        sp.add_argument("--strict-eol", action="store_true",
                        help="treat CRLF and LF as different (default: ignore)")

    c = sub.add_parser("check", help="report drift; exit 1 if any target differs")
    common(c)
    c.add_argument("--json", action="store_true", help="machine-readable output")

    d = sub.add_parser("diff", help="show unified diffs for drifted files")
    common(d)

    a = sub.add_parser("apply", help="copy canonical files into targets")
    common(a)
    a.add_argument("--dry-run", action="store_true", help="show what would change")
    a.add_argument("--backup", action="store_true", help="keep FILE.bak of overwritten files")
    a.add_argument("--only-missing", action="store_true",
                   help="create missing files but never overwrite existing ones")
    return p


def run(argv, out=None, err=None):
    out = out or sys.stdout
    err = err or sys.stderr
    args = build_parser().parse_args(argv)
    try:
        rels = list_canonical(args.canonical, args.include, args.exclude)
        if not rels:
            raise SyncError("no managed files found in %s (check --include/--exclude "
                            "and %s)" % (args.canonical, IGNORE_FILE))
        ignore_eol = not args.strict_eol
        drift = False
        report = {}
        for target in args.targets:
            if os.path.abspath(target) == os.path.abspath(args.canonical):
                raise SyncError("target is the same directory as canonical: %s" % target)
            results = compare(args.canonical, target, rels, ignore_eol)
            report[target] = results
            if any(s != OK for _, s in results):
                drift = True

        if args.command == "check":
            if args.json:
                payload = {t: [{"file": r, "status": s} for r, s in res]
                           for t, res in report.items()}
                out.write(json.dumps(payload, indent=2) + "\n")
            else:
                for target, res in report.items():
                    bad = [(r, s) for r, s in res if s != OK]
                    out.write("%s: %d/%d in sync\n" % (target, len(res) - len(bad), len(res)))
                    for r, s in bad:
                        out.write("  %-8s %s\n" % (s, r))
            return 1 if drift else 0

        if args.command == "diff":
            for target, res in report.items():
                for r, s in res:
                    if s == OK:
                        continue
                    out.write("# %s: %s (%s)\n" % (target, r, s))
                    out.write(make_diff(args.canonical, target, r, ignore_eol))
            return 1 if drift else 0

        if args.command == "apply":
            for target, res in report.items():
                actions = apply_changes(args.canonical, target, res, args.backup,
                                        args.only_missing, args.dry_run)
                if not actions:
                    out.write("%s: already in sync\n" % target)
                for r, act in actions:
                    out.write("%s: %s %s\n" % (target, act, r))
            return 0
    except SyncError as exc:
        err.write("boilersync: %s\n" % exc)
        return 2
    except OSError as exc:
        err.write("boilersync: %s\n" % exc)
        return 2
    return 2


def main():
    try:
        sys.exit(run(sys.argv[1:]))
    except SystemExit:
        raise
    except KeyboardInterrupt:
        sys.exit(130)


if __name__ == "__main__":
    main()
