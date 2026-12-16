"""chartsvg: turn a CSV file into a standalone SVG line or bar chart.

Standard library only. The pure functions (nice_ticks, parse_table,
render_svg) are importable and tested without touching the file system.
"""
import argparse
import csv
import io
import math
import sys
from xml.sax.saxutils import escape

PALETTE = ["#2f6db5", "#d9822b", "#3a9a5b", "#b8433f", "#7a5cb0", "#8a8a2a"]


class ChartError(Exception):
    """Raised for bad input that the user can fix."""


def nice_number(x, round_it):
    exp = math.floor(math.log10(x))
    f = x / (10 ** exp)
    if round_it:
        nf = 1 if f < 1.5 else 2 if f < 3 else 5 if f < 7 else 10
    else:
        nf = 1 if f <= 1 else 2 if f <= 2 else 5 if f <= 5 else 10
    return nf * (10 ** exp)


def nice_ticks(lo, hi, target=5):
    """Return (ticks, step) covering lo..hi with round numbers."""
    if lo > hi:
        lo, hi = hi, lo
    if lo == hi:
        pad = abs(lo) * 0.1 or 1.0
        lo, hi = lo - pad, hi + pad
    rng = nice_number(hi - lo, False)
    step = nice_number(rng / max(target - 1, 1), True)
    start = math.floor(lo / step + 1e-9) * step
    end = math.ceil(hi / step - 1e-9) * step
    n = int(round((end - start) / step))
    ticks = [round(start + i * step, 10) for i in range(n + 1)]
    return ticks, step


def fmt_num(v, step=None):
    if step and step >= 1:
        return f"{v:.0f}"
    if step:
        decimals = min(max(-int(math.floor(math.log10(step))), 0), 8)
        return f"{v:.{decimals}f}"
    return f"{v:g}"


def parse_number(text):
    t = text.strip().replace(",", "") if text else ""
    if t == "":
        return None
    try:
        v = float(t)
    except ValueError:
        raise ValueError(text)
    if math.isnan(v) or math.isinf(v):
        raise ValueError(text)
    return v


def parse_table(text, delimiter=",", columns=None):
    """Return (labels, series) where series is [(name, [float|None])]."""
    if not text.strip():
        raise ChartError("input is empty")
    rows = [r for r in csv.reader(io.StringIO(text), delimiter=delimiter)
            if any(c.strip() for c in r)]
    if len(rows) < 2:
        raise ChartError("need a header row and at least one data row")
    header = [h.strip() for h in rows[0]]
    if len(header) < 2:
        raise ChartError("need at least two columns (labels and one value column); "
                         "check the delimiter")
    body = rows[1:]
    if columns:
        idx = []
        for name in columns:
            if name not in header[1:]:
                raise ChartError(f"column '{name}' not found; available: "
                                 + ", ".join(header[1:]))
            idx.append(header.index(name))
    else:
        idx = list(range(1, len(header)))
    labels = [r[0].strip() if r else "" for r in body]
    series = []
    for i in idx:
        vals = []
        for lineno, r in enumerate(body, start=2):
            cell = r[i] if i < len(r) else ""
            try:
                vals.append(parse_number(cell))
            except ValueError:
                raise ChartError(f"row {lineno}, column '{header[i]}': "
                                 f"'{cell.strip()}' is not a number")
        if all(v is None for v in vals):
            if columns:
                raise ChartError(f"column '{header[i]}' has no numeric values")
            continue  # silently skip text-only columns when auto-selecting
        series.append((header[i], vals))
    if not series:
        raise ChartError("no numeric columns found")
    return labels, series


def render_svg(labels, series, kind="line", title="", width=800, height=450,
               zero_baseline=None):
    if kind not in ("line", "bar"):
        raise ChartError(f"unknown chart kind '{kind}'")
    if width < 200 or height < 150:
        raise ChartError("width must be >= 200 and height >= 150")
    if zero_baseline is None:
        zero_baseline = kind == "bar"
    vals = [v for _, s in series for v in s if v is not None]
    if not vals:
        raise ChartError("no data to draw")
    lo, hi = min(vals), max(vals)
    if zero_baseline:
        lo, hi = min(lo, 0), max(hi, 0)
    ticks, step = nice_ticks(lo, hi)
    ymin, ymax = ticks[0], ticks[-1]
    legend_h = 22 if len(series) > 1 else 0
    top = 40 if title else 16
    top += legend_h
    left = 20 + 8 * max(len(fmt_num(t, step)) for t in ticks)
    right, bottom = 16, 50
    pw, ph = width - left - right, height - top - bottom
    if pw < 50 or ph < 50:
        raise ChartError("chart too small for its labels")
    n = len(labels)

    def y(v):
        return top + ph - (v - ymin) / (ymax - ymin) * ph

    def x_line(i):
        return left + (pw / 2 if n == 1 else i * pw / (n - 1))

    out = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" '
           f'viewBox="0 0 {width} {height}" font-family="sans-serif" font-size="12">',
           f'<rect width="{width}" height="{height}" fill="#ffffff"/>']
    if title:
        out.append(f'<text x="{width/2:.1f}" y="24" text-anchor="middle" '
                   f'font-size="16" font-weight="bold" fill="#222">{escape(title)}</text>')
    if legend_h:
        lx = left
        for k, (name, _) in enumerate(series):
            c = PALETTE[k % len(PALETTE)]
            out.append(f'<rect x="{lx}" y="{top-legend_h+2}" width="12" height="12" fill="{c}"/>')
            out.append(f'<text x="{lx+16}" y="{top-legend_h+12}" fill="#333">{escape(name)}</text>')
            lx += 24 + 7 * len(name)
    for t in ticks:
        ty = y(t)
        out.append(f'<line x1="{left}" y1="{ty:.1f}" x2="{left+pw}" y2="{ty:.1f}" stroke="#ddd"/>')
        out.append(f'<text x="{left-6}" y="{ty+4:.1f}" text-anchor="end" fill="#555">'
                   f'{escape(fmt_num(t, step))}</text>')
    out.append(f'<line x1="{left}" y1="{top}" x2="{left}" y2="{top+ph}" stroke="#888"/>')
    out.append(f'<line x1="{left}" y1="{top+ph}" x2="{left+pw}" y2="{top+ph}" stroke="#888"/>')
    skip = max(1, math.ceil(n / max(pw // 60, 1)))
    if kind == "line":
        centers = [x_line(i) for i in range(n)]
    else:
        slot = pw / n
        centers = [left + slot * (i + 0.5) for i in range(n)]
    for i, lab in enumerate(labels):
        if i % skip == 0:
            out.append(f'<text x="{centers[i]:.1f}" y="{top+ph+18}" text-anchor="middle" '
                       f'fill="#555">{escape(lab)}</text>')
    if kind == "line":
        for k, (name, s) in enumerate(series):
            c = PALETTE[k % len(PALETTE)]
            run = []
            runs = []
            for i, v in enumerate(s):
                if v is None:
                    if run:
                        runs.append(run)
                    run = []
                else:
                    run.append((x_line(i), y(v)))
            if run:
                runs.append(run)
            for r in runs:
                if len(r) > 1:
                    pts = " ".join(f"{px:.1f},{py:.1f}" for px, py in r)
                    out.append(f'<polyline points="{pts}" fill="none" stroke="{c}" stroke-width="2"/>')
                for px, py in r:
                    out.append(f'<circle cx="{px:.1f}" cy="{py:.1f}" r="3" fill="{c}"/>')
    else:
        m = len(series)
        slot = pw / n
        bw = slot * 0.8 / m
        zero_y = y(0)
        for k, (name, s) in enumerate(series):
            c = PALETTE[k % len(PALETTE)]
            for i, v in enumerate(s):
                if v is None:
                    continue
                bx = left + slot * i + slot * 0.1 + bw * k
                by = min(y(v), zero_y)
                bh = abs(y(v) - zero_y)
                out.append(f'<rect x="{bx:.1f}" y="{by:.1f}" width="{bw:.1f}" '
                           f'height="{bh:.1f}" fill="{c}"><title>{escape(name)}, '
                           f'{escape(labels[i])}: {v:g}</title></rect>')
    out.append("</svg>")
    return "\n".join(out) + "\n"


def build_parser():
    p = argparse.ArgumentParser(prog="chartsvg",
                                description="Turn a CSV into a standalone SVG chart. "
                                "First column is the label, other columns are series.")
    p.add_argument("input", nargs="?", default="-", help="CSV file, or - for stdin")
    p.add_argument("-o", "--output", help="write SVG here (default: stdout)")
    p.add_argument("-k", "--kind", choices=["line", "bar"], default="line")
    p.add_argument("-t", "--title", default="")
    p.add_argument("-c", "--column", action="append", dest="columns",
                   help="series column to plot (repeatable; default: all numeric)")
    p.add_argument("-d", "--delimiter", default=",", help="field delimiter (default ,)")
    p.add_argument("--width", type=int, default=800)
    p.add_argument("--height", type=int, default=450)
    p.add_argument("--zero", action="store_true", help="force the y axis to include 0")
    return p


def run(argv, stdin, stdout, stderr):
    try:
        args = build_parser().parse_args(argv)
    except SystemExit as e:
        return 0 if e.code in (0, None) else 2
    if len(args.delimiter) != 1:
        stderr.write("chartsvg: delimiter must be a single character (use $'\\t' for tab)\n")
        return 2
    try:
        if args.input == "-":
            text = stdin.read()
        else:
            with open(args.input, encoding="utf-8-sig", newline="") as f:
                text = f.read()
        text = text.lstrip("﻿")
        labels, series = parse_table(text, args.delimiter, args.columns)
        svg = render_svg(labels, series, args.kind, args.title, args.width,
                         args.height, True if args.zero else None)
        if args.output:
            with open(args.output, "w", encoding="utf-8") as f:
                f.write(svg)
        else:
            stdout.write(svg)
    except ChartError as e:
        stderr.write(f"chartsvg: {e}\n")
        return 1
    except UnicodeDecodeError:
        stderr.write("chartsvg: input is not valid UTF-8\n")
        return 1
    except OSError as e:
        stderr.write(f"chartsvg: {e.strerror or e}: {getattr(e, 'filename', '')}\n")
        return 1
    return 0


def main():
    sys.exit(run(sys.argv[1:], sys.stdin, sys.stdout, sys.stderr))


if __name__ == "__main__":
    main()
