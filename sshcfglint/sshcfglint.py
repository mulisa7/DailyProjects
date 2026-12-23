#!/usr/bin/env python3
"""sshcfglint - read-only linter for OpenSSH client config files."""
import argparse
import fnmatch
import glob
import json
import os
import shlex
import stat
import sys

MAX_INCLUDE_DEPTH = 16

KNOWN = set("""
addkeystoagent addressfamily batchmode bindaddress bindinterface canonicaldomains
canonicalizefallbacklocal canonicalizehostname canonicalizemaxdots
canonicalizepermittedcnames casignaturealgorithms certificatefile
channeltimeout checkhostip ciphers clearallforwardings compression connectionattempts
connecttimeout controlmaster controlpath controlpersist dynamicforward
enableescapecommandline enablesshkeysign escapechar exitonforwardfailure
fingerprinthash forkafterauthentication forwardagent forwardx11 forwardx11timeout
forwardx11trusted gatewayports globalknownhostsfile gssapiauthentication
gssapidelegatecredentials hashknownhosts host hostbasedacceptedalgorithms
hostbasedauthentication hostkeyalgorithms hostkeyalias hostname identitiesonly
identityagent identityfile ignoreunknown include ipqos kbdinteractiveauthentication
kbdinteractivedevices kexalgorithms knownhostscommand localcommand localforward
loglevel logverbose macs match nohostauthenticationforlocalhost numberofpasswordprompts
obscurekeystroketiming passwordauthentication permitlocalcommand permitremoteopen
pkcs11provider port preferredauthentications protocol proxycommand proxyjump
proxyusefdpass pubkeyacceptedalgorithms pubkeyauthentication rekeylimit remotecommand
remoteforward requesttty requiredrsasize revokedhostkeys securitykeyprovider sendenv
serveralivecountmax serveraliveinterval sessiontype setenv stdinnull streamlocalbindmask
streamlocalbindunlink stricthostkeychecking syslogfacility tcpkeepalive tag tunnel
tunneldevice updatehostkeys user userknownhostsfile verifyhostkeydns visualhostkey
xauthlocation
""".split())

# Options that may legitimately appear several times; the rest use first-value-wins.
CUMULATIVE = {
    "identityfile", "certificatefile", "localforward", "remoteforward", "dynamicforward",
    "sendenv", "setenv", "include", "canonicaldomains", "canonicalizepermittedcnames",
    "host", "match",
}

SEVERITY_ORDER = {"info": 0, "warning": 1, "error": 2}


class Finding:
    def __init__(self, file, line, severity, code, message):
        self.file, self.line = file, line
        self.severity, self.code, self.message = severity, code, message

    def as_dict(self):
        return {"file": self.file, "line": self.line, "severity": self.severity,
                "code": self.code, "message": self.message}

    def __str__(self):
        return f"{self.file}:{self.line}: {self.severity} {self.code} {self.message}"


class Entry:
    def __init__(self, file, line, keyword, args):
        self.file, self.line = file, line
        self.keyword, self.args = keyword, args
        self.key = keyword.lower()


class Block:
    def __init__(self, kind, patterns, entry):
        self.kind = kind          # "global", "host" or "match"
        self.patterns = patterns
        self.entry = entry
        self.options = []         # list of Entry


def split_line(text):
    """Return (keyword, argument string) or None for blank/comment lines."""
    s = text.strip()
    if not s or s.startswith("#"):
        return None
    i = 0
    while i < len(s) and not s[i].isspace() and s[i] != "=":
        i += 1
    keyword = s[:i]
    rest = s[i:].lstrip()
    if rest.startswith("="):
        rest = rest[1:].lstrip()
    return keyword, rest


def read_text(path):
    with open(path, "r", encoding="utf-8", errors="replace") as fh:
        return fh.read()


def expand_user(path, home):
    if path == "~" or path.startswith("~/"):
        return home + path[1:]
    return path


def load_entries(path, text, home, base_dir, findings, depth=0, stack=()):
    """Flatten a config and its Includes into an ordered list of Entry objects."""
    entries = []
    for n, raw in enumerate(text.splitlines(), 1):
        parsed = split_line(raw)
        if parsed is None:
            continue
        keyword, rest = parsed
        try:
            args = shlex.split(rest, comments=False, posix=True)
        except ValueError:
            findings.append(Finding(path, n, "error", "E001",
                                    f"unbalanced quote in arguments of '{keyword}'"))
            continue
        if not args:
            findings.append(Finding(path, n, "error", "E001",
                                    f"'{keyword}' has no argument"))
            continue
        e = Entry(path, n, keyword, args)
        if e.key == "include":
            entries.append(e)
            entries.extend(follow_include(e, home, base_dir, findings, depth, stack))
        else:
            entries.append(e)
    return entries


def follow_include(e, home, base_dir, findings, depth, stack):
    out = []
    if depth + 1 > MAX_INCLUDE_DEPTH:
        findings.append(Finding(e.file, e.line, "error", "E061",
                                f"Include nesting deeper than {MAX_INCLUDE_DEPTH}"))
        return out
    for pat in e.args:
        pat = expand_user(pat, home)
        if not os.path.isabs(pat):
            pat = os.path.join(base_dir, pat)
        matches = sorted(m for m in glob.glob(pat) if os.path.isfile(m))
        if not matches:
            findings.append(Finding(e.file, e.line, "warning", "W060",
                                    f"Include '{pat}' matches no files (ssh ignores this silently)"))
        for m in matches:
            real = os.path.realpath(m)
            if real in stack:
                findings.append(Finding(e.file, e.line, "error", "E061",
                                        f"Include cycle: '{m}' is already being read"))
                continue
            try:
                text = read_text(m)
            except OSError as exc:
                findings.append(Finding(e.file, e.line, "error", "E062",
                                        f"cannot read included file '{m}': {exc.strerror}"))
                continue
            out.extend(load_entries(m, text, home, base_dir, findings, depth + 1, stack + (real,)))
    return out


def build_blocks(entries, findings):
    blocks = [Block("global", ["*"], None)]
    for e in entries:
        if e.key == "host":
            blocks.append(Block("host", e.args, e))
        elif e.key == "match":
            blocks.append(Block("match", e.args, e))
        elif e.key == "include":
            continue
        else:
            blocks[-1].options.append(e)
    return blocks


def pattern_matches(patterns, name):
    """OpenSSH Host semantics: any positive match and no negated match."""
    hit = False
    for p in patterns:
        if p.startswith("!"):
            if fnmatch.fnmatchcase(name, p[1:]):
                return False
        elif fnmatch.fnmatchcase(name, p):
            hit = True
    return hit


def is_literal(p):
    return not p.startswith("!") and not any(c in p for c in "*?")


def check_keywords(entries, findings):
    ignore = set()
    for e in entries:
        if e.key == "ignoreunknown":
            ignore.update(a.lower() for a in e.args[0].split(","))
    for e in entries:
        if e.key not in KNOWN and e.key not in ignore:
            findings.append(Finding(e.file, e.line, "warning", "W010",
                                    f"unknown keyword '{e.keyword}' (ssh will refuse to run with it, "
                                    f"unless listed in IgnoreUnknown)"))


def check_blocks(blocks, findings):
    seen_patterns = {}
    for b in blocks:
        if b.kind == "host":
            if not b.patterns:
                continue
            for p in b.patterns:
                if p in seen_patterns and not p.startswith("!"):
                    prev = seen_patterns[p]
                    findings.append(Finding(b.entry.file, b.entry.line, "warning", "W020",
                                            f"Host '{p}' is already defined at {prev.file}:{prev.line}; "
                                            f"options here only apply where the earlier block set nothing"))
                else:
                    seen_patterns.setdefault(p, b.entry)
        first = {}
        for o in b.options:
            if o.key in CUMULATIVE:
                continue
            if o.key in first:
                findings.append(Finding(o.file, o.line, "warning", "W021",
                                        f"'{o.keyword}' is already set at line {first[o.key].line} "
                                        f"in this block; this later value is ignored"))
            else:
                first[o.key] = o
    # first value wins across blocks: a later literal Host loses to an earlier matching block
    for j, later in enumerate(blocks):
        if later.kind != "host":
            continue
        pos = [p for p in later.patterns if not p.startswith("!")]
        if not pos or not all(is_literal(p) for p in pos):
            continue
        for earlier in blocks[:j]:
            if earlier.kind == "match":
                continue
            if not all(pattern_matches(earlier.patterns, p) for p in pos):
                continue
            ef = {}
            for o in earlier.options:
                if o.key not in CUMULATIVE:
                    ef.setdefault(o.key, o)
            for o in later.options:
                if o.key in CUMULATIVE or o.key not in ef:
                    continue
                if [a.lower() for a in ef[o.key].args] == [a.lower() for a in o.args]:
                    continue
                where = "the top of the file" if earlier.kind == "global" else \
                    f"'Host {' '.join(earlier.patterns)}' at line {earlier.entry.line}"
                findings.append(Finding(o.file, o.line, "warning", "W022",
                                        f"'{o.keyword}' is overridden by line {ef[o.key].line} "
                                        f"({where}), which comes first and also matches "
                                        f"{', '.join(pos)}; move the specific block above it"))


def check_options(entries, home, findings):
    for e in entries:
        v = e.args[0]
        if e.key == "stricthostkeychecking" and v.lower() in ("no", "off", "false"):
            findings.append(Finding(e.file, e.line, "warning", "W040",
                                    "StrictHostKeyChecking is off: changed or forged host keys are accepted"))
        elif e.key == "userknownhostsfile" and v == "/dev/null":
            findings.append(Finding(e.file, e.line, "warning", "W041",
                                    "UserKnownHostsFile /dev/null: host keys are never remembered or checked"))
        elif e.key == "identityfile":
            check_identity(e, home, findings)
        elif e.key == "forwardagent" and v.lower() in ("yes", "true"):
            findings.append(Finding(e.file, e.line, "info", "I070",
                                    "ForwardAgent yes lets the remote host use your agent; "
                                    "prefer it only on hosts you trust, or use ProxyJump"))


def check_identity(e, home, findings):
    raw = e.args[0]
    if raw.lower() == "none":
        return
    if raw.endswith(".pub"):
        findings.append(Finding(e.file, e.line, "warning", "W031",
                                f"IdentityFile '{raw}' is a public key; ssh needs the private key file"))
    path = expand_user(raw, home).replace("%d", home)
    if "%" in path or "${" in path or not os.path.isabs(path):
        return  # token or relative to the working directory: cannot judge statically
    if not os.path.exists(path):
        findings.append(Finding(e.file, e.line, "warning", "W030",
                                f"IdentityFile '{raw}' does not exist"))
        return
    try:
        mode = os.stat(path).st_mode
    except OSError:
        return
    if mode & (stat.S_IRWXG | stat.S_IRWXO) and not path.endswith(".pub"):
        findings.append(Finding(e.file, e.line, "warning", "W032",
                                f"IdentityFile '{raw}' has mode {stat.S_IMODE(mode):04o}; "
                                f"ssh ignores private keys readable by others"))


def hop_name(hop):
    hop = hop.split("@")[-1]
    if hop.startswith("["):
        return hop
    return hop.split(":")[0]


def check_proxy_cycles(blocks, findings):
    graph, where = {}, {}
    for b in blocks:
        if b.kind != "host":
            continue
        for p in b.patterns:
            if not is_literal(p):
                continue
            for o in b.options:
                if o.key == "proxyjump" and o.args[0].lower() != "none":
                    graph.setdefault(p, [hop_name(h) for h in o.args[0].split(",")])
                    where.setdefault(p, o)
    reported = set()
    for start in graph:
        path, cur = [start], start
        seen = {start}
        while True:
            nxt = next((h for h in graph.get(cur, []) if h in graph), None)
            if nxt is None:
                break
            if nxt in seen:
                cyc = frozenset(path[path.index(nxt):])
                if cyc not in reported:
                    reported.add(cyc)
                    o = where[start]
                    findings.append(Finding(o.file, o.line, "error", "E050",
                                            "ProxyJump loop: " + " -> ".join(path[path.index(nxt):] + [nxt])))
                break
            path.append(nxt)
            seen.add(nxt)
            cur = nxt


def check_file_mode(path, findings):
    try:
        mode = os.stat(path).st_mode
    except OSError:
        return
    if mode & (stat.S_IWGRP | stat.S_IWOTH):
        findings.append(Finding(path, 1, "error", "E070",
                                f"config has mode {stat.S_IMODE(mode):04o}; ssh refuses configs "
                                f"writable by group or others ('Bad owner or permissions')"))


def lint_text(path, text, home, base_dir, check_mode=False):
    findings = []
    entries = load_entries(path, text, home, base_dir, findings,
                           stack=(os.path.realpath(path),) if os.path.exists(path) else ())
    blocks = build_blocks(entries, findings)
    check_keywords(entries, findings)
    check_blocks(blocks, findings)
    check_options(entries, home, findings)
    check_proxy_cycles(blocks, findings)
    if check_mode:
        check_file_mode(path, findings)
    findings.sort(key=lambda f: (f.file, f.line, f.code))
    return findings


def main(argv=None, stdin=None, stdout=None, stderr=None):
    stdin = stdin or sys.stdin
    stdout = stdout or sys.stdout
    stderr = stderr or sys.stderr
    ap = argparse.ArgumentParser(prog="sshcfglint",
                                 description="Lint an OpenSSH client config (read-only).")
    ap.add_argument("file", nargs="?", help="config file, or - for stdin (default ~/.ssh/config)")
    ap.add_argument("--home", default=os.path.expanduser("~"), help="home directory used for ~ (default $HOME)")
    ap.add_argument("--base", help="directory for relative Include paths (default <home>/.ssh)")
    ap.add_argument("--json", action="store_true", help="print findings as JSON")
    ap.add_argument("--min-severity", choices=list(SEVERITY_ORDER), default="info")
    ap.add_argument("--strict", action="store_true", help="exit 1 on warnings as well as errors")
    try:
        args = ap.parse_args(argv)
    except SystemExit as exc:
        return 2 if exc.code else 0
    base = args.base or os.path.join(args.home, ".ssh")
    path = args.file or os.path.join(args.home, ".ssh", "config")
    try:
        if path == "-":
            text, path, check_mode = stdin.read(), "<stdin>", False
        else:
            if os.path.isdir(path):
                print(f"sshcfglint: '{path}' is a directory", file=stderr)
                return 2
            text, check_mode = read_text(path), True
    except OSError as exc:
        print(f"sshcfglint: cannot read '{path}': {exc.strerror}", file=stderr)
        return 2
    if not text.strip():
        print(f"sshcfglint: '{path}' is empty, nothing to check", file=stderr)
        return 0
    findings = [f for f in lint_text(path, text, args.home, base, check_mode)
                if SEVERITY_ORDER[f.severity] >= SEVERITY_ORDER[args.min_severity]]
    if args.json:
        json.dump([f.as_dict() for f in findings], stdout, indent=2)
        stdout.write("\n")
    else:
        for f in findings:
            print(f, file=stdout)
        if not findings:
            print("no problems found", file=stdout)
    bad = any(f.severity == "error" or (args.strict and f.severity == "warning") for f in findings)
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
