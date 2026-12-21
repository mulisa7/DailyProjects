'use strict';
const test = require('node:test');
const assert = require('node:assert');
const L = require('./lib');

test('parseDeck reads cards, skips comments and blanks', () => {
  const { cards, problems } = L.parseDeck('# t\n\nhola :: hello\r\nadios::goodbye\n');
  assert.strictEqual(cards.length, 2);
  assert.strictEqual(cards[1].back, 'goodbye');
  assert.strictEqual(problems.length, 0);
});
test('parseDeck keeps :: inside the answer', () => {
  const { cards } = L.parseDeck('ns :: a::b');
  assert.strictEqual(cards[0].back, 'a::b');
});
test('parseDeck reports bad lines', () => {
  const { cards, problems } = L.parseDeck('no separator\n :: x\nq ::\nok :: fine\nOK  :: again');
  assert.strictEqual(cards.length, 1);
  assert.deepStrictEqual(problems.map((p) => p.line), [1, 2, 3, 5]);
  assert.match(problems[3].message, /duplicate/);
});
test('parseDeck empty and BOM input', () => {
  assert.strictEqual(L.parseDeck('').cards.length, 0);
  assert.strictEqual(L.parseDeck('\uFEFFa :: b').cards.length, 1);
});
test('cardId ignores case and spacing but not content, and survives answer edits', () => {
  assert.strictEqual(L.cardId(' Hello  World '), L.cardId('hello world'));
  assert.notStrictEqual(L.cardId('a'), L.cardId('b'));
});
test('dates', () => {
  assert.strictEqual(L.addDays('2024-02-28', 2), '2024-03-01');
  assert.strictEqual(L.addDays('2026-12-31', 1), '2027-01-01');
  assert.throws(() => L.parseDate('2024-02-30'), L.DeckError);
  assert.throws(() => L.parseDate('tomorrow'), L.DeckError);
});
test('grade moves boxes up, caps at max, resets on miss', () => {
  const st = L.emptyState();
  let s = L.grade(st, 'x', true, '2026-01-01');
  assert.deepStrictEqual([s.box, s.due], [2, '2026-01-03']);
  for (let i = 0; i < 6; i++) s = L.grade(st, 'x', true, '2026-01-01');
  assert.strictEqual(s.box, L.MAX_BOX);
  assert.strictEqual(s.due, '2026-01-17');
  s = L.grade(st, 'x', false, '2026-01-02');
  assert.deepStrictEqual([s.box, s.due], [1, '2026-01-02']);
  assert.strictEqual(s.seen, 8);
});
test('dueCards includes new cards and due ones only', () => {
  const cards = [{ id: 'a' }, { id: 'b' }, { id: 'c' }];
  const st = { cards: { a: { box: 2, due: '2026-01-05' }, b: { box: 2, due: '2026-01-04' } } };
  assert.deepStrictEqual(L.dueCards(cards, st, '2026-01-04').map((c) => c.id), ['b', 'c']);
});
test('prune drops state for deleted cards', () => {
  const st = { cards: { a: {}, b: {} } };
  assert.strictEqual(L.prune(st, [{ id: 'a' }]), 1);
  assert.deepStrictEqual(Object.keys(st.cards), ['a']);
});
test('parseState handles empty, bad JSON, bad shape', () => {
  assert.deepStrictEqual(L.parseState('  '), L.emptyState());
  assert.throws(() => L.parseState('{oops'), /not valid JSON/);
  assert.throws(() => L.parseState('[]'), L.DeckError);
  assert.throws(() => L.parseState('{"cards":{"a":{"box":9,"due":"2026-01-01"}}}'), /bad box/);
  assert.throws(() => L.parseState('{"cards":{"a":{"box":1,"due":"x"}}}'), L.DeckError);
});
test('stats counts boxes', () => {
  const cards = [{ id: 'a' }, { id: 'b' }, { id: 'c' }];
  const st = { cards: { a: { box: 3, due: '2030-01-01' }, b: { box: 1, due: '2026-01-01' } } };
  const s = L.stats(cards, st, '2026-06-01');
  assert.deepStrictEqual([s.total, s.new, s.due, s.boxes[0], s.boxes[2]], [3, 1, 2, 1, 1]);
});
test('shuffle keeps elements and does not mutate', () => {
  const a = [1, 2, 3, 4];
  const b = L.shuffle(a, () => 0);
  assert.deepStrictEqual(a, [1, 2, 3, 4]);
  assert.deepStrictEqual([...b].sort(), [1, 2, 3, 4]);
});
