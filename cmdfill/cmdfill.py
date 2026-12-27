#!/usr/bin/env python3
"""cmdfill: named command templates with placeholders, filled in safely.

A template file holds lines like:

    deploy = rsync -av {src} {user=me}@{host}:{dest}

Placeholders: {name}, {name=default}, {name!raw}, {name=default!raw}.
Values are shell-quoted unless !raw is given. {{ and }} are literal braces.
"""
import argparse
import os
import re
import shlex
import subprocess
import sys

DEFAULT_FILE = "cmdfill.txt"
ENV_FILE = "CMDFILL_FILE"
NAME_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_-]*$")
# a placeholder body: name, optional =default, optional !raw
PH_RE = re.compile(r"\{([A-Za-z_][A-Za-z0-9_-]*)(?:=([^{}!]*))?(!raw)?\}")


class CmdfillError(Exception):
    pass


def parse_templates(text):
    """Return (templates dict name -> body, list of error strings)."""
    templates = {}
    errors = []
    lines = text.splitlines()
    i = 0
    while i < len(lines):
        lineno = i + 1
        line = lines[i]
        i += 1
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        # join continuation lines ending with a backslash
        while line.rstrip().endswith("\\") and i < len(lines):
            line = line.rstrip()[:-1].rstrip() + " " + lines[i].strip()
            i += 1
        if "=" not in line:
            errors.append(f"line {lineno}: expected 'name = command'")
            continue
        name, body = line.split("=", 1)
        name = name.strip()
        body = body.strip()
        if not NAME_RE.match(name):
            errors.append(f"line {lineno}: invalid template name {name!r}")
            continue
        if not body:
            errors.append(f"line {lineno}: template {name!r} has an empty command")
            continue
        if name in templates:
            errors.append(f"line {lineno}: duplicate template name {name!r}")
            continue
        bad = _check_braces(body)
        if bad:
            errors.append(f"line {lineno}: {bad}")
            continue
        templates[name] = body
    return templates, errors


def _check_braces(body):
    """Report stray braces that are neither {{ }} nor a valid placeholder."""
    stripped = body.replace("{{", "").replace("}}", "")
    stripped = PH_RE.sub("", stripped)
    if "{" in stripped or "}" in stripped:
        return "unbalanced or malformed brace (use {{ and }} for literal braces)"
    return None


def placeholders(body):
    """Ordered unique list of (name, default or None, raw)."""
    seen = {}
    for m in PH_RE.finditer(body.replace("{{", "").replace("}}", "")):
        name, default, raw = m.group(1), m.group(2), bool(m.group(3))
        if name not in seen:
            seen[name] = [default, raw]
        else:
            if seen[name][0] is None and default is not None:
                seen[name][0] = default
            seen[name][1] = seen[name][1] or raw
    return [(n, d, r) for n, (d, r) in seen.items()]


def fill(body, values):
    """Substitute placeholders. Raises CmdfillError for missing or unknown values."""
    known = {n for n, _, _ in placeholders(body)}
    unknown = sorted(set(values) - known)
    if unknown:
        raise CmdfillError(
            "unknown variable(s): " + ", ".join(unknown)
            + (" (template takes: " + ", ".join(sorted(known)) + ")" if known else " (template takes none)")
        )
    defaults = {n: d for n, d, _ in placeholders(body) if d is not None}
    missing = sorted(n for n in known if n not in values and n not in defaults)
    if missing:
        raise CmdfillError("missing value for: " + ", ".join(missing))

    def sub(m):
        if m.group(0) in ("{{", "}}"):
            return m.group(0)[0]
        name, raw = m.group(1), m.group(3)
        val = values.get(name, defaults.get(name))
        return val if raw else shlex.quote(val)

    # one pass, so substituted values are never re-scanned
    return re.sub(r"\{\{|\}\}|" + PH_RE.pattern, sub, body)


def parse_assignments(items):
    values = {}
    for item in items:
        if "=" not in item:
            raise CmdfillError(f"expected name=value, got {item!r}")
        k, v = item.split("=", 1)
        if not NAME_RE.match(k):
            raise CmdfillError(f"invalid variable name {k!r}")
        if k in values:
            raise CmdfillError(f"variable {k!r} given twice")
        values[k] = v
    return values


def resolve_path(arg):
    return arg or os.environ.get(ENV_FILE) or DEFAULT_FILE


def load(path):
    try:
        with open(path, encoding="utf-8") as f:
            text = f.read()
    except FileNotFoundError:
        raise CmdfillError(f"template file not found: {path} (use -f or set {ENV_FILE})")
    except (OSError, UnicodeDecodeError) as e:
        raise CmdfillError(f"cannot read {path}: {e}")
    templates, errors = parse_templates(text)
    if errors:
        raise CmdfillError("problems in " + path + ":\n  " + "\n  ".join(errors))
    return templates


def get(templates, name):
    if name not in templates:
        hint = ""
        close = [n for n in templates if name in n or n in name]
        if close:
            hint = " (similar: " + ", ".join(sorted(close)) + ")"
        raise CmdfillError(f"no template named {name!r}{hint}")
    return templates[name]


def describe(body):
    parts = []
    for n, d, _r in placeholders(body):
        parts.append(f"{n}={d}" if d is not None else n)
    return " ".join(parts)


def build_parser():
    p = argparse.ArgumentParser(prog="cmdfill", description=__doc__.split("\n\n")[0])
    p.add_argument("-f", "--file", help=f"template file (default: ${ENV_FILE} or ./{DEFAULT_FILE})")
    sub = p.add_subparsers(dest="cmd", required=True)
    sub.add_parser("list", help="list templates and their variables")
    s = sub.add_parser("show", help="show a template and its variables")
    s.add_argument("name")
    s = sub.add_parser("fill", help="print the filled command")
    s.add_argument("name")
    s.add_argument("assign", nargs="*", help="name=value")
    s = sub.add_parser("run", help="fill and run the command with /bin/sh")
    s.add_argument("name")
    s.add_argument("assign", nargs="*", help="name=value")
    s.add_argument("-n", "--dry-run", action="store_true", help="print instead of running")
    return p


def main(argv=None, out=None, err=None):
    out = out or sys.stdout
    err = err or sys.stderr
    args = build_parser().parse_args(argv)
    try:
        templates = load(resolve_path(args.file))
        if args.cmd == "list":
            if not templates:
                print("no templates defined", file=out)
                return 0
            width = max(len(n) for n in templates)
            for n in sorted(templates):
                print(f"{n.ljust(width)}  {describe(templates[n])}", file=out)
            return 0
        body = get(templates, args.name)
        if args.cmd == "show":
            print(body, file=out)
            vs = describe(body)
            print("variables: " + (vs if vs else "none"), file=out)
            return 0
        cmd = fill(body, parse_assignments(args.assign))
        if args.cmd == "fill" or args.dry_run:
            print(cmd, file=out)
            return 0
        out.flush()
        return subprocess.call(["/bin/sh", "-c", cmd])
    except CmdfillError as e:
        print(f"cmdfill: {e}", file=err)
        return 2


if __name__ == "__main__":
    sys.exit(main())
