'use strict';
const fs = require('node:fs');
const path = require('node:path');
const { hashAudio } = require('./hash');

const AUDIO_EXT = new Set(['.mp3', '.flac', '.wav', '.m4a', '.mp4', '.m4b']);

// Walk the given files/directories. Directories are searched recursively and
// only audio extensions are considered; files named directly are always tried.
function collect(inputs) {
  const files = [];
  const errors = [];
  const visit = (p, explicit) => {
    let st;
    try {
      st = fs.statSync(p);
    } catch (e) {
      errors.push({ path: p, error: e.code === 'ENOENT' ? 'no such file or directory' : e.code });
      return;
    }
    if (st.isDirectory()) {
      let names;
      try {
        names = fs.readdirSync(p).sort();
      } catch (e) {
        errors.push({ path: p, error: `cannot read directory (${e.code})` });
        return;
      }
      for (const n of names) visit(path.join(p, n), false);
    } else if (st.isFile() && (explicit || AUDIO_EXT.has(path.extname(p).toLowerCase()))) {
      files.push(p);
    }
  };
  for (const i of inputs) visit(i, true);
  return { files, errors };
}

// Hash every file; group identical audio. Returns { groups, hashed, errors }.
function findDuplicates(inputs) {
  const { files, errors } = collect(inputs);
  const byHash = new Map();
  let hashed = 0;
  for (const f of files) {
    try {
      const r = hashAudio(f);
      hashed++;
      if (!byHash.has(r.hash)) byHash.set(r.hash, []);
      byHash.get(r.hash).push(f);
    } catch (e) {
      errors.push({ path: f, error: e.message });
    }
  }
  const groups = [...byHash.entries()]
    .filter(([, list]) => list.length > 1)
    .map(([hash, list]) => ({ hash, files: list }));
  return { groups, hashed, errors };
}

module.exports = { collect, findDuplicates };
