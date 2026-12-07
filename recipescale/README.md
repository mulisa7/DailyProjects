# recipescale

## Problem
Scaling a recipe by hand means multiplying things like "1 1/2 cups" by 2.5 and then guessing what 3.75 cups looks like on a measuring cup. Web calculators exist, but they are mostly apps or pages with forms; I found no small command-line tool that works on plain text and prints measurable fractions.

## Solution
`recipescale` reads an ingredient list (file or stdin), multiplies every leading quantity, and prints it back as fractions you can measure (1/4, 1/3, 1/2, 2/3, 3/4, 1/8 steps), not long decimals.

## Features
- Scale by factor (`--factor 2`, `--factor 1/3`) or by servings (`--from 4 --to 10`)
- Reads mixed numbers (`1 1/2`), decimals, unicode fractions (`½`, `1½`) and ranges (`2-3`, `1 to 2`)
- Leaves headings, lines without a leading number, and lines marked "to taste", "as needed", "optional", "for serving", "for garnish" or "for greasing" unchanged
- `--normalise`: 3 tsp becomes 1 tbsp, 4 tbsp becomes 1/4 cup, and "cup"/"cups" is pluralised
- `--metric`: converts tsp, tbsp and cup amounts to ml (or l) using 1 tsp = 4.93 ml
- Exit code 0 on success, 2 on bad input

## Install and use
Needs Python 3.8+ and nothing else.

```
python3 recipescale.py recipe.txt --from 4 --to 10
cat recipe.txt | python3 recipescale.py --factor 1/2 --normalise
python3 recipescale.py recipe.txt --factor 2 --metric
```

Example:

```
$ printf '1 1/2 cups flour\n½ tsp salt\n2-3 tbsp sugar\n' | python3 recipescale.py --from 4 --to 10 --normalise
3 3/4 cups flour
1 1/4 tsp salt
5 to 7 1/2 tbsp sugar
```

## Configuration
None. No environment variables.

## Structure
```
recipescale/
  recipescale.py          code and CLI
  tests/test_recipescale.py
```

## Tests
```
cd recipescale
python3 -m unittest discover -s tests
```

## Limitations
- Only quantities at the start of a line are scaled; "a 14 oz can" or "juice of 2 lemons" are not.
- Scaling is linear. Salt, spices, yeast and baking powder often should not scale linearly; the tool does not know that.
- Unit conversion covers only tsp, tbsp and cup (US volumes). No weight conversion, no cups-to-grams.
- `--normalise` does not touch ranges (`2-3 tbsp` stays in tbsp); `--metric` does convert them.
- Results are rounded to the nearest common fraction within about 1/40, so very small amounts can read as a decimal.
- Tested only through the unit tests and a few manual runs on invented recipes; not tried with real recipe files in other languages or with Windows line endings beyond what Python's `splitlines` handles.

## Future improvements
- Weight conversions for common ingredients
- A list of ingredients that should scale sub-linearly
- Scaling quantities in the middle of a line
