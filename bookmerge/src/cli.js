#!/usr/bin/env node
'use strict';
const fs = require('fs');
const path = require('path');
const { parse } = require('./parse');
const { merge } = require('./merge');
const { render } = require('./write');

const USAGE = `Usage: bookmerge <file.html> [more.html ...] [options]

Merges browser bookmark exports and removes duplicate URLs.

Options:
  -o, --output FILE   write merged bookmarks here (default: merged-bookmarks.html)
  --report            print duplicates and skipped entries, write nothing
  --keep-www          treat www.example.com and example.com as different
  --keep-scheme       treat http and https as different
  --keep-fragment     treat page#a and page#b as different
  -f, --force         overwrite the output file if it exists
  -h, --help          show this help

Exit codes: 0 ok, 1 bad input or file error, 2 bad usage.`;

function parseArgs(argv) {
  const o = { files: [], output: 'merged-bookmarks.html', report: false, force: false, norm: {} };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '-h' || a === '--help') o.help = true;
    else if (a === '-o' || a === '--output') {
      if (i + 1 >= argv.length) throw new Error(`${a} needs a file name`);
      o.output = argv[++i];
    } else if (a === '--report') o.report = true;
    else if (a === '-f' || a === '--force') o.force = true;
    else if (a === '--keep-www') o.norm.keepWww = true;
    else if (a === '--keep-scheme') o.norm.keepScheme = true;
    else if (a === '--keep-fragment') o.norm.keepFragment = true;
    else if (a.startsWith('-') && a !== '-') throw new Error(`unknown option ${a}`);
    else o.files.push(a);
  }
  return o;
}

function main(argv, io = { out: s => process.stdout.write(s + '\n'), err: s => process.stderr.write(s + '\n') }) {
  let o;
  try { o = parseArgs(argv); } catch (e) { io.err(`bookmerge: ${e.message}\n\n${USAGE}`); return 2; }
  if (o.help) { io.out(USAGE); return 0; }
  if (o.files.length === 0) { io.err(`bookmerge: no input files\n\n${USAGE}`); return 2; }

  const sources = [];
  for (const f of o.files) {
    let text;
    try { text = fs.readFileSync(f, 'utf8'); } catch (e) { io.err(`bookmerge: cannot read ${f}: ${e.code || e.message}`); return 1; }
    try { sources.push({ name: path.basename(f), tree: parse(text) }); } catch (e) { io.err(`bookmerge: ${f}: ${e.message}`); return 1; }
  }
  const { entries, stats, skipped } = merge(sources, o.norm);
  if (stats.total === 0) { io.err('bookmerge: the input files contain no bookmarks'); return 1; }

  for (const [n, c] of Object.entries(stats.perSource)) io.out(`${n}: ${c} bookmarks`);
  io.out(`total ${stats.total}, unique ${stats.unique}, duplicates removed ${stats.duplicates}, skipped ${stats.invalid}`);

  if (o.report) {
    for (const e of entries.filter(e => e.dupes > 0)) io.out(`dup x${e.dupes + 1}: ${e.url}  (${e.sources.join(', ')})`);
    for (const s of skipped) io.out(`skipped: ${s.url}  (${s.source}: ${s.reason})`);
    return 0;
  }
  if (fs.existsSync(o.output) && !o.force) { io.err(`bookmerge: ${o.output} exists; use --force to overwrite`); return 1; }
  try { fs.writeFileSync(o.output, render(entries)); } catch (e) { io.err(`bookmerge: cannot write ${o.output}: ${e.code || e.message}`); return 1; }
  io.out(`wrote ${o.output}`);
  return 0;
}

if (require.main === module) process.exitCode = main(process.argv.slice(2));
module.exports = { main, parseArgs };
