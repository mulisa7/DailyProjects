import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const BIN = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'bin', 'cmdmemo.js');

function setup() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'cmdmemo-cli-'));
  const counter = path.join(dir, 'counter');
  // A command whose output changes every run, so a cache hit is obvious.
  const script = path.join(dir, 'tick.js');
  fs.writeFileSync(script, `
const fs=require('fs');const f=${JSON.stringify(counter)};
const n=(fs.existsSync(f)?+fs.readFileSync(f,'utf8'):0)+1;fs.writeFileSync(f,String(n));
console.log('run '+n);console.error('warn '+n);process.exit(+(process.env.EXIT||0));`);
  const run = (args, env = {}) => {
    const r = spawnSync(process.execPath, [BIN, ...args], {
      encoding: 'utf8', env: { ...process.env, CMDMEMO_DIR: path.join(dir, 'cache'), ...env }, cwd: dir,
    });
    return { code: r.status, out: r.stdout, err: r.stderr };
  };
  return { dir, script, run };
}

test('second call within ttl replays output without running the command', () => {
  const { script, run } = setup();
  const a = run(['--', process.execPath, script]);
  const b = run(['--', process.execPath, script]);
  assert.equal(a.out, 'run 1\n');
  assert.equal(b.out, 'run 1\n');
  assert.equal(b.err, 'warn 1\n');
});

test('--refresh re-runs and replaces the entry', () => {
  const { script, run } = setup();
  run(['--', process.execPath, script]);
  assert.equal(run(['--refresh', '--', process.execPath, script]).out, 'run 2\n');
  assert.equal(run(['--', process.execPath, script]).out, 'run 2\n');
});

test('ttl 0 does not reuse an older result', async () => {
  const { script, run } = setup();
  run(['--ttl', '0', '--', process.execPath, script]);
  await new Promise((r) => setTimeout(r, 30));
  assert.equal(run(['--ttl', '0', '--', process.execPath, script]).out, 'run 2\n');
});

test('failures are not cached by default and keep their exit code', () => {
  const { script, run } = setup();
  const a = run(['--', process.execPath, script], { EXIT: '3' });
  assert.equal(a.code, 3);
  const b = run(['--', process.execPath, script], { EXIT: '3' });
  assert.equal(b.out, 'run 2\n');
});

test('--cache-failures replays the failing result and exit code', () => {
  const { script, run } = setup();
  run(['--cache-failures', '--', process.execPath, script], { EXIT: '4' });
  const b = run(['--cache-failures', '--', process.execPath, script], { EXIT: '4' });
  assert.equal(b.code, 4);
  assert.equal(b.out, 'run 1\n');
});

test('--env changes the key', () => {
  const { script, run } = setup();
  run(['--env', 'FOO', '--', process.execPath, script], { FOO: 'a' });
  assert.equal(run(['--env', 'FOO', '--', process.execPath, script], { FOO: 'b' }).out, 'run 2\n');
  assert.equal(run(['--env', 'FOO', '--', process.execPath, script], { FOO: 'a' }).out, 'run 1\n');
});

test('--watch invalidates when the file changes', () => {
  const { dir, script, run } = setup();
  const f = path.join(dir, 'input.txt');
  fs.writeFileSync(f, 'a');
  run(['--watch', f, '--', process.execPath, script]);
  assert.equal(run(['--watch', f, '--', process.execPath, script]).out, 'run 1\n');
  fs.writeFileSync(f, 'ab');
  assert.equal(run(['--watch', f, '--', process.execPath, script]).out, 'run 2\n');
});

test('--list, --clear and --prune', () => {
  const { script, run } = setup();
  assert.equal(run(['--list']).out, 'cache is empty\n');
  run(['--', process.execPath, script]);
  assert.match(run(['--list']).out, /exit 0/);
  assert.equal(run(['--prune', '--ttl', '1h']).out, 'removed 0 entries\n');
  assert.equal(run(['--clear']).out, 'removed 1 entry\n');
  assert.equal(run(['--list']).out, 'cache is empty\n');
});

test('usage errors exit 2 with a message', () => {
  const { run } = setup();
  const r = run([]);
  assert.equal(r.code, 2);
  assert.match(r.err, /no command given/);
  assert.equal(run(['--ttl', 'oops', '--', 'ls']).code, 2);
  assert.equal(run(['--watch', '/no/such/file', '--', 'ls']).code, 2);
});

test('unknown command exits 127 and is not cached', () => {
  const { run } = setup();
  const r = run(['--', 'definitely-not-a-command-xyz']);
  assert.equal(r.code, 127);
  assert.match(r.err, /command not found/);
  assert.equal(run(['--list']).out, 'cache is empty\n');
});

test('--verbose reports cached versus fresh', () => {
  const { script, run } = setup();
  assert.match(run(['--verbose', '--', process.execPath, script]).err, /fresh run/);
  assert.match(run(['--verbose', '--', process.execPath, script]).err, /cached/);
});

test('empty output is cached and replayed', () => {
  const { run } = setup();
  run(['--', process.execPath, '-e', '']);
  assert.match(run(['--list']).out, /exit 0/);
  const r = run(['--', process.execPath, '-e', '']);
  assert.equal(r.out, '');
  assert.equal(r.code, 0);
});

test('corrupt cache entry is treated as a miss', () => {
  const { dir, script, run } = setup();
  run(['--', process.execPath, script]);
  const cache = path.join(dir, 'cache');
  for (const f of fs.readdirSync(cache)) fs.writeFileSync(path.join(cache, f), 'junk');
  assert.equal(run(['--', process.execPath, script]).out, 'run 2\n');
});

test('--help prints usage and exits 0', () => {
  const { run } = setup();
  const r = run(['--help']);
  assert.equal(r.code, 0);
  assert.match(r.out, /usage: cmdmemo/);
});
