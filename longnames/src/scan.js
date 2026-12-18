'use strict';

const fs = require('node:fs');
const path = require('node:path');
const { checkName, checkPathLength, findCollisions } = require('./checks');

/**
 * Walk `root` and collect problems. Symlinks are reported by name but never
 * followed. Directories that cannot be read are listed in `skipped`.
 */
function scan(root, opts = {}) {
  const maxPath = opts.maxPath || 260;
  const dest = opts.dest || '';
  const findings = [];
  const skipped = [];
  let count = 0;

  function walk(abs, rel) {
    let entries;
    try {
      entries = fs.readdirSync(abs, { withFileTypes: true });
    } catch (err) {
      skipped.push({ path: rel || '.', reason: err.code || err.message });
      return;
    }
    for (const group of findCollisions(entries.map((e) => e.name))) {
      findings.push({
        path: rel || '.',
        rule: 'name-collision',
        message: `these names are the same on a case-insensitive file system: ${group.map((g) => JSON.stringify(g)).join(', ')}`,
      });
    }
    for (const e of entries) {
      count++;
      const childRel = rel ? `${rel}/${e.name}` : e.name;
      const problems = [...checkName(e.name), ...checkPathLength(childRel, dest, maxPath)];
      for (const p of problems) findings.push({ path: childRel, ...p });
      if (e.isDirectory()) walk(path.join(abs, e.name), childRel);
    }
  }

  walk(root, '');
  return { findings, skipped, count };
}

module.exports = { scan };
