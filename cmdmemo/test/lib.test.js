import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { parseDuration, formatAge } from '../src/duration.js';
import { parseArgs } from '../src/args.js';
import { makeKey, load, save, list, remove } from '../src/cache.js';

const tmp = () => fs.mkdtempSync(path.join(os.tmpdir(), 'cmdmemo-'));

test('parseDuration accepts plain seconds and units', () => {
  assert.equal(parseDuration('90'), 90);
  assert.equal(parseDuration('30s'), 30);
  assert.equal(parseDuration('10m'), 600);
  assert.equal(parseDuration('2h'), 7200);
  assert.equal(parseDuration('1d'), 86400);
  assert.equal(parseDuration('1h30m'), 5400);
  assert.equal(parseDuration(' 5M '), 300);
});

test('parseDuration rejects junk and empty input', () => {
  for (const bad of ['', '  ', 'abc', '10x', '-5', '1.5h', 'm10']) {
    assert.throws(() => parseDuration(bad), /duration|cannot read/, bad);
  }
  assert.throws(() => parseDuration(undefined));
});

test('formatAge', () => {
  assert.equal(formatAge(5), '5s');
  assert.equal(formatAge(125), '2m');
  assert.equal(formatAge(7300), '2h');
  assert.equal(formatAge(200000), '2d');
  assert.equal(formatAge(-3), '0s');
});

test('parseArgs reads options and the command after --', () => {
  const o = parseArgs(['--ttl', '2h', '--env', 'A', '--watch', 'f', '--', 'ls', '-l', '--ttl']);
  assert.equal(o.ttl, 7200);
  assert.deepEqual(o.env, ['A']);
  assert.deepEqual(o.watch, ['f']);
  assert.deepEqual(o.command, ['ls', '-l', '--ttl']);
});

test('parseArgs accepts a bare command without --', () => {
  assert.deepEqual(parseArgs(['ls', '-l']).command, ['ls', '-l']);
});

test('parseArgs errors', () => {
  assert.throws(() => parseArgs([]), /no command/);
  assert.throws(() => parseArgs(['--']), /no command/);
  assert.throws(() => parseArgs(['--ttl']), /needs a value/);
  assert.throws(() => parseArgs(['--ttl', 'zz', '--', 'x']), /cannot read duration/);
  assert.throws(() => parseArgs(['--bogus', '--', 'x']), /unknown option/);
});

test('parseArgs allows --list and --help without a command', () => {
  assert.equal(parseArgs(['--list']).mode, 'list');
  assert.equal(parseArgs(['-h']).help, true);
});

test('makeKey differs by argv, cwd, env value and watched file change', () => {
  const d = tmp();
  const f = path.join(d, 'w.txt');
  fs.writeFileSync(f, 'one');
  const base = { argv: ['a'], cwd: '/x', envVars: {}, files: [] };
  const k = makeKey(base);
  assert.equal(k, makeKey({ ...base }));
  assert.notEqual(k, makeKey({ ...base, argv: ['b'] }));
  assert.notEqual(k, makeKey({ ...base, cwd: '/y' }));
  assert.notEqual(k, makeKey({ ...base, envVars: { A: '1' } }));
  assert.notEqual(makeKey({ ...base, envVars: { A: '1' } }), makeKey({ ...base, envVars: { A: '2' } }));
  const kf = makeKey({ ...base, files: [f] });
  fs.writeFileSync(f, 'longer content');
  assert.notEqual(kf, makeKey({ ...base, files: [f] }));
  assert.throws(() => makeKey({ ...base, files: [path.join(d, 'nope')] }), /not found/);
});

test('argument boundaries matter in the key', () => {
  const b = { cwd: '/', envVars: {}, files: [] };
  assert.notEqual(makeKey({ ...b, argv: ['a b'] }), makeKey({ ...b, argv: ['a', 'b'] }));
});

test('save/load round trip, expiry, miss and corrupt entry', () => {
  const dir = path.join(tmp(), 'sub'); // directory does not exist yet
  assert.equal(load(dir, 'k', 10), null);
  save(dir, 'k', { time: 1000, argv: ['x'], status: 0, stdout: 'hi', stderr: '' });
  assert.equal(load(dir, 'k', 10, 5000).stdout, 'hi');
  assert.equal(load(dir, 'k', 10, 20000), null); // 19s old, ttl 10s
  assert.equal(load(dir, 'k', Infinity, 1e12).stdout, 'hi');
  fs.writeFileSync(path.join(dir, 'bad.json'), '{not json');
  assert.equal(load(dir, 'bad', 10), null);
  fs.writeFileSync(path.join(dir, 'odd.json'), '{"a":1}');
  assert.equal(load(dir, 'odd', 10), null);
});

test('list and remove', () => {
  const dir = tmp();
  assert.deepEqual(list(path.join(dir, 'missing')), []);
  save(dir, 'a', { time: 1, argv: ['a'], status: 0, stdout: '', stderr: '' });
  save(dir, 'b', { time: 2, argv: ['b'], status: 0, stdout: '', stderr: '' });
  fs.writeFileSync(path.join(dir, 'c.json'), 'garbage');
  fs.writeFileSync(path.join(dir, 'ignore.txt'), 'x');
  const l = list(dir);
  assert.equal(l.length, 3);
  assert.equal(l[0].key, 'b');
  assert.equal(l.find((e) => e.key === 'c').corrupt, true);
  assert.equal(remove(dir, ['a', 'zzz']), 1);
});
