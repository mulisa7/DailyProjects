#!/usr/bin/env python3
"""bigblobs: list the biggest files stored anywhere in a git repository's history."""
import argparse
import json
import re
import subprocess
import sys

UNITS = {"": 1, "b": 1, "k": 1024, "kb": 1024, "m": 1024 ** 2, "mb": 1024 ** 2,
         "g": 1024 ** 3, "gb": 1024 ** 3}


class BigBlobsError(Exception):
    pass


def parse_size(text):
    m = re.fullmatch(r"\s*(\d+(?:\.\d+)?)\s*([a-zA-Z]*)\s*", str(text))
    if not m or m.group(2).lower() not in UNITS:
        raise BigBlobsError("bad size %r (try 500k, 2M, 1.5G or a plain byte count)" % (text,))
    return int(float(m.group(1)) * UNITS[m.group(2).lower()])


def human(n):
    size = float(n)
    for unit in ("B", "KB", "MB", "GB"):
        if size < 1024 or unit == "GB":
            return "%d B" % size if unit == "B" else "%.1f %s" % (size, unit)
        size /= 1024


def git(repo, args, input_text=None):
    try:
        p = subprocess.run(["git", "-C", repo] + args, input=input_text,
                           capture_output=True, text=True, encoding="utf-8", errors="replace")
    except FileNotFoundError:
        raise BigBlobsError("git was not found on PATH")
    if p.returncode != 0:
        msg = p.stderr.strip().splitlines()
        raise BigBlobsError(msg[-1] if msg else "git %s failed" % args[0])
    return p.stdout


def check_repo(repo):
    out = git(repo, ["rev-parse", "--is-inside-work-tree", "--is-bare-repository"]).split()
    if "true" not in out:
        raise BigBlobsError("%s is not a git repository" % repo)


def has_commits(repo):
    p = subprocess.run(["git", "-C", repo, "rev-parse", "--verify", "-q", "--all"],
                       capture_output=True, text=True)
    return bool(p.stdout.strip())


def collect_blobs(repo):
    """Return {sha: {size, disk, paths}} for every blob reachable from any ref."""
    listing = git(repo, ["rev-list", "--objects", "--all"])
    names = {}
    for line in listing.splitlines():
        sha, _, path = line.partition(" ")
        if path:
            names.setdefault(sha, set()).add(path)
    shas = [line.split(" ", 1)[0] for line in listing.splitlines()]
    if not shas:
        return {}
    fmt = "%(objecttype) %(objectname) %(objectsize) %(objectsize:disk)"
    out = git(repo, ["cat-file", "--batch-check=" + fmt], "\n".join(shas) + "\n")
    blobs = {}
    for line in out.splitlines():
        parts = line.split()
        if len(parts) == 4 and parts[0] == "blob":
            blobs[parts[1]] = {"size": int(parts[2]), "disk": int(parts[3]),
                               "paths": sorted(names.get(parts[1], []))}
    return blobs


def head_state(repo):
    """Return {sha: [paths]} of blobs in the current HEAD tree (empty if unborn)."""
    p = subprocess.run(["git", "-C", repo, "rev-parse", "--verify", "-q", "HEAD"],
                       capture_output=True, text=True)
    if p.returncode != 0:
        return {}
    state = {}
    for line in git(repo, ["ls-tree", "-r", "-z", "HEAD"]).split("\0"):
        if not line:
            continue
        meta, _, path = line.partition("\t")
        fields = meta.split()
        if len(fields) == 3 and fields[1] == "blob":
            state.setdefault(fields[2], []).append(path)
    return state


def introducing_commit(repo, sha):
    """Oldest commit that added this blob, or None."""
    out = git(repo, ["log", "--all", "--find-object=" + sha, "--format=%h|%an|%ad|%s",
                     "--date=short"])
    lines = [l for l in out.splitlines() if l]
    if not lines:
        return None
    h, author, date, subject = (lines[-1].split("|", 3) + ["", "", "", ""])[:4]
    return {"commit": h, "author": author, "date": date, "subject": subject}


def analyse(repo, top=20, min_size=0, history_only=False, by_path=False):
    check_repo(repo)
    if not has_commits(repo):
        return []
    blobs = collect_blobs(repo)
    in_head = head_state(repo)
    rows = []
    for sha, info in blobs.items():
        if info["size"] < min_size:
            continue
        current = sha in in_head
        if history_only and current:
            continue
        paths = sorted(set(in_head.get(sha, []))) if current else info["paths"]
        paths = paths or ["(unnamed)"]
        rows.append({"sha": sha, "size": info["size"], "disk": info["disk"],
                     "path": paths[0], "other_paths": paths[1:], "in_head": current})
    if by_path:
        grouped = {}
        for r in rows:
            g = grouped.setdefault(r["path"], {"path": r["path"], "size": 0, "disk": 0,
                                               "versions": 0, "in_head": False, "sha": r["sha"]})
            g["size"] += r["size"]
            g["disk"] += r["disk"]
            g["versions"] += 1
            g["in_head"] = g["in_head"] or r["in_head"]
        rows = list(grouped.values())
    rows.sort(key=lambda r: (-r["size"], r["path"]))
    rows = rows[:top] if top else rows
    if not by_path:
        for r in rows:
            r["introduced"] = introducing_commit(repo, r["sha"])
    return rows


def render(rows, by_path):
    if not rows:
        return "No blobs matched.\n"
    lines = []
    for r in rows:
        where = "in HEAD" if r["in_head"] else "history only"
        if by_path:
            lines.append("%10s  %3d version%s  %-12s %s" % (
                human(r["size"]), r["versions"], "" if r["versions"] == 1 else "s", where, r["path"]))
        else:
            lines.append("%10s  %-12s %s  %s" % (human(r["size"]), where, r["sha"][:10], r["path"]))
            intro = r.get("introduced")
            if intro:
                lines.append("            added %s by %s in %s: %s" % (
                    intro["date"], intro["author"], intro["commit"], intro["subject"]))
            if r["other_paths"]:
                lines.append("            also named: " + ", ".join(r["other_paths"][:3]))
    return "\n".join(lines) + "\n"


def build_parser():
    p = argparse.ArgumentParser(prog="bigblobs", description=__doc__)
    p.add_argument("repo", nargs="?", default=".", help="path to the repository (default: .)")
    p.add_argument("-n", "--top", type=int, default=20, help="rows to show, 0 for all (default 20)")
    p.add_argument("--min-size", default="0", help="ignore blobs smaller than this, e.g. 500k")
    p.add_argument("--history-only", action="store_true",
                   help="only blobs that are no longer in the current HEAD")
    p.add_argument("--by-path", action="store_true",
                   help="add up every version stored under the same path")
    p.add_argument("--json", action="store_true", help="print JSON instead of a table")
    p.add_argument("--fail-over", metavar="SIZE",
                   help="exit 1 if any blob is larger than SIZE (for CI)")
    return p


def main(argv=None):
    args = build_parser().parse_args(argv)
    try:
        if args.top < 0:
            raise BigBlobsError("--top must be 0 or more")
        min_size = parse_size(args.min_size)
        limit = parse_size(args.fail_over) if args.fail_over else None
        rows = analyse(args.repo, args.top, min_size, args.history_only, args.by_path)
        over = False
        if limit is not None:
            biggest = analyse(args.repo, 1, limit + 1, args.history_only, False)
            over = bool(biggest)
    except BigBlobsError as e:
        print("bigblobs: %s" % e, file=sys.stderr)
        return 2
    if args.json:
        print(json.dumps(rows, indent=2))
    else:
        sys.stdout.write(render(rows, args.by_path))
    return 1 if over else 0


if __name__ == "__main__":
    sys.exit(main())
