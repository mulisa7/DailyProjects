# bookmerge

Merges bookmark exports from several browsers into one file and removes duplicate URLs.

## Problem

People who use more than one browser (or have changed browsers over the years) end up with several bookmark exports that overlap. Importing them all just stacks the duplicates, and the same page shows up as `http://www.site.com/x/`, `https://site.com/x?utm_source=feed` and so on. Cleaning that by hand is tedious.

## Solution

A small Node CLI reads the standard Netscape bookmark HTML files that Chrome, Firefox, Edge, Brave and Safari export, compares URLs after normalising them, and writes a single importable HTML file. It has no dependencies.

## Features

- Reads any number of exports and keeps their folder structure.
- Two bookmarks count as the same page when they match after: lower-casing the host, dropping `www.`, treating http and https as equal, removing a trailing slash and default ports, sorting query parameters, removing tracking parameters (`utm_*`, `fbclid`, `gclid`, `msclkid` and a few more) and dropping the `#fragment`.
- First occurrence wins for title and folder; the earliest add date is kept.
- `--report` shows what would be merged without writing anything.
- Refuses to overwrite an existing output file unless `--force` is given.

## Install and use

Requires Node 18 or newer.

```
cd bookmerge
node src/cli.js chrome.html firefox.html -o merged.html
node src/cli.js chrome.html firefox.html --report
```

Options: `-o/--output FILE`, `--report`, `--keep-www`, `--keep-scheme`, `--keep-fragment`, `-f/--force`, `-h/--help`. Exit codes: 0 ok, 1 bad input or file error, 2 bad usage. Try it on the files in `samples/`.

## Configuration

None. No environment variables.

## Structure

```
src/parse.js      Netscape HTML parser
src/normalize.js  URL comparison key
src/merge.js      dedupe and folder tree
src/write.js      HTML output
src/cli.js        argument handling
test/             node:test tests
samples/          invented example exports
```

## Tests

```
npm test
```

Covers parsing (entities, quotes, missing href), invalid and empty input, normalisation options, merging across files, output round trip, and CLI errors and exit codes.

## Limitations

- Only tested against the two small invented files in `samples/`, written in the Chrome and Firefox style. I have not tried real exports from Safari, Edge or Brave, and a large real export may reveal parser gaps.
- The parser is regex based, not a full HTML parser. Unusual markup may be misread.
- Bookmarklets (`javascript:`), `place:` queries and unparseable URLs are skipped and not written to the output.
- The output keeps the original URL of the first occurrence, tracking parameters included; normalisation is only used for comparison.
- Non-ASCII file encodings other than UTF-8 are not handled. Folder order is links first, then folders; original ordering is not preserved.
- Firefox-specific attributes (tags, icons, last-modified) are dropped.

## Future improvements

- Optionally strip tracking parameters from the saved URLs.
- Check for dead links.
- Preserve original ordering and extra attributes.
