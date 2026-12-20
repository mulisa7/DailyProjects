#!/usr/bin/env python3
"""lockscan: audit an npm package-lock.json for install scripts and risky sources, offline."""
import argparse
import json
import os
import sys
from urllib.parse import urlparse

DEFAULT_REGISTRIES = ("registry.npmjs.org", "registry.yarnpkg.com")
SCRIPT_KEYS = ("preinstall", "install", "postinstall")
GIT_PREFIXES = ("git+", "git:", "git@", "github:", "gitlab:", "bitbucket:", "ssh:")


class LockError(Exception):
    pass


def load_lock(path):
    """Return the parsed lockfile; path may be a file or a directory."""
    if os.path.isdir(path):
        path = os.path.join(path, "package-lock.json")
    if not os.path.isfile(path):
        raise LockError("no package-lock.json found at %s" % path)
    try:
        with open(path, encoding="utf-8") as fh:
            data = json.load(fh)
    except json.JSONDecodeError as exc:
        raise LockError("%s is not valid JSON: %s" % (path, exc))
    except OSError as exc:
        raise LockError("cannot read %s: %s" % (path, exc))
    if not isinstance(data, dict):
        raise LockError("%s: top level is not an object" % path)
    return path, data


def name_from_path(key):
    """'node_modules/a/node_modules/@s/b' -> '@s/b'."""
    marker = "node_modules/"
    idx = key.rfind(marker)
    return key[idx + len(marker):] if idx != -1 else key


def iter_packages(data):
    """Yield (location, name, info) for every package. Handles lockfile v1 to v3."""
    pkgs = data.get("packages")
    if isinstance(pkgs, dict):
        for key, info in pkgs.items():
            if key == "" or not isinstance(info, dict):
                continue
            yield key, info.get("name") or name_from_path(key), info
        return
    deps = data.get("dependencies")
    if isinstance(deps, dict):
        yield from _walk_v1(deps, "")


def _walk_v1(deps, prefix):
    for name, info in deps.items():
        if not isinstance(info, dict):
            continue
        loc = "%snode_modules/%s" % (prefix, name)
        yield loc, name, info
        if isinstance(info.get("dependencies"), dict):
            yield from _walk_v1(info["dependencies"], loc + "/")


def classify_source(resolved, registries):
    """Return (kind, detail) for a resolved URL. kind: registry, git, http, url, local, none."""
    if not resolved:
        return "none", ""
    if resolved.startswith(GIT_PREFIXES):
        return "git", resolved
    if resolved.startswith(("file:", "link:")):
        return "local", resolved
    parsed = urlparse(resolved)
    if parsed.scheme not in ("http", "https"):
        return "url", resolved
    if parsed.scheme == "http":
        return "http", resolved
    if parsed.hostname and parsed.hostname.lower() in registries:
        return "registry", resolved
    return "url", resolved


def read_installed_scripts(root, location):
    """Read real script text from node_modules if it is present; else {}."""
    if not root:
        return {}
    pj = os.path.join(root, location, "package.json")
    try:
        with open(pj, encoding="utf-8") as fh:
            scripts = json.load(fh).get("scripts") or {}
    except (OSError, ValueError, AttributeError):
        return {}
    if not isinstance(scripts, dict):
        return {}
    return {k: str(scripts[k]) for k in SCRIPT_KEYS if k in scripts}


def scan(data, registries=DEFAULT_REGISTRIES, root=None, prod_only=False):
    """Return a list of finding dicts."""
    registries = tuple(r.lower() for r in registries)
    findings = []
    for loc, name, info in iter_packages(data):
        if prod_only and info.get("dev"):
            continue
        version = info.get("version", "")
        base = {"package": name, "version": version, "location": loc,
                "dev": bool(info.get("dev"))}
        if info.get("link"):
            continue
        if info.get("hasInstallScript"):
            f = dict(base, kind="install-script",
                     message="runs code at install time")
            f["scripts"] = read_installed_scripts(root, loc)
            findings.append(f)
        resolved = info.get("resolved")
        kind, detail = classify_source(resolved, registries)
        if kind == "git":
            findings.append(dict(base, kind="git-dependency",
                                 message="fetched from git, not the registry: %s" % detail))
        elif kind == "http":
            findings.append(dict(base, kind="insecure-url",
                                 message="downloaded over plain http: %s" % detail))
        elif kind == "url":
            findings.append(dict(base, kind="foreign-source",
                                 message="resolved outside the trusted registries: %s" % detail))
        if kind in ("registry", "http", "url") and not info.get("integrity"):
            findings.append(dict(base, kind="no-integrity",
                                 message="no integrity hash recorded"))
    findings.sort(key=lambda f: (f["kind"], f["package"], f["version"], f["location"]))
    return findings


def parse_allow(items):
    """Allow entries are 'name' (any version) or 'name@version'."""
    out = set()
    for item in items:
        item = item.strip()
        if item and not item.startswith("#"):
            out.add(item)
    return out


def apply_allow(findings, allow, kinds=("install-script",)):
    kept, allowed = [], []
    for f in findings:
        if f["kind"] in kinds and (f["package"] in allow or
                                   "%s@%s" % (f["package"], f["version"]) in allow):
            allowed.append(f)
        else:
            kept.append(f)
    return kept, allowed


def render_text(findings, allowed, total):
    lines = []
    if not findings:
        lines.append("No findings in %d packages." % total)
    for f in findings:
        tag = " (dev)" if f["dev"] else ""
        lines.append("%-15s %s@%s%s" % (f["kind"], f["package"], f["version"], tag))
        lines.append("    %s" % f["message"])
        for key, text in f.get("scripts", {}).items():
            lines.append("    %s: %s" % (key, text))
        if f["location"].count("node_modules/") > 1:
            lines.append("    at %s" % f["location"])
    if allowed:
        lines.append("")
        lines.append("%d finding(s) hidden by the allow list." % len(allowed))
    if findings:
        lines.append("")
        lines.append("%d finding(s) in %d packages." % (len(findings), total))
    return "\n".join(lines)


def build_parser():
    p = argparse.ArgumentParser(
        prog="lockscan",
        description="Audit package-lock.json for install scripts, git/URL sources and missing integrity hashes.")
    p.add_argument("path", nargs="?", default=".",
                   help="package-lock.json or a project folder (default: current folder)")
    p.add_argument("--allow", action="append", default=[], metavar="PKG",
                   help="accept install scripts of PKG or PKG@VERSION (repeatable)")
    p.add_argument("--allow-file", metavar="FILE",
                   help="file with one allowed package per line, # for comments")
    p.add_argument("--registry", action="append", default=[], metavar="HOST",
                   help="extra trusted registry host (repeatable)")
    p.add_argument("--prod-only", action="store_true", help="ignore dev dependencies")
    p.add_argument("--json", action="store_true", help="print findings as JSON")
    return p


def main(argv=None, out=None, err=None):
    out = out or sys.stdout
    err = err or sys.stderr
    try:
        args = build_parser().parse_args(argv)
    except SystemExit as exc:
        return 2 if exc.code else 0
    allow = parse_allow(args.allow)
    if args.allow_file:
        try:
            with open(args.allow_file, encoding="utf-8") as fh:
                allow |= parse_allow(fh.read().splitlines())
        except OSError as exc:
            print("lockscan: cannot read allow file: %s" % exc, file=err)
            return 2
    try:
        path, data = load_lock(args.path)
    except LockError as exc:
        print("lockscan: %s" % exc, file=err)
        return 2
    if "packages" not in data and "dependencies" not in data:
        print("lockscan: %s has no packages or dependencies section" % path, file=err)
        return 2
    version = data.get("lockfileVersion")
    root = os.path.dirname(os.path.abspath(path))
    if not os.path.isdir(os.path.join(root, "node_modules")):
        root = None
    registries = DEFAULT_REGISTRIES + tuple(args.registry)
    findings = scan(data, registries, root, args.prod_only)
    findings, allowed = apply_allow(findings, allow)
    total = sum(1 for _ in iter_packages(data))
    if "packages" not in data and version in (None, 1):
        print("lockscan: note: lockfileVersion 1 does not record install scripts; "
              "regenerate with a current npm to check them", file=err)
    if args.json:
        json.dump({"packages": total, "findings": findings,
                   "allowed": len(allowed)}, out, indent=2)
        out.write("\n")
    else:
        print(render_text(findings, allowed, total), file=out)
    return 1 if findings else 0


if __name__ == "__main__":
    sys.exit(main())
