'use strict';
const fs = require('node:fs');
const crypto = require('node:crypto');
const { locate, FormatError } = require('./formats');

const CHUNK = 1 << 20;

// Hash the audio payload of a file, ignoring tags and container metadata.
// Returns { hash, format, bytes }.
function hashAudio(file) {
  let fd;
  try {
    fd = fs.openSync(file, 'r');
  } catch (e) {
    throw new FormatError(e.code === 'ENOENT' ? 'no such file' : `cannot open (${e.code})`);
  }
  try {
    const st = fs.fstatSync(fd);
    if (!st.isFile()) throw new FormatError('not a regular file');
    const { format, ranges, prefix } = locate(fd, st.size);
    const h = crypto.createHash('sha256');
    h.update(prefix);
    const buf = Buffer.alloc(CHUNK);
    let bytes = 0;
    for (const [from, to] of ranges) {
      let pos = from;
      while (pos < to) {
        const want = Math.min(CHUNK, to - pos);
        const n = fs.readSync(fd, buf, 0, want, pos);
        if (n === 0) throw new FormatError('file changed while reading');
        h.update(buf.subarray(0, n));
        pos += n;
        bytes += n;
      }
    }
    return { hash: h.digest('hex'), format, bytes };
  } finally {
    fs.closeSync(fd);
  }
}

module.exports = { hashAudio, FormatError };
