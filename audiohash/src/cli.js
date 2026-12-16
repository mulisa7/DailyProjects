#!/usr/bin/env node
'use strict';
const { hashAudio } = require('./hash');
const { findDuplicates } = require('./scan');

const USAGE = `audiohash - hash or compare the audio inside a file, ignoring tags

Usage:
  audiohash [hash] [--json] [--short] FILE...
  audiohash cmp A B
  audiohash dupes [--json] PATH...

Commands:
  hash    print a SHA-256 of the audio data of each file (default command)
  cmp     exit 0 if both files hold the same audio data, 1 if not
  dupes   group files with identical audio; directories are searched recursively

Options:
  --json    machine readable output
  --short   print only the first 16 hex digits (hash command)
  -h, --help

Supported: MP3, FLAC, WAV, M4A/MP4. Exit codes: 0 ok, 1 differ/duplicates
found, 2 error or bad usage.
`;

function parse(argv) {
  const opts = { json: false, short: false };
  const rest = [];
  for (const a of argv) {
    if (a === '--json') opts.json = true;
    else if (a === '--short') opts.short = true;
    else if (a === '-h' || a === '--help') opts.help = true;
    else if (a.startsWith('--') && a.length > 2) throw new Error(`unknown option ${a}`);
    else rest.push(a);
  }
  return { opts, rest };
}

function run(argv, out, err) {
  let parsed;
  try {
    parsed = parse(argv);
  } catch (e) {
    err(`audiohash: ${e.message}\n`);
    return 2;
  }
  const { opts } = parsed;
  let rest = parsed.rest;
  if (opts.help) {
    out(USAGE);
    return 0;
  }
  let cmd = 'hash';
  if (['hash', 'cmp', 'dupes'].includes(rest[0])) cmd = rest.shift();

  if (cmd === 'cmp') {
    if (rest.length !== 2) {
      err('audiohash: cmp needs exactly two files\n');
      return 2;
    }
    let a, b;
    try {
      a = hashAudio(rest[0]);
      b = hashAudio(rest[1]);
    } catch (e) {
      err(`audiohash: ${e.message}\n`);
      return 2;
    }
    const same = a.hash === b.hash;
    if (opts.json) out(JSON.stringify({ same, a: a.hash, b: b.hash }) + '\n');
    else out(same ? 'same audio\n' : 'different audio\n');
    return same ? 0 : 1;
  }

  if (rest.length === 0) {
    err('audiohash: no files given (try --help)\n');
    return 2;
  }

  if (cmd === 'dupes') {
    const r = findDuplicates(rest);
    for (const e of r.errors) err(`audiohash: ${e.path}: ${e.error}\n`);
    if (opts.json) {
      out(JSON.stringify({ hashed: r.hashed, groups: r.groups, errors: r.errors }, null, 2) + '\n');
    } else if (r.groups.length === 0) {
      out(`no duplicates among ${r.hashed} audio file(s)\n`);
    } else {
      r.groups.forEach((g, i) => {
        out(`group ${i + 1} (${g.hash.slice(0, 16)}):\n`);
        for (const f of g.files) out(`  ${f}\n`);
      });
      const extra = r.groups.reduce((n, g) => n + g.files.length - 1, 0);
      out(`${r.groups.length} group(s), ${extra} redundant file(s), ${r.hashed} hashed\n`);
    }
    if (r.groups.length > 0) return 1;
    return r.errors.length > 0 ? 2 : 0;
  }

  let failed = false;
  const results = [];
  for (const f of rest) {
    try {
      results.push({ path: f, ...hashAudio(f) });
    } catch (e) {
      failed = true;
      err(`audiohash: ${f}: ${e.message}\n`);
    }
  }
  if (opts.json) out(JSON.stringify(results, null, 2) + '\n');
  else {
    for (const r of results) {
      out(`${opts.short ? r.hash.slice(0, 16) : r.hash}  ${r.format}  ${r.path}\n`);
    }
  }
  return failed ? 2 : 0;
}

if (require.main === module) {
  process.exitCode = run(
    process.argv.slice(2),
    (s) => process.stdout.write(s),
    (s) => process.stderr.write(s)
  );
}

module.exports = { run };
