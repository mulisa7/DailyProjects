'use strict';
// Locate the audio payload inside MP3, FLAC, WAV and M4A files.
// Every locator returns { format, ranges: [[start, end), ...], prefix: Buffer }.
// Ranges are byte offsets of audio data; prefix is extra bytes that describe
// how to read it (the WAV fmt chunk) and are hashed before the ranges.

const fs = require('node:fs');

class FormatError extends Error {}

function readAt(fd, pos, len, size) {
  if (pos < 0 || pos + len > size) throw new FormatError('file is truncated');
  const buf = Buffer.alloc(len);
  let got = 0;
  while (got < len) {
    const n = fs.readSync(fd, buf, got, len - got, pos + got);
    if (n === 0) throw new FormatError('file is truncated');
    got += n;
  }
  return buf;
}

function syncsafe(b, o) {
  const v = [b[o], b[o + 1], b[o + 2], b[o + 3]];
  if (v.some((x) => x & 0x80)) throw new FormatError('invalid ID3v2 size field');
  return (v[0] << 21) | (v[1] << 14) | (v[2] << 7) | v[3];
}

// Skip any number of ID3v2 tags at the start. Returns the offset after them.
function skipId3v2(fd, size) {
  let pos = 0;
  while (size - pos >= 10) {
    const h = readAt(fd, pos, 10, size);
    if (h.toString('latin1', 0, 3) !== 'ID3') break;
    const footer = h[5] & 0x10 ? 10 : 0;
    const next = pos + 10 + syncsafe(h, 6) + footer;
    if (next > size) throw new FormatError('ID3v2 tag is longer than the file');
    pos = next;
  }
  return pos;
}

function locateMp3(fd, size, start) {
  let end = size;
  for (;;) {
    const before = end;
    if (end - start >= 128 && readAt(fd, end - 128, 3, size).toString('latin1') === 'TAG') {
      end -= 128;
    }
    if (end - start >= 32) {
      const f = readAt(fd, end - 32, 32, size);
      if (f.toString('latin1', 0, 8) === 'APETAGEX') {
        const tagSize = f.readUInt32LE(12); // items + footer
        const hasHeader = (f.readUInt32LE(20) & 0x80000000) !== 0;
        const total = tagSize + (hasHeader ? 32 : 0);
        if (total > end - start) throw new FormatError('APE tag is longer than the file');
        end -= total;
      }
    }
    if (end === before) break;
  }
  if (end - start < 4) throw new FormatError('no audio data left after removing tags');
  const first = readAt(fd, start, 2, size);
  if (first[0] !== 0xff || (first[1] & 0xe0) !== 0xe0) {
    throw new FormatError('no MP3 frame sync after the tags (file may be damaged or not MP3)');
  }
  return { format: 'mp3', ranges: [[start, end]], prefix: Buffer.alloc(0) };
}

function locateFlac(fd, size, start) {
  let pos = start + 4;
  for (;;) {
    const h = readAt(fd, pos, 4, size);
    const last = (h[0] & 0x80) !== 0;
    const len = (h[1] << 16) | (h[2] << 8) | h[3];
    pos += 4 + len;
    if (pos > size) throw new FormatError('FLAC metadata block runs past the end of the file');
    if (last) break;
  }
  if (pos >= size) throw new FormatError('FLAC file has no audio frames');
  return { format: 'flac', ranges: [[pos, size]], prefix: Buffer.alloc(0) };
}

function locateWav(fd, size) {
  readAt(fd, 0, 12, size);
  let pos = 12;
  let fmt = null;
  while (pos + 8 <= size) {
    const h = readAt(fd, pos, 8, size);
    const id = h.toString('latin1', 0, 4);
    let len = h.readUInt32LE(4);
    const body = pos + 8;
    if (id === 'fmt ') {
      if (len < 16 || body + len > size) throw new FormatError('bad fmt chunk');
      fmt = readAt(fd, body, len, size);
    } else if (id === 'data') {
      if (!fmt) throw new FormatError('data chunk comes before fmt chunk');
      // Streamed files may declare 0 or 0xFFFFFFFF; clamp to what exists.
      if (body + len > size || len === 0) len = size - body;
      if (len === 0) throw new FormatError('WAV has an empty data chunk');
      return { format: 'wav', ranges: [[body, body + len]], prefix: fmt };
    }
    pos = body + len + (len & 1);
  }
  throw new FormatError(fmt ? 'WAV has no data chunk' : 'WAV has no fmt chunk');
}

function locateM4a(fd, size) {
  let pos = 0;
  const ranges = [];
  while (pos + 8 <= size) {
    const h = readAt(fd, pos, 8, size);
    let len = h.readUInt32BE(0);
    const type = h.toString('latin1', 4, 8);
    let hdr = 8;
    if (len === 1) {
      const big = readAt(fd, pos + 8, 8, size).readBigUInt64BE(0);
      if (big > BigInt(Number.MAX_SAFE_INTEGER)) throw new FormatError('atom size too large');
      len = Number(big);
      hdr = 16;
    } else if (len === 0) {
      len = size - pos;
    }
    if (len < hdr || pos + len > size) throw new FormatError(`bad size for '${type}' atom`);
    if (type === 'mdat') ranges.push([pos + hdr, pos + len]);
    pos += len;
  }
  if (ranges.length === 0) throw new FormatError('MP4 file has no mdat atom');
  return { format: 'm4a', ranges, prefix: Buffer.alloc(0) };
}

function locate(fd, size) {
  if (size < 12) throw new FormatError(size === 0 ? 'file is empty' : 'file is too small to be audio');
  const start = skipId3v2(fd, size);
  if (size - start >= 4 && readAt(fd, start, 4, size).toString('latin1') === 'fLaC') {
    return locateFlac(fd, size, start);
  }
  const head = readAt(fd, 0, 12, size);
  if (head.toString('latin1', 0, 4) === 'RIFF' && head.toString('latin1', 8, 12) === 'WAVE') {
    return locateWav(fd, size);
  }
  if (head.toString('latin1', 4, 8) === 'ftyp') return locateM4a(fd, size);
  if (start > 0 || (head[0] === 0xff && (head[1] & 0xe0) === 0xe0)) {
    return locateMp3(fd, size, start);
  }
  throw new FormatError('unsupported format (supported: MP3, FLAC, WAV, M4A/MP4)');
}

module.exports = { locate, FormatError };
