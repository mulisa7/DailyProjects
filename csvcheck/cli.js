#!/usr/bin/env node
'use strict';

const fs = require('fs');
const { check } = require('./lib');

const USAGE = `usage: csvcheck [options] FILE...
       csvcheck [options] -        (read standard input)

options:
  -d, --delimiter CHAR   comma, semicolon, tab, pipe, or one character (default: detect)
  -n, --max-issues N     stop listing after N issues per file (default 50, 0 = all)
  -w, --no-warnings      only report errors
      --json             print results as JSON
  -h, --help             show this help

exit codes: 0 clean, 1 problems found, 2 bad usage or unreadable file`;

const NAMES = { comma: ',', semicolon: ';', tab: '\t', pipe: '|' };

function parseArgs(argv) {
  const o = { files: [], delimiter: null, max: 50, warnings: true, json: false, help: false };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    const need = () => {
      if (i + 1 >= argv.length) throw new Error('option ' + a + ' needs a value');
      return argv[++i];
    };
    if (a === '-h' || a === '--help') o.help = true;
    else if (a === '--json') o.json = true;
    else if (a === '-w' || a === '--no-warnings') o.warnings = false;
    else if (a === '-d' || a === '--delimiter') {
      const v = need();
      const d = NAMES[v.toLowerCase()] || (v === '\\t' ? '\t' : v);
      if (d.length !== 1 || d === '"' || d === '\n' || d === '\r') throw new Error('delimiter must be one character other than a quote or newline: ' + JSON.stringify(v));
      o.delimiter = d;
    } else if (a === '-n' || a === '--max-issues') {
      const v = need();
      if (!/^\d+$/.test(v)) throw new Error('--max-issues needs a non-negative integer, got ' + JSON.stringify(v));
      o.max = Number(v);
    } else if (a === '-' ) o.files.push('-');
    else if (a.startsWith('-')) throw new Error('unknown option ' + a);
    else o.files.push(a);
  }
  return o;
}

function run(argv, stdin, out, err) {
  let o;
  try { o = parseArgs(argv); } catch (e) {
    err.write('csvcheck: ' + e.message + '\n' + USAGE + '\n');
    return 2;
  }
  if (o.help) { out.write(USAGE + '\n'); return 0; }
  if (!o.files.length) { err.write('csvcheck: no files given\n' + USAGE + '\n'); return 2; }

  let code = 0;
  const jsonOut = [];
  for (const f of o.files) {
    let buf;
    try {
      buf = f === '-' ? stdin() : fs.readFileSync(f);
    } catch (e) {
      err.write('csvcheck: cannot read ' + f + ': ' + (e.code === 'EISDIR' ? 'is a directory' : e.message) + '\n');
      code = 2;
      continue;
    }
    const res = check(buf, { delimiter: o.delimiter });
    let issues = res.issues;
    if (!o.warnings) issues = issues.filter((i) => i.severity === 'error');
    const total = issues.length;
    const shown = o.max > 0 ? issues.slice(0, o.max) : issues;
    if (total && code === 0) code = 1;
    if (o.json) {
      jsonOut.push({ file: f, delimiter: res.delimiter, columns: res.header.length, rows: res.rows, issueCount: total, issues: shown });
      continue;
    }
    const delimName = res.delimiter === null ? '' : Object.keys(NAMES).find((k) => NAMES[k] === res.delimiter) || JSON.stringify(res.delimiter);
    if (!total) {
      out.write(f + ': ok (' + res.rows + ' rows, ' + res.header.length + ' columns, ' + delimName + '-separated)\n');
      continue;
    }
    out.write(f + ': ' + total + ' issue' + (total === 1 ? '' : 's') + '\n');
    for (const i of shown) out.write('  line ' + i.line + ' ' + i.severity + ' [' + i.code + '] ' + i.message + '\n');
    if (shown.length < total) out.write('  ... ' + (total - shown.length) + ' more (use --max-issues 0 to list all)\n');
  }
  if (o.json) out.write(JSON.stringify(jsonOut, null, 2) + '\n');
  return code;
}

module.exports = { run, parseArgs };

if (require.main === module) {
  process.exitCode = run(process.argv.slice(2), () => fs.readFileSync(0), process.stdout, process.stderr);
}
