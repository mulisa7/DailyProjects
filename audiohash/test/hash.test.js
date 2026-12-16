'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { hashAudio } = require('../src/hash');
const h = require('./helpers');

const dir = h.tmpdir();
test.after(() => fs.rmSync(dir, { recursive: true, force: true }));
const hashOf = (name, buf) => hashAudio(h.write(dir, name, buf)).hash;

test('mp3: tags do not change the hash', () => {
  const a = h.mp3Audio();
  const bare = hashOf('bare.mp3', a);
  assert.equal(hashOf('v2.mp3', Buffer.concat([h.id3v2(300), a])), bare);
  assert.equal(hashOf('v2foot.mp3', Buffer.concat([h.id3v2(120, true), a])), bare);
  assert.equal(hashOf('v1.mp3', Buffer.concat([a, h.id3v1()])), bare);
  assert.equal(hashOf('ape.mp3', Buffer.concat([a, h.apeTag()])), bare);
  assert.equal(hashOf('apenohdr.mp3', Buffer.concat([a, h.apeTag(50, false)])), bare);
  assert.equal(hashOf('ape+v1.mp3', Buffer.concat([a, h.apeTag(), h.id3v1()])), bare);
  assert.equal(hashOf('v1+ape.mp3', Buffer.concat([a, h.id3v1(), h.apeTag()])), bare);
  assert.equal(hashOf('all.mp3', Buffer.concat([h.id3v2(77), h.id3v2(20), a, h.apeTag(), h.id3v1(9)])), bare);
});

test('mp3: different audio gives a different hash, one byte is enough', () => {
  const a = h.mp3Audio();
  const b = Buffer.from(a);
  b[2000] ^= 1;
  assert.notEqual(hashOf('a.mp3', a), hashOf('b.mp3', b));
});

test('mp3: reports format and byte count', () => {
  const a = h.mp3Audio(1234);
  const r = hashAudio(h.write(dir, 'c.mp3', Buffer.concat([h.id3v2(50), a, h.id3v1()])));
  assert.equal(r.format, 'mp3');
  assert.equal(r.bytes, 1234);
});

test('mp3: extension is ignored, content decides', () => {
  const a = h.mp3Audio();
  assert.equal(hashOf('renamed.dat', a), hashOf('orig.mp3', a));
});

test('mp3: tag-only or garbage after tags is an error', () => {
  assert.throws(() => hashAudio(h.write(dir, 'tagonly.mp3', Buffer.concat([h.id3v2(100), h.id3v1()]))), /no audio data|sync/);
  const junk = Buffer.concat([h.id3v2(100), h.payload(500, 4).fill(0x11)]);
  assert.throws(() => hashAudio(h.write(dir, 'junk.mp3', junk)), /frame sync/);
});

test('mp3: ID3v2 size past end of file is an error', () => {
  const t = h.id3v2(100).subarray(0, 40);
  assert.throws(() => hashAudio(h.write(dir, 'trunc.mp3', Buffer.concat([t, Buffer.alloc(0)]))), /longer than the file|too small/);
  const bad = Buffer.concat([Buffer.from('ID3'), Buffer.from([4, 0, 0, 0xff, 0xff, 0xff, 0xff]), Buffer.alloc(40)]);
  assert.throws(() => hashAudio(h.write(dir, 'badsize.mp3', bad)), /invalid ID3v2 size/);
});

test('flac: metadata blocks do not change the hash', () => {
  const frames = h.payload(3000, 21);
  const a = hashOf('a.flac', h.flac(frames, 30, 1));
  assert.equal(hashOf('b.flac', h.flac(frames, 500, 3)), a);
  assert.equal(hashOf('c.flac', h.flac(frames, 0, 0)), a);
  assert.equal(hashOf('d.flac', Buffer.concat([h.id3v2(60), h.flac(frames)])), a);
  assert.notEqual(hashOf('e.flac', h.flac(h.payload(3000, 22))), a);
});

test('flac: truncated metadata and missing frames are errors', () => {
  const f = h.flac(h.payload(10), 30, 1);
  assert.throws(() => hashAudio(h.write(dir, 't.flac', f.subarray(0, 50))), /truncated|past the end/);
  const nofr = h.flac(Buffer.alloc(0));
  assert.throws(() => hashAudio(h.write(dir, 'nf.flac', nofr)), /no audio frames/);
});

test('wav: extra chunks and chunk order do not matter', () => {
  const data = h.payload(4000, 31);
  const a = hashOf('a.wav', h.wav({ data }));
  assert.equal(hashOf('b.wav', h.wav({ data, extra: h.payload(41, 2) })), a);
  assert.equal(hashOf('c.wav', h.wav({ data, extra: h.payload(40, 2), listFirst: true })), a);
});

test('wav: same samples at a different sample rate is a different hash', () => {
  const data = h.payload(4000, 31);
  assert.notEqual(hashOf('r1.wav', h.wav({ data, rate: 44100 })), hashOf('r2.wav', h.wav({ data, rate: 48000 })));
});

test('wav: streamed size field is clamped to the file', () => {
  const data = h.payload(1000, 32);
  const good = h.wav({ data });
  const streamed = Buffer.from(good);
  streamed.writeUInt32LE(0xffffffff, good.length - 1000 - 4);
  assert.equal(hashAudio(h.write(dir, 's.wav', streamed)).hash, hashAudio(h.write(dir, 'g.wav', good)).hash);
});

test('wav: missing fmt or data is an error', () => {
  const w = h.wav({ data: h.payload(100) });
  assert.throws(() => hashAudio(h.write(dir, 'nodata.wav', w.subarray(0, 12 + 8 + 16))), /no data chunk/);
  const nofmt = Buffer.concat([w.subarray(0, 12), w.subarray(12 + 24)]);
  assert.throws(() => hashAudio(h.write(dir, 'nofmt.wav', nofmt)), /data chunk comes before fmt|no fmt/);
});

test('m4a: metadata atoms and their position do not matter', () => {
  const audio = h.payload(5000, 41);
  const a = hashOf('a.m4a', h.m4a({ audio }));
  assert.equal(hashOf('b.m4a', h.m4a({ audio, moovFirst: true, title: 'a much longer title than before' })), a);
  assert.notEqual(hashOf('c.m4a', h.m4a({ audio: h.payload(5000, 42) })), a);
});

test('m4a: no mdat and bad atom sizes are errors', () => {
  const noMdat = Buffer.concat([h.atom('ftyp', Buffer.from('M4A \0\0\0\0M4A ')), h.atom('moov', Buffer.from('abc'))]);
  assert.throws(() => hashAudio(h.write(dir, 'nomdat.m4a', noMdat)), /no mdat/);
  const bad = Buffer.from(h.m4a({ audio: h.payload(100) }));
  bad.writeUInt32BE(9999, 0);
  assert.throws(() => hashAudio(h.write(dir, 'bad.m4a', bad)), /bad size/);
});

test('same audio in different containers is not claimed equal', () => {
  const raw = h.payload(4000, 51);
  assert.notEqual(hashOf('x.wav', h.wav({ data: raw })), hashOf('x.m4a', h.m4a({ audio: raw })));
});

test('empty, tiny, missing, directory and unsupported inputs give clear errors', () => {
  assert.throws(() => hashAudio(h.write(dir, 'empty.mp3', Buffer.alloc(0))), /empty/);
  assert.throws(() => hashAudio(h.write(dir, 'tiny.mp3', Buffer.from('abc'))), /too small/);
  assert.throws(() => hashAudio(dir + '/nope.mp3'), /no such file/);
  assert.throws(() => hashAudio(dir), /not a regular file|cannot open/);
  assert.throws(() => hashAudio(h.write(dir, 'text.mp3', Buffer.from('hello world, this is text'))), /unsupported format/);
  assert.throws(() => hashAudio(h.write(dir, 'ogg.ogg', Buffer.concat([Buffer.from('OggS'), h.payload(100)]))), /unsupported format/);
});

test('large payload spanning several read chunks hashes the same as one buffer', () => {
  const a = h.mp3Audio(3 * 1024 * 1024 + 17, 61);
  const r = hashAudio(h.write(dir, 'big.mp3', Buffer.concat([h.id3v2(10), a])));
  assert.equal(r.bytes, a.length);
  assert.equal(r.hash, require('node:crypto').createHash('sha256').update(a).digest('hex'));
});
