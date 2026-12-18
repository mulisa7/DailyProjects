'use strict';

const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { checkName, checkPathLength, findCollisions } = require('../src/checks');
const { scan } = require('../src/scan');
const { main, parseArgs } = require('../src/cli');

const rules = (name) => checkName(name).map((r) => r.rule);
const tmp = () => fs.mkdtempSync(path.join(os.tmpdir(), 'longnames-'));
function run(args) {
  let o = '', e = '';
  const code = main(args, { write: (s) => { o += s; } }, { write: (s) => { e += s; } });
  return { code, o, e };
}

test('normal names pass', () => {
  assert.deepStrictEqual(checkName('report final (2).txt'), []);
  assert.deepStrictEqual(checkName('.gitignore'), []);
});

test('reserved device names, with and without extension, any case', () => {
  assert.deepStrictEqual(rules('con'), ['reserved-name']);
  assert.deepStrictEqual(rules('NUL.txt'), ['reserved-name']);
  assert.deepStrictEqual(rules('Com3.tar.gz'), ['reserved-name']);
  assert.deepStrictEqual(rules('console.log'), []);
  assert.deepStrictEqual(rules('com0'), []);
});

test('bad characters and control characters', () => {
  assert.deepStrictEqual(rules('a:b'), ['bad-character']);
  assert.deepStrictEqual(rules('what?.txt'), ['bad-character']);
  assert.deepStrictEqual(rules('tab\there'), ['bad-character']);
  assert.match(checkName('x\u0001')[0].message, /U\+0001/);
});

test('trailing dot or space', () => {
  assert.deepStrictEqual(rules('notes.'), ['trailing-dot-or-space']);
  assert.deepStrictEqual(rules('notes '), ['trailing-dot-or-space']);
});

test('name length is measured in bytes first, then characters', () => {
  assert.deepStrictEqual(rules('a'.repeat(255)), []);
  assert.deepStrictEqual(rules('a'.repeat(256)), ['name-too-long']);
  // 100 three-byte characters = 300 bytes but only 100 characters
  const r = checkName('日'.repeat(100));
  assert.deepStrictEqual(r.map((x) => x.rule), ['name-too-long']);
  assert.match(r[0].message, /300 bytes/);
});

test('path length includes destination and separator', () => {
  assert.deepStrictEqual(checkPathLength('a/b.txt', '', 260), []);
  assert.strictEqual(checkPathLength('a'.repeat(260), '', 260).length, 1);
  assert.strictEqual(checkPathLength('a'.repeat(259), '', 260).length, 0);
  // dest of 10 chars without trailing slash adds a separator: 10 + 1 + 249 = 260
  assert.strictEqual(checkPathLength('a'.repeat(249), 'C:\\Dropbox', 260).length, 1);
  assert.strictEqual(checkPathLength('a'.repeat(248), 'C:\\Dropbox\\', 260).length, 0);
  assert.strictEqual(checkPathLength('a'.repeat(249), 'C:\\Dropbox\\', 260).length, 1);
});

test('collisions: case and unicode normalisation', () => {
  assert.deepStrictEqual(findCollisions(['a.txt', 'A.TXT', 'b']), [['a.txt', 'A.TXT']]);
  assert.strictEqual(findCollisions(['\u00e9', 'e\u0301']).length, 1);
  assert.deepStrictEqual(findCollisions([]), []);
  assert.deepStrictEqual(findCollisions(['x', 'y']), []);
});

test('scan finds problems in a real tree and counts entries', () => {
  const d = tmp();
  fs.mkdirSync(path.join(d, 'sub'));
  fs.writeFileSync(path.join(d, 'sub', 'ok.txt'), '');
  fs.writeFileSync(path.join(d, 'sub', 'q?.txt'.replace('?', '_')), '');
  fs.writeFileSync(path.join(d, 'x. '.trim() + '.'), ''); // "x.."
  const res = scan(d, { maxPath: 260 });
  assert.strictEqual(res.count, 4);
  assert.ok(res.findings.some((f) => f.rule === 'trailing-dot-or-space' && f.path === 'x..'));
  fs.rmSync(d, { recursive: true });
});

test('scan uses dest to flag long paths', () => {
  const d = tmp();
  fs.writeFileSync(path.join(d, 'file.txt'), '');
  assert.strictEqual(scan(d, { dest: 'x'.repeat(300) }).findings[0].rule, 'path-too-long');
  assert.strictEqual(scan(d, {}).findings.length, 0);
  fs.rmSync(d, { recursive: true });
});

test('scan on empty folder', () => {
  const d = tmp();
  assert.deepStrictEqual(scan(d), { findings: [], skipped: [], count: 0 });
  fs.rmSync(d, { recursive: true });
});

test('scan does not follow symlinked directories', (t) => {
  const d = tmp();
  fs.mkdirSync(path.join(d, 'real'));
  try { fs.symlinkSync(path.join(d, 'real'), path.join(d, 'loop'), 'dir'); } catch { t.skip('symlinks not permitted'); fs.rmSync(d, { recursive: true }); return; }
  assert.strictEqual(scan(d).count, 2);
  fs.rmSync(d, { recursive: true });
});

test('parseArgs validation', () => {
  assert.throws(() => parseArgs(['--max-path']), /needs a value/);
  assert.throws(() => parseArgs(['--max-path', 'abc']), /whole number/);
  assert.throws(() => parseArgs(['--max-path', '1']), /whole number/);
  assert.throws(() => parseArgs(['--nope']), /unknown option/);
  assert.throws(() => parseArgs(['a', 'b']), /only one folder/);
  assert.strictEqual(parseArgs(['d', '--max-path', '100']).maxPath, 100);
});

test('cli exit codes', () => {
  const d = tmp();
  assert.strictEqual(run([d]).code, 0);
  assert.match(run([d]).o, /empty/);
  fs.writeFileSync(path.join(d, 'aux.txt'), '');
  const bad = run([d]);
  assert.strictEqual(bad.code, 1);
  assert.match(bad.o, /reserved-name/);
  assert.strictEqual(JSON.parse(run([d, '--json']).o).findings.length, 1);
  assert.strictEqual(run([]).code, 2);
  assert.strictEqual(run([path.join(d, 'missing')]).code, 2);
  assert.match(run([path.join(d, 'missing')]).e, /cannot read/);
  assert.strictEqual(run([path.join(d, 'aux.txt')]).code, 2);
  assert.strictEqual(run(['--bogus']).code, 2);
  assert.strictEqual(run(['-h']).code, 0);
  fs.rmSync(d, { recursive: true });
});
