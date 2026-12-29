'use strict';
const test = require('node:test');
const assert = require('node:assert');
const { parseToken, inspect, cleanToken, fmtDuration, TokenError } = require('./lib');
const { run } = require('./cli');

const b64 = (o) => Buffer.from(typeof o === 'string' ? o : JSON.stringify(o)).toString('base64url');
const sig = (n) => Buffer.alloc(n, 7).toString('base64url');
const mk = (h, p, s = sig(32)) => `${b64(h)}.${b64(p)}.${s}`;
const NOW = 1_800_000_000;
const good = { iss: 'a', aud: 'b', sub: 'c', iat: NOW - 60, exp: NOW + 3600 };
const codes = (tok, opts) => inspect(tok, NOW, opts).findings.map((f) => f.code);

test('clean token has no error or warn findings', () => {
  const r = inspect(mk({ alg: 'HS256', typ: 'JWT' }, good), NOW);
  assert.deepStrictEqual(r.findings, []);
  assert.strictEqual(r.header.alg, 'HS256');
  assert.strictEqual(r.times.find((t) => t.claim === 'exp').relative, 'in 1h');
});

test('Bearer prefix, quotes and whitespace are stripped', () => {
  const t = mk({ alg: 'HS256' }, good);
  assert.strictEqual(cleanToken(`  Authorization: Bearer "${t}"  `), t);
  assert.ok(parseToken('bearer ' + t));
});

test('alg none is an error, case variants too', () => {
  assert.ok(codes(mk({ alg: 'none' }, good, '')).includes('alg-none'));
  const c = codes(mk({ alg: 'NoNe' }, good, ''));
  assert.ok(c.includes('alg-none') && c.includes('alg-none-case'));
});

test('empty signature with real alg is an error', () => {
  assert.ok(codes(mk({ alg: 'HS256' }, good, '')).includes('empty-signature'));
});

test('expired, not yet valid, no exp', () => {
  assert.ok(codes(mk({ alg: 'HS256' }, { ...good, exp: NOW - 10 })).includes('expired'));
  assert.ok(codes(mk({ alg: 'HS256' }, { ...good, nbf: NOW + 100 })).includes('not-yet-valid'));
  const { exp, ...noExp } = good;
  assert.ok(codes(mk({ alg: 'HS256' }, noExp)).includes('no-exp'));
});

test('leeway tolerates small clock skew', () => {
  const t = mk({ alg: 'HS256' }, { ...good, exp: NOW - 10 });
  assert.ok(!codes(t, { leewaySeconds: 30 }).includes('expired'));
});

test('exp boundary: exp equal to now is not yet flagged, one second earlier is', () => {
  assert.ok(!codes(mk({ alg: 'HS256' }, { ...good, exp: NOW })).includes('expired'));
  assert.ok(codes(mk({ alg: 'HS256' }, { ...good, exp: NOW - 1 })).includes('expired'));
});

test('long lifetime respects --max-lifetime', () => {
  const t = mk({ alg: 'HS256' }, { ...good, iat: NOW, exp: NOW + 3 * 86400 });
  assert.ok(codes(t).includes('long-lived'));
  assert.ok(!codes(t, { maxLifetimeHours: 100 }).includes('long-lived'));
});

test('millisecond timestamps and non-numeric claims are caught', () => {
  assert.ok(codes(mk({ alg: 'HS256' }, { ...good, exp: NOW * 1000 })).includes('exp-millis'));
  assert.ok(codes(mk({ alg: 'HS256' }, { ...good, exp: '123' })).includes('bad-exp'));
  assert.ok(codes(mk({ alg: 'HS256' }, { ...good, exp: -5 })).includes('bad-exp'));
});

test('exp before iat', () => {
  assert.ok(codes(mk({ alg: 'HS256' }, { ...good, iat: NOW, exp: NOW - 5 })).includes('exp-before-iat'));
});

test('key-injection headers and odd kid', () => {
  const c = codes(mk({ alg: 'RS256', jku: 'http://x', kid: '../../etc/passwd' }, good, sig(256)));
  assert.ok(c.includes('header-jku') && c.includes('odd-kid'));
});

test('signature length mismatch for HS256', () => {
  assert.ok(codes(mk({ alg: 'HS256' }, good, sig(10))).includes('sig-length'));
});

test('missing alg and unknown alg', () => {
  assert.ok(codes(mk({ typ: 'JWT' }, good)).includes('no-alg'));
  assert.ok(codes(mk({ alg: 'XX1' }, good)).includes('unknown-alg'));
});

test('malformed tokens raise TokenError with clear messages', () => {
  const bad = ['', '   ', 'abc', 'a.b', 'a.b.c.d', '!!.@@.##', `${b64('not json')}.${b64({})}.x`,
    `${b64('[1]')}.${b64({})}.x`, `${b64({alg:'HS256'})}.${b64('null')}.x`, 'a.b.c.d.e'];
  for (const t of bad) assert.throws(() => parseToken(t), TokenError, JSON.stringify(t));
  assert.throws(() => parseToken('a.b.c.d.e'), /encrypted/);
  assert.throws(() => parseToken(`${Buffer.from([0xff, 0xfe]).toString('base64url')}.${b64({})}.x`), /UTF-8/);
});

test('non-ASCII payload decodes', () => {
  const r = inspect(mk({ alg: 'HS256' }, { ...good, name: 'Zoë 日本' }), NOW);
  assert.strictEqual(r.payload.name, 'Zoë 日本');
});

test('fmtDuration', () => {
  assert.strictEqual(fmtDuration(0), '0s');
  assert.strictEqual(fmtDuration(90061), '1d 1h');
  assert.strictEqual(fmtDuration(-45), '-45s');
});

function cli(args, stdinText = '') {
  let out = '', err = '';
  const code = run(args, () => stdinText, (s) => (out += s), (s) => (err += s), () => stdinText);
  return { code, out, err };
}

test('cli: ok token exits 0, expired exits 1', () => {
  const ok = mk({ alg: 'HS256' }, good);
  assert.strictEqual(cli(['--now', String(NOW), ok]).code, 0);
  const r = cli(['--now', String(NOW + 99999), ok]);
  assert.strictEqual(r.code, 1);
  assert.match(r.out, /expired/);
});

test('cli: stdin, comments and blank lines', () => {
  const ok = mk({ alg: 'HS256' }, good);
  const r = cli(['--now', String(NOW)], `# my tokens\n\n${ok}\n${ok}\n`);
  assert.strictEqual(r.code, 0);
  assert.match(r.out, /== token 2 ==/);
});

test('cli: no input and bad usage exit 2', () => {
  assert.strictEqual(cli([], '').code, 2);
  assert.match(cli([], '').err, /no token/);
  assert.strictEqual(cli(['--bogus']).code, 2);
  assert.strictEqual(cli(['--leeway']).code, 2);
  assert.strictEqual(cli(['--leeway', 'abc', 'x']).code, 2);
  assert.strictEqual(cli(['--max-lifetime', '0', 'x']).code, 2);
  assert.strictEqual(cli(['garbage']).code, 2);
});

test('cli: unreadable file exits 2', () => {
  let err = '';
  const code = run(['-f', 'nope'], () => '', () => {}, (s) => (err += s), () => { throw new Error('ENOENT'); });
  assert.strictEqual(code, 2);
  assert.match(err, /ENOENT/);
});

test('cli: --json is valid JSON and bad token does not hide good ones', () => {
  const ok = mk({ alg: 'HS256' }, good);
  const r = cli(['--json', '--now', String(NOW), ok, 'garbage']);
  const parsed = JSON.parse(r.out);
  assert.strictEqual(parsed.length, 2);
  assert.ok(parsed[0].header);
  assert.ok(parsed[1].error);
  assert.strictEqual(r.code, 2);
});

test('cli: help exits 0', () => {
  const r = cli(['-h']);
  assert.strictEqual(r.code, 0);
  assert.match(r.out, /usage: jwtlook/);
});
