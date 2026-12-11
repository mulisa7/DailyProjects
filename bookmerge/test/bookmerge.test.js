'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { parse, flatten } = require('../src/parse');
const { normalizeUrl } = require('../src/normalize');
const { merge } = require('../src/merge');
const { render } = require('../src/write');
const { main } = require('../src/cli');

const S = n => fs.readFileSync(path.join(__dirname, '..', 'samples', n), 'utf8');
const capture = () => { const out = [], err = []; return { out, err, io: { out: s => out.push(s), err: s => err.push(s) } }; };

test('parse reads folders, titles, entities and dates', () => {
  const links = flatten(parse(S('chrome.html')));
  assert.strictEqual(links.length, 3);
  assert.deepStrictEqual(links[0].path, ['Cooking']);
  assert.strictEqual(links[0].title, 'Soup & bread');
  assert.strictEqual(links[0].addDate, 1700000000);
});

test('parse rejects non-bookmark and non-string input', () => {
  assert.throws(() => parse('<html><body>hello</body></html>'), /no bookmarks/);
  assert.throws(() => parse(''), /no bookmarks/);
  assert.throws(() => parse(null), TypeError);
});

test('parse ignores anchors without href and handles single quotes', () => {
  const l = flatten(parse("<DL><DT><A NAME=x>no</A><DT><A HREF='https://a.com/'>A</A></DL>"));
  assert.strictEqual(l.length, 1);
  assert.strictEqual(l[0].url, 'https://a.com/');
});

test('normalize strips tracking, www, scheme, slash, default port, sorts query', () => {
  const k = normalizeUrl('http://WWW.Example.com:80/a/?b=2&utm_source=x&a=1#frag');
  assert.strictEqual(k, 'https://example.com/a?a=1&b=2');
  assert.strictEqual(normalizeUrl('https://example.com:8080/'), 'https://example.com:8080');
});

test('normalize options keep distinctions', () => {
  assert.notStrictEqual(normalizeUrl('http://a.com/x', { keepScheme: true }), normalizeUrl('https://a.com/x', { keepScheme: true }));
  assert.notStrictEqual(normalizeUrl('https://www.a.com', { keepWww: true }), normalizeUrl('https://a.com', { keepWww: true }));
  assert.notStrictEqual(normalizeUrl('https://a.com/#a', { keepFragment: true }), normalizeUrl('https://a.com/#b', { keepFragment: true }));
});

test('normalize returns null for junk and bookmarklets', () => {
  assert.strictEqual(normalizeUrl('not a url'), null);
  assert.strictEqual(normalizeUrl(''), null);
  assert.strictEqual(normalizeUrl('javascript:void(0)'), null);
});

test('merge dedupes across sources, keeps earliest date and first folder', () => {
  const r = merge([{ name: 'c', tree: parse(S('chrome.html')) }, { name: 'f', tree: parse(S('firefox.html')) }]);
  assert.strictEqual(r.stats.total, 5);
  assert.strictEqual(r.stats.duplicates, 1);
  assert.strictEqual(r.stats.invalid, 1);
  assert.strictEqual(r.stats.unique, 3);
  const soup = r.entries.find(e => e.title === 'Soup & bread');
  assert.strictEqual(soup.addDate, 1650000000);
  assert.deepStrictEqual(soup.sources, ['c', 'f']);
  assert.deepStrictEqual(soup.path, ['Cooking']);
});

test('merge with no sources is empty', () => {
  assert.deepStrictEqual(merge([]).entries, []);
});

test('render output parses back to the same links and escapes titles', () => {
  const entries = [{ url: 'https://a.com/?q=1&r=2', title: 'A <b> "x"', addDate: 5, path: ['F', 'G'] }, { url: 'https://b.com', title: '', addDate: null, path: [] }];
  const back = flatten(parse(render(entries)));
  assert.strictEqual(back.length, 2);
  const a = back.find(l => l.url.startsWith('https://a.com'));
  assert.strictEqual(a.url, 'https://a.com/?q=1&r=2');
  assert.strictEqual(a.title, 'A <b> "x"');
  assert.deepStrictEqual(a.path, ['F', 'G']);
});

test('cli: merges files, refuses overwrite, honours --force', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'bm-'));
  const out = path.join(dir, 'o.html');
  const a = path.join(__dirname, '..', 'samples', 'chrome.html');
  const b = path.join(__dirname, '..', 'samples', 'firefox.html');
  let c = capture();
  assert.strictEqual(main([a, b, '-o', out], c.io), 0);
  assert.strictEqual(flatten(parse(fs.readFileSync(out, 'utf8'))).length, 3);
  c = capture();
  assert.strictEqual(main([a, '-o', out], c.io), 1);
  assert.match(c.err.join(), /exists/);
  assert.strictEqual(main([a, '-o', out, '--force'], capture().io), 0);
});

test('cli: report mode writes nothing and lists dupes', () => {
  const a = path.join(__dirname, '..', 'samples', 'chrome.html');
  const b = path.join(__dirname, '..', 'samples', 'firefox.html');
  const c = capture();
  const before = fs.existsSync('merged-bookmarks.html');
  assert.strictEqual(main([a, b, '--report'], c.io), 0);
  assert.match(c.out.join('\n'), /dup x2: https:\/\/www\.example\.com/);
  assert.match(c.out.join('\n'), /skipped: javascript/);
  assert.strictEqual(fs.existsSync('merged-bookmarks.html'), before);
});

test('cli: usage and file errors', () => {
  let c = capture();
  assert.strictEqual(main([], c.io), 2);
  c = capture();
  assert.strictEqual(main(['--bogus', 'x'], c.io), 2);
  c = capture();
  assert.strictEqual(main(['-o'], c.io), 2);
  c = capture();
  assert.strictEqual(main(['/no/such/file.html'], c.io), 1);
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'bm-'));
  const bad = path.join(dir, 'bad.html'); fs.writeFileSync(bad, '<p>hi</p>');
  c = capture();
  assert.strictEqual(main([bad], c.io), 1);
  assert.match(c.err.join(), /no bookmarks/);
  assert.strictEqual(main(['-h'], capture().io), 0);
});
