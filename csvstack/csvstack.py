#!/usr/bin/env python3
"""csvstack: stack CSV files whose columns are in different orders or partly different."""
import argparse
import csv
import io
import os
import sys

EXIT_OK = 0
EXIT_WARN = 1   # output written, but some rows or files needed attention
EXIT_ERROR = 2  # nothing written


class StackError(Exception):
    pass


def norm(name, loose):
    name = name.strip()
    return name.lower() if loose else name


def decode(raw, path):
    if raw.startswith(b"\xef\xbb\xbf"):
        raw = raw[3:]
    try:
        return raw.decode("utf-8")
    except UnicodeDecodeError:
        pass
    try:
        return raw.decode("cp1252")
    except UnicodeDecodeError:
        raise StackError("%s: cannot decode as UTF-8 or Windows-1252" % path)


def detect_delimiter(text):
    first = ""
    for line in text.splitlines():
        if line.strip():
            first = line
            break
    counts = {d: first.count(d) for d in [",", ";", "\t", "|"]}
    best = max(counts, key=counts.get)
    return best if counts[best] > 0 else ","


def read_table(path, delimiter=None):
    """Return (header, rows, delimiter, warnings) for one file."""
    try:
        with open(path, "rb") as fh:
            raw = fh.read()
    except OSError as e:
        raise StackError("%s: %s" % (path, e.strerror or e))
    text = decode(raw, path)
    if not text.strip():
        raise StackError("%s: file is empty" % path)
    delim = delimiter or detect_delimiter(text)
    try:
        records = [r for r in csv.reader(io.StringIO(text, newline=""), delimiter=delim, strict=True)]
    except csv.Error as e:
        raise StackError("%s: malformed CSV (%s)" % (path, e))
    records = [r for r in records if any(c.strip() for c in r)]
    if not records:
        raise StackError("%s: file has no header row" % path)
    header = [h.strip() for h in records[0]]
    if any(h == "" for h in header):
        raise StackError("%s: header has an empty column name" % path)
    return header, records[1:], delim


def stack(paths, loose=False, strict=False, source_col=None, delimiter=None):
    """Combine files. Returns (columns, rows, notes)."""
    if not paths:
        raise StackError("no input files given")
    columns = []          # output names in first-seen order
    index = {}            # normalised name -> position
    out_rows = []         # list of dicts keyed by normalised name
    notes = []
    for path in paths:
        header, rows, _ = read_table(path, delimiter)
        keys = [norm(h, loose) for h in header]
        if len(set(keys)) != len(keys):
            dup = next(k for k in keys if keys.count(k) > 1)
            raise StackError("%s: duplicate column name %r" % (path, dup))
        if source_col and source_col in header:
            raise StackError("%s: already has a column named %r; choose another --source-name" % (path, source_col))
        if columns:
            new = [h for h, k in zip(header, keys) if k not in index]
            missing = [c for c in columns if norm(c, loose) not in keys]
            if (new or missing) and strict:
                raise StackError("%s: columns differ from the first file (extra: %s; missing: %s)" % (
                    path, ", ".join(new) or "none", ", ".join(missing) or "none"))
            if new:
                notes.append("%s: new columns added: %s" % (path, ", ".join(new)))
            if missing:
                notes.append("%s: columns left empty: %s" % (path, ", ".join(missing)))
        for h, k in zip(header, keys):
            if k not in index:
                index[k] = len(columns)
                columns.append(h)
        for n, row in enumerate(rows, start=2):
            if len(row) != len(header):
                msg = "%s: row %d has %d cells, header has %d" % (path, n, len(row), len(header))
                if strict:
                    raise StackError(msg)
                notes.append(msg + (" (padded)" if len(row) < len(header) else " (extra cells dropped)"))
                row = (row + [""] * len(header))[:len(header)]
            rec = {k: v for k, v in zip(keys, row)}
            if source_col:
                rec["\0source"] = os.path.basename(path)
            out_rows.append(rec)
    keys_out = [norm(c, loose) for c in columns]
    final_cols = list(columns)
    if source_col:
        final_cols.append(source_col)
        keys_out.append("\0source")
    table = [[r.get(k, "") for k in keys_out] for r in out_rows]
    return final_cols, table, notes


def build_parser():
    p = argparse.ArgumentParser(prog="csvstack", description="Stack CSV files, matching columns by name.")
    p.add_argument("files", nargs="*", help="CSV files in the order they should appear")
    p.add_argument("-o", "--output", help="write to this file instead of stdout")
    p.add_argument("-i", "--ignore-case", action="store_true", help="match column names ignoring case")
    p.add_argument("--strict", action="store_true", help="fail if columns differ or a row has the wrong cell count")
    p.add_argument("--source", action="store_true", help="add a column with the originating file name")
    p.add_argument("--source-name", default="source_file", help="name of the source column (default source_file)")
    p.add_argument("-d", "--delimiter", help="input delimiter; detected per file if omitted")
    p.add_argument("--out-delimiter", default=",", help="output delimiter (default comma)")
    return p


def run(argv, stdout=None, stderr=None):
    stdout = stdout or sys.stdout
    stderr = stderr or sys.stderr
    args = build_parser().parse_args(argv)
    for opt in (args.delimiter, args.out_delimiter):
        if opt is not None and len(opt) != 1:
            print("csvstack: delimiters must be a single character", file=stderr)
            return EXIT_ERROR
    try:
        cols, rows, notes = stack(args.files, args.ignore_case, args.strict,
                                  args.source_name if args.source else None, args.delimiter)
    except StackError as e:
        print("csvstack: %s" % e, file=stderr)
        return EXIT_ERROR
    buf = io.StringIO()
    w = csv.writer(buf, delimiter=args.out_delimiter, lineterminator="\n")
    w.writerow(cols)
    w.writerows(rows)
    if args.output:
        if args.output in args.files:
            print("csvstack: refusing to overwrite an input file", file=stderr)
            return EXIT_ERROR
        try:
            with open(args.output, "w", encoding="utf-8", newline="") as fh:
                fh.write(buf.getvalue())
        except OSError as e:
            print("csvstack: cannot write %s: %s" % (args.output, e.strerror), file=stderr)
            return EXIT_ERROR
    else:
        stdout.write(buf.getvalue())
    for n in notes:
        print("note: " + n, file=stderr)
    print("%d files, %d rows, %d columns" % (len(args.files), len(rows), len(cols)), file=stderr)
    return EXIT_WARN if any("row " in n for n in notes) else EXIT_OK


def main():
    sys.exit(run(sys.argv[1:]))


if __name__ == "__main__":
    main()
