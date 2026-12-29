#!/usr/bin/env node
'use strict';

const fs = require('fs');
const { inspect, TokenError } = require('./lib');

const USAGE = `usage: jwtlook [options] [TOKEN ...]
  Reads tokens from arguments, or from a file (-f FILE), or from stdin
  (one token per line) when no token is given. Nothing is sent anywhere
  and signatures are not verified.

options:
  -f, --file FILE         read tokens from FILE, one per line
  --json                  print machine-readable JSON
  --max-lifetime HOURS    warn when exp - iat is longer (default 24)
  --leeway SECONDS        tolerate this much clock skew (default 0)
  --now EPOCH             treat EPOCH (seconds) as the current time
  -h, --help              show this help

exit codes: 0 no errors, 1 at least one token has an error finding
(unsigned, expired, not yet valid, malformed claims), 2 bad usage or
an unreadable token.`;

function parseArgs(argv) {
  const o = { tokens: [], file: null, json: false, maxLifetimeHours: 24, leewaySeconds: 0, now: null, help: false };
  const num = (name, v) => {
    if (v === undefined || v === '' || !/^-?\d+(\.\d+)?$/.test(v)) throw new Error(`${name} needs a number`);
    return Number(v);
  };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '-h' || a === '--help') o.help = true;
    else if (a === '--json') o.json = true;
    else if (a === '-f' || a === '--file') { o.file = argv[++i]; if (!o.file) throw new Error('--file needs a path'); }
    else if (a === '--max-lifetime') { o.maxLifetimeHours = num(a, argv[++i]); if (o.maxLifetimeHours <= 0) throw new Error('--max-lifetime must be positive'); }
    else if (a === '--leeway') { o.leewaySeconds = num(a, argv[++i]); if (o.leewaySeconds < 0) throw new Error('--leeway cannot be negative'); }
    else if (a === '--now') o.now = num(a, argv[++i]);
    else if (a === '--') o.tokens.push(...argv.slice(i + 1)), i = argv.length;
    else if (a.startsWith('-') && a.length > 1) throw new Error(`unknown option ${a}`);
    else o.tokens.push(a);
  }
  return o;
}

function render(res) {
  const lines = [];
  lines.push('header:  ' + JSON.stringify(res.header));
  lines.push('payload: ' + JSON.stringify(res.payload));
  for (const t of res.times) {
    lines.push(t.valid ? `${t.claim}:     ${t.iso} (${t.relative})` : `${t.claim}:     invalid value ${JSON.stringify(t.value)}`);
  }
  lines.push(`signature: ${res.signatureBytes} bytes (not verified)`);
  if (res.findings.length === 0) lines.push('findings: none');
  else {
    lines.push('findings:');
    for (const f of res.findings) lines.push(`  ${f.severity.toUpperCase().padEnd(5)} ${f.code}: ${f.message}`);
  }
  return lines.join('\n');
}

function run(argv, stdin, stdout, stderr, readFile = (p) => fs.readFileSync(p, 'utf8')) {
  let o;
  try { o = parseArgs(argv); } catch (e) { stderr(`jwtlook: ${e.message}\n${USAGE}\n`); return 2; }
  if (o.help) { stdout(USAGE + '\n'); return 0; }

  let tokens = o.tokens;
  try {
    if (o.file) tokens = tokens.concat(readFile(o.file).split(/\r?\n/));
    else if (tokens.length === 0) tokens = stdin().split(/\r?\n/);
  } catch (e) { stderr(`jwtlook: cannot read input: ${e.message}\n`); return 2; }
  tokens = tokens.map((t) => t.trim()).filter((t) => t && !t.startsWith('#'));
  if (tokens.length === 0) { stderr('jwtlook: no token given\n'); return 2; }

  const now = o.now ?? Math.floor(Date.now() / 1000);
  let code = 0;
  const results = [];
  tokens.forEach((t, i) => {
    try {
      const r = inspect(t, now, o);
      results.push({ index: i + 1, ...r });
      if (r.findings.some((f) => f.severity === 'error')) code = Math.max(code, 1);
    } catch (e) {
      if (!(e instanceof TokenError)) throw e;
      results.push({ index: i + 1, error: e.message });
      code = 2;
    }
  });

  if (o.json) stdout(JSON.stringify(results, null, 2) + '\n');
  else {
    const out = results.map((r) => {
      const head = tokens.length > 1 ? `== token ${r.index} ==\n` : '';
      return head + (r.error ? `error: ${r.error}` : render(r));
    });
    stdout(out.join('\n\n') + '\n');
  }
  return code;
}

if (require.main === module) {
  const code = run(process.argv.slice(2), () => {
    if (process.stdin.isTTY) return '';
    return fs.readFileSync(0, 'utf8');
  }, (s) => process.stdout.write(s), (s) => process.stderr.write(s));
  process.exitCode = code;
}

module.exports = { run, parseArgs };
