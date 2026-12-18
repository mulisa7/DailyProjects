#!/usr/bin/env node
'use strict';

const fs = require('node:fs');
const { scan } = require('./scan');

const HELP = `longnames - find file names that will break when copied to Windows, zipped or synced

Usage: longnames <folder> [options]

Options:
  --dest <path>      folder the tree will be copied into; its length is added to every path
  --max-path <n>     path length limit, counting the terminating NUL (default 260)
  --json             print findings as JSON
  -h, --help         show this help

Exit codes: 0 nothing found, 1 problems found, 2 bad usage or unreadable folder.
`;

function parseArgs(argv) {
  const o = { json: false, maxPath: 260, dest: '', folder: null, help: false };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '-h' || a === '--help') o.help = true;
    else if (a === '--json') o.json = true;
    else if (a === '--dest' || a === '--max-path') {
      const v = argv[++i];
      if (v === undefined) throw new Error(`${a} needs a value`);
      if (a === '--dest') o.dest = v;
      else {
        if (!/^\d+$/.test(v) || Number(v) < 2) throw new Error('--max-path must be a whole number of at least 2');
        o.maxPath = Number(v);
      }
    } else if (a.startsWith('-')) throw new Error(`unknown option ${a}`);
    else if (o.folder === null) o.folder = a;
    else throw new Error('only one folder can be given');
  }
  return o;
}

function main(argv, out = process.stdout, err = process.stderr) {
  let o;
  try {
    o = parseArgs(argv);
  } catch (e) {
    err.write(`longnames: ${e.message}\n`);
    return 2;
  }
  if (o.help) { out.write(HELP); return 0; }
  if (!o.folder) { err.write(HELP); return 2; }
  let st;
  try { st = fs.statSync(o.folder); } catch { err.write(`longnames: cannot read ${o.folder}\n`); return 2; }
  if (!st.isDirectory()) { err.write(`longnames: ${o.folder} is not a folder\n`); return 2; }

  const res = scan(o.folder, { maxPath: o.maxPath, dest: o.dest });
  if (o.json) {
    out.write(JSON.stringify(res, null, 2) + '\n');
  } else {
    for (const f of res.findings) out.write(`${f.rule.padEnd(22)} ${f.path}\n    ${f.message}\n`);
    for (const s of res.skipped) out.write(`skipped (${s.reason}): ${s.path}\n`);
    out.write(res.count === 0 ? 'Folder is empty, nothing to check.\n'
      : `${res.count} entries checked, ${res.findings.length} problem(s).\n`);
  }
  return res.findings.length ? 1 : 0;
}

if (require.main === module) process.exitCode = main(process.argv.slice(2));
module.exports = { main, parseArgs };
