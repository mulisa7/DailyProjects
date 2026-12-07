#!/usr/bin/env python3
"""Scale recipe ingredient lists and print kitchen-friendly fractions."""
import argparse
import re
import sys
from fractions import Fraction

UNICODE_FRACTIONS = {
    "½": "1/2", "⅓": "1/3", "⅔": "2/3", "¼": "1/4", "¾": "3/4",
    "⅛": "1/8", "⅜": "3/8", "⅝": "5/8", "⅞": "7/8",
}
NICE = {
    Fraction(1, 8): "1/8", Fraction(1, 4): "1/4", Fraction(1, 3): "1/3",
    Fraction(3, 8): "3/8", Fraction(1, 2): "1/2", Fraction(5, 8): "5/8",
    Fraction(2, 3): "2/3", Fraction(3, 4): "3/4", Fraction(7, 8): "7/8",
}
# Volume units in teaspoons, used for bumping to a bigger unit and for metric.
TSP = {"tsp": Fraction(1), "tbsp": Fraction(3), "cup": Fraction(48)}
UNIT_ALIASES = {
    "tsp": "tsp", "tsps": "tsp", "teaspoon": "tsp", "teaspoons": "tsp",
    "tbsp": "tbsp", "tbsps": "tbsp", "tablespoon": "tbsp", "tablespoons": "tbsp",
    "cup": "cup", "cups": "cup",
}
NO_SCALE = re.compile(r"\b(to taste|as needed|for serving|for garnish|for greasing|optional)\b", re.I)
NUM = r"(?:\d+\s+\d+/\d+|\d+/\d+|\d+(?:\.\d+)?)"
QTY_RE = re.compile(rf"^(?P<indent>\s*(?:[-*]\s+)?)(?P<a>{NUM})(?:\s*(?:-|–|to)\s*(?P<b>{NUM}))?(?=\s|$)(?P<rest>.*)$")


class RecipeError(ValueError):
    pass


def parse_number(text):
    text = text.strip()
    try:
        if " " in text:
            whole, frac = text.split()
            return int(whole) + Fraction(frac)
        return Fraction(text)
    except (ValueError, ZeroDivisionError):
        raise RecipeError(f"cannot read number: {text!r}")


def format_number(value):
    """Render a Fraction as '1 1/2', '2/3' or a short decimal."""
    if value <= 0:
        return "0"
    whole = int(value)
    rem = value - whole
    if rem == 0:
        return str(whole)
    best = min(NICE, key=lambda f: abs(f - rem))
    if abs(best - rem) <= Fraction(1, 40):
        return f"{whole} {NICE[best]}" if whole else NICE[best]
    if abs(1 - rem) <= Fraction(1, 40):
        return str(whole + 1)
    if abs(rem) <= Fraction(1, 40):
        return str(whole) if whole else f"{float(value):.2f}"
    dec = f"{float(value):.2f}".rstrip("0").rstrip(".")
    return dec


def normalise_unicode(line):
    # '1½' -> '1 1/2', '½' -> '1/2'
    def repl(m):
        pre = m.group(1) or ""
        return (pre + " " if pre else "") + UNICODE_FRACTIONS[m.group(2)]
    return re.sub(r"(\d+)?([" + "".join(UNICODE_FRACTIONS) + "])", repl, line)


def bump_unit(value, unit):
    """Move to a larger unit when the amount is clean (3 tsp -> 1 tbsp)."""
    if unit == "tsp" and value >= 3:
        return value / 3, "tbsp"
    if unit == "tbsp" and value >= 4:
        return value / 16, "cup"
    return value, unit


def to_metric(value, unit):
    ml = value * TSP[unit] * Fraction(493, 100)  # 1 tsp ~ 4.93 ml
    if ml >= 1000:
        return f"{float(ml) / 1000:.2f}".rstrip("0").rstrip(".") + " l"
    step = 5 if ml >= 30 else 1
    return f"{int(round(float(ml) / step) * step)} ml"


def scale_line(line, factor, normalise=False, metric=False):
    line = normalise_unicode(line.rstrip("\n"))
    m = QTY_RE.match(line)
    if not m or NO_SCALE.search(line):
        return line
    a = parse_number(m.group("a")) * factor
    b = parse_number(m.group("b")) * factor if m.group("b") else None
    rest = m.group("rest")
    um = re.match(r"\s+(\w+)\b(.*)$", rest)
    unit = UNIT_ALIASES.get(um.group(1).lower()) if um else None
    if unit and (normalise or metric):
        if normalise and b is None:
            a, unit = bump_unit(a, unit)
            # bump again so 12 tsp ends as 1/4 cup
            a, unit = bump_unit(a, unit)
        if metric:
            amount = to_metric(a, unit)
            if b is not None:
                amount = f"{to_metric(a, unit).rsplit(' ', 1)[0]}-{to_metric(b, unit)}"
            return f"{m.group('indent')}{amount}{um.group(2)}"
        label = unit if unit == "tsp" or unit == "tbsp" else ("cup" if a <= 1 else "cups")
        rest = f" {label}{um.group(2)}"
    elif unit == "cup":
        top = b if b is not None else a
        rest = f" {'cup' if top <= 1 else 'cups'}{um.group(2)}"
    if b is None:
        qty = format_number(a)
    else:
        fa, fb = format_number(a), format_number(b)
        qty = f"{fa} to {fb}" if " " in fa + fb else f"{fa}-{fb}"
    return f"{m.group('indent')}{qty}{rest}"


def compute_factor(args):
    if args.factor is not None:
        if args.to or args.orig:
            raise RecipeError("use either --factor or --from/--to, not both")
        f = parse_number(args.factor)
    else:
        if not (args.orig and args.to):
            raise RecipeError("give --factor, or both --from and --to servings")
        f = Fraction(args.to) / Fraction(args.orig) if args.orig else None
    if f <= 0:
        raise RecipeError("scale factor must be greater than zero")
    return f


def scale_recipe(text, factor, normalise=False, metric=False):
    lines = text.splitlines()
    if not any(l.strip() for l in lines):
        raise RecipeError("recipe is empty")
    return "\n".join(scale_line(l, factor, normalise, metric) for l in lines)


def positive_int(s):
    try:
        v = int(s)
    except ValueError:
        raise argparse.ArgumentTypeError(f"not a whole number: {s!r}")
    if v <= 0:
        raise argparse.ArgumentTypeError("servings must be greater than zero")
    return v


def main(argv=None):
    p = argparse.ArgumentParser(description="Scale a recipe ingredient list.")
    p.add_argument("file", nargs="?", help="recipe text file (default: stdin)")
    p.add_argument("--factor", help="multiplier, e.g. 2, 0.5 or 1/3")
    p.add_argument("--from", dest="orig", type=positive_int, help="original servings")
    p.add_argument("--to", type=positive_int, help="wanted servings")
    p.add_argument("--normalise", action="store_true", help="3 tsp -> 1 tbsp, 4 tbsp -> 1/4 cup")
    p.add_argument("--metric", action="store_true", help="convert tsp/tbsp/cup amounts to ml")
    args = p.parse_args(argv)
    try:
        factor = compute_factor(args)
        if args.file:
            try:
                with open(args.file, encoding="utf-8") as fh:
                    text = fh.read()
            except (OSError, UnicodeDecodeError) as e:
                raise RecipeError(f"cannot read {args.file}: {e}")
        else:
            text = sys.stdin.read()
        print(scale_recipe(text, factor, args.normalise, args.metric))
    except RecipeError as e:
        print(f"recipescale: {e}", file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
