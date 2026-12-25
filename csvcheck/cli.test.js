'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { run, parseArgs } = require('./cli');

function exec(args, stdin = '') {
  let out = '', err = '';
  const code = run(args, () => Buffer.from(stdin), { write: (s) => { out += s; } }, { write: (s) => { err += s; } });
  return { code, out, err };
}
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'csvcheck-'));
const file = (name, content) => { const p = path.join(dir, name); fs.writeFileSync(p, content); return p; };
test.after(() => fs.rmSync(dir, { recursive: true, force: true }));

test('clean file exits 0', () => {
  const r = exec([file('ok.csv', 'a,b\n1,2\n')]);
  assert.strictEqual(r.code, 0);
  assert.match(r.out, /ok \(1 rows, 2 columns, comma-separated\)/);
});

test('problem file exits 1 and lists lines', () => {
  const r = exec([file('bad.csv', 'a,b\n1\n')]);
  assert.strictEqual(r.code, 1);
  assert.match(r.out, /line 2 error \[ragged\]/);
});

test('reads stdin with -', () => {
  const r = exec(['-'], 'a,b\n1,2,3\n');
  assert.strictEqual(r.code, 1);
  assert.match(r.out, /ragged/);
});

test('no files is a usage error', () => {
  const r = exec([]);
  assert.strictEqual(r.code, 2);
  assert.match(r.err, /no files given/);
});

test('missing file exits 2 but still checks the others', () => {
  const r = exec([path.join(dir, 'nope.csv'), file('ok2.csv', 'a\n1\n')]);
  assert.strictEqual(r.code, 2);
  assert.match(r.err, /cannot read/);
  assert.match(r.out, /ok2\.csv: ok/);
});

test('directory gives a clear error', () => {
  const r = exec([dir]);
  assert.strictEqual(r.code, 2);
  assert.match(r.err, /is a directory/);
});

test('unknown option and missing value', () => {
  assert.strictEqual(exec(['--bogus', 'x']).code, 2);
  assert.match(exec(['-n']).err, /needs a value/);
});

test('bad delimiter and bad max-issues', () => {
  assert.match(exec(['-d', 'ab', 'x']).err, /one character/);
  assert.match(exec(['-d', '"', 'x']).err, /one character/);
  assert.match(exec(['-n', '-3', 'x']).err, /non-negative integer/);
});

test('delimiter names and \\t', () => {
  assert.strictEqual(parseArgs(['-d', 'semicolon']).delimiter, ';');
  assert.strictEqual(parseArgs(['-d', '\\t']).delimiter, '\t');
  assert.strictEqual(parseArgs(['-d', '|']).delimiter, '|');
});

test('max-issues truncates with a note', () => {
  const rows = Array.from({ length: 10 }, () => '1').join('\n');
  const r = exec(['-n', '3', file('many.csv', 'a,b\n' + rows + '\n')]);
  assert.match(r.out, /10 issues/);
  assert.match(r.out, /\.\.\. 7 more/);
});

test('--no-warnings hides warnings and exit code follows', () => {
  const p = file('bom.csv', Buffer.concat([Buffer.from([0xef, 0xbb, 0xbf]), Buffer.from('a,b\n1,2\n')]));
  assert.strictEqual(exec([p]).code, 1);
  assert.strictEqual(exec(['-w', p]).code, 0);
});

test('--json output parses', () => {
  const r = exec(['--json', file('j.csv', 'a,b\n1\n')]);
  const data = JSON.parse(r.out);
  assert.strictEqual(data[0].issueCount, 1);
  assert.strictEqual(data[0].issues[0].code, 'ragged');
  assert.strictEqual(r.code, 1);
});

test('--help prints usage and exits 0', () => {
  const r = exec(['--help']);
  assert.strictEqual(r.code, 0);
  assert.match(r.out, /usage: csvcheck/);
});

test('empty file reported', () => {
  const r = exec([file('empty.csv', '')]);
  assert.strictEqual(r.code, 1);
  assert.match(r.out, /file is empty/);
});
