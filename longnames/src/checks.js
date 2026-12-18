'use strict';

const RESERVED = /^(con|prn|aux|nul|com[1-9]|lpt[1-9])$/i;
// eslint-disable-next-line no-control-regex
const BAD_CHARS = /[<>:"|?*\\\u0000-\u001f]/;

/**
 * Check a single path component (a file or directory name).
 * Returns a list of { rule, message } objects.
 */
function checkName(name) {
  const out = [];
  if (Buffer.byteLength(name, 'utf8') > 255) {
    out.push({ rule: 'name-too-long', message: `name is ${Buffer.byteLength(name, 'utf8')} bytes (limit 255 on ext4, APFS and most others)` });
  } else if (name.length > 255) {
    out.push({ rule: 'name-too-long', message: `name is ${name.length} characters (limit 255 on NTFS)` });
  }
  const base = name.split('.')[0].replace(/ +$/, '');
  if (RESERVED.test(base)) {
    out.push({ rule: 'reserved-name', message: `"${base}" is a reserved device name on Windows` });
  }
  const bad = name.match(BAD_CHARS);
  if (bad) {
    const shown = bad[0].charCodeAt(0) < 32 ? `control character U+${bad[0].charCodeAt(0).toString(16).padStart(4, '0')}` : `"${bad[0]}"`;
    out.push({ rule: 'bad-character', message: `contains ${shown}, not allowed on Windows` });
  }
  if (/[. ]$/.test(name)) {
    out.push({ rule: 'trailing-dot-or-space', message: 'ends with a dot or space, which Windows strips silently' });
  }
  return out;
}

/**
 * Check the full length of a relative path once it is placed under `dest`.
 * `dest` is the path of the folder it will be copied or unpacked into
 * (may be empty). Windows counts the terminating NUL, so 260 or more fails.
 */
function checkPathLength(rel, dest, maxPath) {
  const sep = dest && !/[\\/]$/.test(dest) ? 1 : 0;
  const total = (dest ? dest.length : 0) + sep + rel.length;
  if (total >= maxPath) {
    return [{ rule: 'path-too-long', message: `full path would be ${total} characters (limit ${maxPath - 1})`, length: total }];
  }
  return [];
}

/**
 * Names in one directory that would collapse into the same name on a
 * case-insensitive or normalising file system (default on Windows and macOS).
 * Returns groups of names, each group length >= 2.
 */
function findCollisions(names) {
  const groups = new Map();
  for (const n of names) {
    const key = n.normalize('NFC').toLowerCase();
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(n);
  }
  return [...groups.values()].filter((g) => g.length > 1);
}

module.exports = { checkName, checkPathLength, findCollisions };
