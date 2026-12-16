'use strict';
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

// Deterministic fake "audio" bytes so tests need no real encoder.
function payload(n, seed = 1) {
  const b = Buffer.alloc(n);
  let x = seed;
  for (let i = 0; i < n; i++) {
    x = (x * 1103515245 + 12345) & 0x7fffffff;
    b[i] = x >> 16;
  }
  return b;
}

function mp3Audio(n = 4000, seed = 1) {
  const b = payload(n, seed);
  b[0] = 0xff;
  b[1] = 0xfb;
  return b;
}

function syncsafe(n) {
  return Buffer.from([(n >> 21) & 127, (n >> 14) & 127, (n >> 7) & 127, n & 127]);
}

function id3v2(bodyLen, footer = false) {
  const h = Buffer.concat([Buffer.from('ID3'), Buffer.from([4, 0, footer ? 0x10 : 0]), syncsafe(bodyLen)]);
  const parts = [h, payload(bodyLen, 99)];
  if (footer) parts.push(Buffer.concat([Buffer.from('3DI'), Buffer.from([4, 0, 0x10]), syncsafe(bodyLen)]));
  return Buffer.concat(parts);
}

function id3v1(seed = 5) {
  return Buffer.concat([Buffer.from('TAG'), payload(125, seed)]);
}

function apeTag(items = 40, withHeader = true) {
  const tagSize = items + 32;
  const foot = Buffer.alloc(32);
  foot.write('APETAGEX', 0, 'latin1');
  foot.writeUInt32LE(2000, 8);
  foot.writeUInt32LE(tagSize, 12);
  foot.writeUInt32LE(1, 16);
  foot.writeUInt32LE(withHeader ? 0x80000000 : 0, 20);
  const parts = [];
  if (withHeader) {
    const head = Buffer.from(foot);
    head.writeUInt32LE(0xa0000000, 20);
    parts.push(head);
  }
  parts.push(payload(items, 7), foot);
  return Buffer.concat(parts);
}

function flac(frames, comments = 30, extraBlocks = 1) {
  const blocks = [];
  const mk = (type, body, last) => {
    const h = Buffer.from([(last ? 0x80 : 0) | type, (body.length >> 16) & 255, (body.length >> 8) & 255, body.length & 255]);
    return Buffer.concat([h, body]);
  };
  blocks.push(mk(0, payload(34, 3), false));
  for (let i = 0; i < extraBlocks; i++) blocks.push(mk(4, payload(comments, 11 + i), i === extraBlocks - 1));
  if (extraBlocks === 0) blocks[0][0] |= 0x80;
  return Buffer.concat([Buffer.from('fLaC'), ...blocks, frames]);
}

function wav({ data, rate = 44100, extra = null, listFirst = false }) {
  const fmt = Buffer.alloc(16);
  fmt.writeUInt16LE(1, 0);
  fmt.writeUInt16LE(2, 2);
  fmt.writeUInt32LE(rate, 4);
  fmt.writeUInt32LE(rate * 4, 8);
  fmt.writeUInt16LE(4, 12);
  fmt.writeUInt16LE(16, 14);
  const chunk = (id, body) => {
    const h = Buffer.alloc(8);
    h.write(id, 0, 'latin1');
    h.writeUInt32LE(body.length, 4);
    return Buffer.concat([h, body, body.length & 1 ? Buffer.alloc(1) : Buffer.alloc(0)]);
  };
  const list = extra ? chunk('LIST', extra) : Buffer.alloc(0);
  const body = Buffer.concat([Buffer.from('WAVE'), listFirst ? list : Buffer.alloc(0), chunk('fmt ', fmt), listFirst ? Buffer.alloc(0) : list, chunk('data', data)]);
  const riff = Buffer.alloc(8);
  riff.write('RIFF', 0, 'latin1');
  riff.writeUInt32LE(body.length, 4);
  return Buffer.concat([riff, body]);
}

function atom(type, body) {
  const h = Buffer.alloc(8);
  h.writeUInt32BE(body.length + 8, 0);
  h.write(type, 4, 'latin1');
  return Buffer.concat([h, body]);
}

function m4a({ audio, moovFirst = false, title = 'x' }) {
  const ftyp = atom('ftyp', Buffer.from('M4A \0\0\0\0M4A mp42isom'));
  const moov = atom('moov', Buffer.from('title:' + title));
  const mdat = atom('mdat', audio);
  return Buffer.concat(moovFirst ? [ftyp, moov, mdat] : [ftyp, mdat, moov]);
}

function tmpdir() {
  return fs.mkdtempSync(path.join(os.tmpdir(), 'audiohash-'));
}

function write(dir, name, buf) {
  const p = path.join(dir, name);
  fs.mkdirSync(path.dirname(p), { recursive: true });
  fs.writeFileSync(p, buf);
  return p;
}

module.exports = { payload, mp3Audio, id3v2, id3v1, apeTag, flac, wav, atom, m4a, tmpdir, write };
