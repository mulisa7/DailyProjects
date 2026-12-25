'use strict';
const test = require('node:test');
const assert = require('node:assert');
const { check, detectDelimiter } = require('./lib');

const b = (s) => Buffer.from(s, 'utf8');
const codes = (r) => r.issues.map((i) => i.code);

test('clean file has no issues', () => {
  const r = check(b('id,name\n1,Ann\n2,Bob\n'));
  assert.deepStrictEqual(r.issues, []);
  assert.strictEqual(r.rows, 2);
  assert.deepStrictEqual(r.header, ['id', 'name']);
});

test('no trailing newline is fine', () => {
  assert.deepStrictEqual(check(b('a,b\n1,2')).issues, []);
});

test('ragged rows report line and counts', () => {
  const r = check(b('a,b,c\n1,2,3\n1,2\n1,2,3,4\n'));
  assert.deepStrictEqual(r.issues.map((i) => [i.line, i.code]), [[3, 'ragged'], [4, 'ragged']]);
  assert.match(r.issues[0].message, /expected 3 fields, found 2/);
});

test('quoted newline counts as one record and shifts later line numbers', () => {
  const r = check(b('a,b\n"x\ny",1\n2\n'));
  assert.deepStrictEqual(r.issues.map((i) => [i.line, i.code]), [[4, 'ragged']]);
});

test('escaped quotes and quoted delimiters are not errors', () => {
  assert.deepStrictEqual(check(b('a,b\n"he said ""hi""","1,5"\n')).issues, []);
});

test('unterminated quote is reported at the line it opened', () => {
  const r = check(b('a,b\n1,"oops\n2,3\n'));
  assert.ok(codes(r).includes('unterminated-quote'));
  assert.strictEqual(r.issues.find((i) => i.code === 'unterminated-quote').line, 2);
});

test('stray quote in unquoted field', () => {
  const r = check(b('item,size\nscreen,15" wide\n'));
  assert.deepStrictEqual(codes(r), ['stray-quote']);
  assert.strictEqual(r.issues[0].line, 2);
});

test('text after closing quote', () => {
  const r = check(b('a,b\n"x"y,2\n'));
  assert.deepStrictEqual(codes(r), ['text-after-quote']);
});

test('duplicate headers are case-insensitive', () => {
  const r = check(b('Name,id,name\n1,2,3\n'));
  assert.deepStrictEqual(codes(r), ['duplicate-header']);
});

test('empty header and header with spaces', () => {
  const r = check(b('a, b ,\n1,2,3\n'));
  assert.deepStrictEqual(codes(r).sort(), ['empty-header', 'header-space']);
});

test('blank line in the middle warns, trailing blank lines do not', () => {
  const r = check(b('a,b\n1,2\n\n3,4\n\n\n'));
  assert.deepStrictEqual(r.issues.map((i) => [i.line, i.code, i.severity]), [[3, 'blank-line', 'warning']]);
  assert.strictEqual(r.rows, 2);
});

test('mixed line endings', () => {
  const r = check(b('a,b\r\n1,2\n3,4\r\n'));
  assert.deepStrictEqual(codes(r), ['mixed-eol']);
});

test('CRLF only is clean; old Mac CR only is clean', () => {
  assert.deepStrictEqual(check(b('a,b\r\n1,2\r\n')).issues, []);
  assert.deepStrictEqual(check(b('a,b\r1,2\r')).issues, []);
});

test('BOM is a warning and does not leak into header', () => {
  const r = check(Buffer.concat([Buffer.from([0xef, 0xbb, 0xbf]), b('id,name\n1,x\n')]));
  assert.deepStrictEqual(codes(r), ['bom']);
  assert.strictEqual(r.issues[0].severity, 'warning');
  assert.strictEqual(r.header[0], 'id');
});

test('invalid UTF-8 points at the bad line', () => {
  const buf = Buffer.concat([b('a,b\n1,ok\n2,caf'), Buffer.from([0xe9]), b('\n')]);
  const r = check(buf);
  const e = r.issues.find((i) => i.code === 'encoding');
  assert.ok(e);
  assert.strictEqual(e.line, 3);
});

test('UTF-16 is rejected with a clear message', () => {
  const r = check(Buffer.from([0xff, 0xfe, 0x61, 0x00]));
  assert.deepStrictEqual(codes(r), ['utf16']);
});

test('empty and whitespace-only files', () => {
  assert.deepStrictEqual(codes(check(Buffer.alloc(0))), ['empty']);
  assert.deepStrictEqual(codes(check(b('  \n\n'))), ['empty']);
});

test('NUL bytes flagged', () => {
  assert.ok(codes(check(b('a,b\n1,\u00002\n'))).includes('binary'));
});

test('header only file is valid with zero rows', () => {
  const r = check(b('a,b\n'));
  assert.deepStrictEqual(r.issues, []);
  assert.strictEqual(r.rows, 0);
});

test('delimiter detection: semicolon, tab, pipe, fallback to comma', () => {
  assert.strictEqual(detectDelimiter('a;b;c\n1;2;3\n'), ';');
  assert.strictEqual(detectDelimiter('a\tb\n1\t2\n'), '\t');
  assert.strictEqual(detectDelimiter('a|b\n1|2\n'), '|');
  assert.strictEqual(detectDelimiter('single\nvalues\n'), ',');
});

test('delimiter detection ignores commas inside quotes', () => {
  assert.strictEqual(detectDelimiter('a;b\n"x,y,z";2\n'), ';');
});

test('explicit delimiter overrides detection', () => {
  const r = check(b('a;b\n1;2\n'), { delimiter: ',' });
  assert.deepStrictEqual(r.issues, []); // one column everywhere
  assert.strictEqual(r.header.length, 1);
});

test('single-column file with empty values is not ragged', () => {
  assert.deepStrictEqual(check(b('a\nx\n\ny\n')).issues.map((i) => i.code), ['blank-line']);
});

test('unicode content is fine', () => {
  assert.deepStrictEqual(check(b('名前,city\n太郎,Zürich\n')).issues, []);
});
