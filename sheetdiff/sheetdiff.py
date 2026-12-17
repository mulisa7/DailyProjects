#!/usr/bin/env python3
"""Compare two spreadsheets (CSV, TSV or XLSX) row by row using key columns."""

import argparse
import csv
import io
import json
import re
import sys
import zipfile
import xml.etree.ElementTree as ET

NS = {
    "m": "http://schemas.openxmlformats.org/spreadsheetml/2006/main",
    "r": "http://schemas.openxmlformats.org/officeDocument/2006/relationships",
    "pr": "http://schemas.openxmlformats.org/package/2006/relationships",
}


class SheetError(Exception):
    """A problem with an input file or an option; message is shown to the user."""


# ---------------------------------------------------------------- reading

def _decode(raw, path):
    for enc in ("utf-8-sig", "cp1252"):
        try:
            return raw.decode(enc)
        except UnicodeDecodeError:
            continue
    raise SheetError("%s: cannot decode text" % path)


def read_delimited(path, delimiter=None):
    try:
        with open(path, "rb") as fh:
            raw = fh.read()
    except OSError as exc:
        raise SheetError("cannot read %s: %s" % (path, exc.strerror or exc))
    if b"\x00" in raw[:2048]:
        raise SheetError("%s looks like a binary file, not CSV" % path)
    text = _decode(raw, path)
    if delimiter is None:
        delimiter = "\t" if path.lower().endswith(".tsv") else sniff_delimiter(text)
    rows = list(csv.reader(io.StringIO(text, newline=""), delimiter=delimiter))
    return [r for r in rows if any(c.strip() for c in r)]


def sniff_delimiter(text):
    lines = [l for l in text.splitlines()[:20] if l.strip()]
    best, best_score = ",", 0
    for d in (",", ";", "\t", "|"):
        counts = [l.count(d) for l in lines]
        if counts and counts[0] > 0 and len(set(counts)) == 1 and counts[0] > best_score:
            best, best_score = d, counts[0]
    return best


def _col_index(ref):
    letters = re.match(r"([A-Za-z]+)", ref)
    if not letters:
        raise SheetError("bad cell reference %r" % ref)
    n = 0
    for ch in letters.group(1).upper():
        n = n * 26 + (ord(ch) - 64)
    return n - 1


def _text_of(si):
    return "".join(t.text or "" for t in si.iter("{%s}t" % NS["m"]))


def read_xlsx(path, sheet=None):
    try:
        zf = zipfile.ZipFile(path)
    except (zipfile.BadZipFile, OSError) as exc:
        raise SheetError("cannot open %s as xlsx: %s" % (path, exc))
    with zf:
        names = set(zf.namelist())
        if "xl/workbook.xml" not in names:
            raise SheetError("%s is not an xlsx workbook" % path)
        wb = ET.fromstring(zf.read("xl/workbook.xml"))
        rels = {}
        if "xl/_rels/workbook.xml.rels" in names:
            for rel in ET.fromstring(zf.read("xl/_rels/workbook.xml.rels")):
                rels[rel.get("Id")] = rel.get("Target")
        sheets = []
        for s in wb.iter("{%s}sheet" % NS["m"]):
            rid = s.get("{%s}id" % NS["r"])
            target = rels.get(rid, "")
            target = target.lstrip("/")
            if not target.startswith("xl/"):
                target = "xl/" + target
            sheets.append((s.get("name"), target))
        if not sheets:
            raise SheetError("%s has no sheets" % path)
        if sheet is None:
            chosen = sheets[0]
        else:
            matches = [s for s in sheets if s[0] == sheet]
            if not matches and sheet.isdigit() and 1 <= int(sheet) <= len(sheets):
                matches = [sheets[int(sheet) - 1]]
            if not matches:
                raise SheetError("%s has no sheet %r (sheets: %s)" % (
                    path, sheet, ", ".join(s[0] for s in sheets)))
            chosen = matches[0]
        if chosen[1] not in names:
            raise SheetError("%s: sheet data %s is missing" % (path, chosen[1]))
        shared = []
        if "xl/sharedStrings.xml" in names:
            root = ET.fromstring(zf.read("xl/sharedStrings.xml"))
            shared = [_text_of(si) for si in root.iter("{%s}si" % NS["m"])]
        data = ET.fromstring(zf.read(chosen[1]))
    rows = []
    for row in data.iter("{%s}row" % NS["m"]):
        cells = {}
        for pos, c in enumerate(row.iter("{%s}c" % NS["m"])):
            idx = _col_index(c.get("r")) if c.get("r") else pos
            kind = c.get("t")
            v = c.find("m:v", NS)
            if kind == "inlineStr":
                val = _text_of(c)
            elif v is None or v.text is None:
                val = ""
            elif kind == "s":
                try:
                    val = shared[int(v.text)]
                except (ValueError, IndexError):
                    raise SheetError("%s: bad shared string index %s" % (path, v.text))
            elif kind == "b":
                val = "TRUE" if v.text == "1" else "FALSE"
            else:
                val = v.text
            cells[idx] = val
        if cells:
            width = max(cells) + 1
            rows.append([cells.get(i, "") for i in range(width)])
    return [r for r in rows if any(c.strip() for c in r)]


def read_table(path, sheet=None, delimiter=None):
    if path.lower().endswith((".xlsx", ".xlsm")):
        return read_xlsx(path, sheet)
    if path.lower().endswith(".xls"):
        raise SheetError("%s: old .xls files are not supported; save as .xlsx or .csv" % path)
    return read_delimited(path, delimiter)


# ---------------------------------------------------------------- comparing

def norm_header(h):
    return h.strip()


def norm_value(v, opts):
    if opts.get("trim", True):
        v = v.strip()
    if opts.get("ignore_case"):
        v = v.lower()
    if opts.get("collapse_space"):
        v = re.sub(r"\s+", " ", v)
    return v


def same_value(a, b, opts):
    a, b = norm_value(a, opts), norm_value(b, opts)
    if a == b:
        return True
    try:
        return float(a.replace(",", "")) == float(b.replace(",", "")) if a and b else False
    except ValueError:
        return False


def resolve_columns(spec, header, label):
    out = []
    lowered = {h.lower(): i for i, h in enumerate(header)}
    for part in spec:
        part = part.strip()
        if part in header:
            out.append(header.index(part))
        elif part.lower() in lowered:
            out.append(lowered[part.lower()])
        elif part.isdigit() and 1 <= int(part) <= len(header):
            out.append(int(part) - 1)
        else:
            raise SheetError("column %r not found in %s (columns: %s)" % (
                part, label, ", ".join(header)))
    return out


def index_rows(rows, header, key_idx, opts, label):
    """Return (ordered dict key -> row, list of duplicate-key notes)."""
    table, dups = {}, []
    for n, row in enumerate(rows, start=2):
        row = row + [""] * (len(header) - len(row))
        key = tuple(norm_value(row[i], opts) for i in key_idx)
        if not any(key):
            dups.append("%s row %d has an empty key; skipped" % (label, n))
            continue
        if key in table:
            dups.append("%s row %d repeats key %s (first seen row %d); keeping the first" % (
                label, n, "/".join(key), table[key][0]))
            continue
        table[key] = (n, row)
    return table, dups


def compare(rows_a, rows_b, key, opts=None, ignore=()):
    opts = opts or {}
    if not rows_a:
        raise SheetError("first file has no data")
    if not rows_b:
        raise SheetError("second file has no data")
    head_a = [norm_header(h) for h in rows_a[0]]
    head_b = [norm_header(h) for h in rows_b[0]]
    key_a = resolve_columns(key, head_a, "first file")
    key_b = resolve_columns(key, head_b, "second file")
    ignored = {h.lower() for h in ignore}
    shared = [h for h in head_a if h in head_b and h.lower() not in ignored]
    key_names = {head_a[i] for i in key_a}
    only_a = [h for h in head_a if h not in head_b]
    only_b = [h for h in head_b if h not in head_a]
    ta, notes_a = index_rows(rows_a[1:], head_a, key_a, opts, "first file")
    tb, notes_b = index_rows(rows_b[1:], head_b, key_b, opts, "second file")
    removed = [{"key": list(k), "row": ta[k][0]} for k in ta if k not in tb]
    added = [{"key": list(k), "row": tb[k][0]} for k in tb if k not in ta]
    changed, unchanged = [], 0
    for k, (ra, row_a) in ta.items():
        if k not in tb:
            continue
        rb, row_b = tb[k]
        diffs = []
        for h in shared:
            if h in key_names:
                continue
            va, vb = row_a[head_a.index(h)], row_b[head_b.index(h)]
            if not same_value(va, vb, opts):
                diffs.append({"column": h, "old": va, "new": vb})
        if diffs:
            changed.append({"key": list(k), "rows": [ra, rb], "cells": diffs})
        else:
            unchanged += 1
    return {
        "columns_only_in_first": only_a,
        "columns_only_in_second": only_b,
        "removed": removed,
        "added": added,
        "changed": changed,
        "unchanged": unchanged,
        "notes": notes_a + notes_b,
    }


def has_differences(res):
    return bool(res["removed"] or res["added"] or res["changed"]
                or res["columns_only_in_first"] or res["columns_only_in_second"])


# ---------------------------------------------------------------- output

def fmt_key(k):
    return "/".join(k)


def render_text(res, name_a, name_b, limit=None):
    out = []
    if res["columns_only_in_first"]:
        out.append("columns only in %s: %s" % (name_a, ", ".join(res["columns_only_in_first"])))
    if res["columns_only_in_second"]:
        out.append("columns only in %s: %s" % (name_b, ", ".join(res["columns_only_in_second"])))
    for title, items in (("removed", res["removed"]), ("added", res["added"])):
        for it in _limited(items, limit, out, title):
            out.append("%-8s %s (row %d)" % (title, fmt_key(it["key"]), it["row"]))
    for it in _limited(res["changed"], limit, out, "changed"):
        out.append("changed  %s (rows %d / %d)" % (fmt_key(it["key"]), *it["rows"]))
        for c in it["cells"]:
            out.append("           %s: %r -> %r" % (c["column"], c["old"], c["new"]))
    for n in res["notes"]:
        out.append("note: " + n)
    out.append("%d removed, %d added, %d changed, %d unchanged" % (
        len(res["removed"]), len(res["added"]), len(res["changed"]), res["unchanged"]))
    return "\n".join(out)


def _limited(items, limit, out, title):
    if limit is not None and len(items) > limit:
        out.append("(%s: showing first %d of %d)" % (title, limit, len(items)))
        return items[:limit]
    return items


# ---------------------------------------------------------------- cli

def build_parser():
    p = argparse.ArgumentParser(
        prog="sheetdiff",
        description="Compare two CSV/TSV/XLSX files by key column and list added, removed and changed rows.")
    p.add_argument("first")
    p.add_argument("second")
    p.add_argument("-k", "--key", required=True,
                   help="key column name(s) or 1-based numbers, comma separated")
    p.add_argument("--sheet", help="sheet name or number for xlsx files (both files)")
    p.add_argument("--delimiter", help="force a CSV delimiter, e.g. ';'")
    p.add_argument("--ignore-case", action="store_true", help="compare text case-insensitively")
    p.add_argument("--collapse-space", action="store_true", help="treat runs of whitespace as one space")
    p.add_argument("--ignore-columns", default="", help="comma separated columns to skip")
    p.add_argument("--limit", type=int, help="show at most N rows per section")
    p.add_argument("--json", action="store_true", help="print the result as JSON")
    return p


def main(argv=None, out=None, err=None):
    out = out or sys.stdout
    err = err or sys.stderr
    try:
        args = build_parser().parse_args(argv)
    except SystemExit as exc:
        return 2 if exc.code else 0
    try:
        if args.limit is not None and args.limit < 1:
            raise SheetError("--limit must be 1 or more")
        key = [k for k in args.key.split(",") if k.strip()]
        if not key:
            raise SheetError("--key needs at least one column")
        rows_a = read_table(args.first, args.sheet, args.delimiter)
        rows_b = read_table(args.second, args.sheet, args.delimiter)
        opts = {"trim": True, "ignore_case": args.ignore_case,
                "collapse_space": args.collapse_space}
        ignore = [c for c in args.ignore_columns.split(",") if c.strip()]
        res = compare(rows_a, rows_b, key, opts, ignore)
    except SheetError as exc:
        print("sheetdiff: %s" % exc, file=err)
        return 2
    if args.json:
        print(json.dumps(res, indent=2), file=out)
    else:
        print(render_text(res, args.first, args.second, args.limit), file=out)
    return 1 if has_differences(res) else 0


if __name__ == "__main__":
    sys.exit(main())
