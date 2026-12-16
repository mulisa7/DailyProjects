'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { run } = require('../src/cli');
const h = require('./helpers');

const dir = h.tmpdir();
test.after(() => fs.rmSync(dir, { recursive: true, force: true }));

function cli(...args) {
  let out = '';
  let err = '';
  const code = run(args, (s) => (out += s), (s) => (err += s));
  return { code, out, err };
}

const a = h.mp3Audio(2000, 1);
const b = h.mp3Audio(2000, 2);
const p1 = h.write(dir, 'lib/one.mp3', Buffer.concat([h.id3v2(30), a]));
const p2 = h.write(dir, 'lib/sub/one-copy.mp3', Buffer.concat([a, h.id3v1()]));
const p3 = h.write(dir, 'lib/two.mp3', b);
h.write(dir, 'lib/notes.txt', Buffer.from('not audio, ignored by extension in directory scans'));
const broken = h.write(dir, 'lib/broken.mp3', Buffer.from('this is definitely not an mp3 file'));

test('help and usage errors', () => {
  assert.equal(cli('--help').code, 0);
  assert.match(cli('-h').out, /Usage:/);
  const r = cli('--nope');
  assert.equal(r.code, 2);
  assert.match(r.err, /unknown option/);
  assert.equal(cli().code, 2);
  assert.equal(cli('hash').code, 2);
  assert.equal(cli('cmp', p1).code, 2);
  assert.equal(cli('dupes').code, 2);
});

test('hash prints hash, format and path; --short truncates', () => {
  const r = cli(p1, p3);
  assert.equal(r.code, 0);
  const lines = r.out.trim().split('\n');
  assert.equal(lines.length, 2);
  assert.match(lines[0], /^[0-9a-f]{64}  mp3  /);
  assert.match(cli('--short', p1).out, /^[0-9a-f]{16}  mp3  /);
  assert.equal(cli('hash', p1).out, cli(p1).out);
});

test('hash --json is parseable and keeps good files when one fails', () => {
  const r = cli('--json', p1, broken);
  assert.equal(r.code, 2);
  const j = JSON.parse(r.out);
  assert.equal(j.length, 1);
  assert.equal(j[0].format, 'mp3');
  assert.match(r.err, /broken\.mp3: unsupported format/);
});

test('cmp: same audio exits 0, different exits 1, bad input exits 2', () => {
  assert.equal(cli('cmp', p1, p2).code, 0);
  assert.match(cli('cmp', p1, p2).out, /same audio/);
  assert.equal(cli('cmp', p1, p3).code, 1);
  assert.equal(JSON.parse(cli('cmp', '--json', p1, p3).out).same, false);
  const r = cli('cmp', p1, broken);
  assert.equal(r.code, 2);
  assert.match(r.err, /unsupported/);
  assert.equal(cli('cmp', p1, dir + '/missing.mp3').code, 2);
});

test('dupes: groups identical audio across tags, folders and names', () => {
  const r = cli('dupes', dir + '/lib');
  assert.equal(r.code, 1);
  assert.match(r.out, /group 1/);
  assert.ok(r.out.includes('one.mp3') && r.out.includes('one-copy.mp3'));
  assert.ok(!r.out.includes('two.mp3'));
  assert.match(r.out, /1 group\(s\), 1 redundant file\(s\)/);
  assert.match(r.err, /broken\.mp3/);
});

test('dupes --json lists groups and errors', () => {
  const j = JSON.parse(cli('dupes', '--json', dir + '/lib').out);
  assert.equal(j.groups.length, 1);
  assert.equal(j.groups[0].files.length, 2);
  assert.equal(j.hashed, 3);
  assert.equal(j.errors.length, 1);
});

test('dupes: no duplicates exits 0; empty directory reports zero files', () => {
  const clean = cli('dupes', p1, p3);
  assert.equal(clean.code, 0);
  assert.match(clean.out, /no duplicates among 2/);
  const empty = h.tmpdir();
  const r = cli('dupes', empty);
  fs.rmSync(empty, { recursive: true });
  assert.equal(r.code, 0);
  assert.match(r.out, /among 0/);
});

test('dupes: missing path is reported and exits 2 when nothing else is found', () => {
  const r = cli('dupes', dir + '/does-not-exist');
  assert.equal(r.code, 2);
  assert.match(r.err, /no such file or directory/);
});
