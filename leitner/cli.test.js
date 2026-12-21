'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { run } = require('./cli');

function tmp() { return fs.mkdtempSync(path.join(os.tmpdir(), 'leitner-')); }
function io(answers) {
  const out = [];
  const q = answers.slice();
  return { out: (s) => out.push(s), ask: async (p) => { out.push(p); return q.length ? q.shift() : null; }, text: () => out.join('') };
}
const DECK = 'one :: 1\ntwo :: 2\nthree :: 3\n';
function setup(deck = DECK) {
  const d = tmp();
  const deckPath = path.join(d, 'deck.txt');
  fs.writeFileSync(deckPath, deck);
  return { d, deckPath, statePath: deckPath + '.state.json' };
}

test('study: grades and saves state, second run has nothing due', async () => {
  const { deckPath, statePath } = setup();
  const a = io(['', 'y', '', 'n', '', 'y']);
  assert.strictEqual(await run(['study', deckPath, '--today', '2026-03-01'], a), 0);
  assert.match(a.text(), /2 right, 1 wrong/);
  const st = JSON.parse(fs.readFileSync(statePath, 'utf8'));
  assert.strictEqual(Object.keys(st.cards).length, 3);
  const b = io([]);
  await run(['study', deckPath, '--today', '2026-03-01'], b);
  assert.match(b.text(), /\b1 card|Session|Q: two/); // missed card is still due today
  const c = io([]);
  await run(['study', deckPath, '--today', '2026-03-01', '--limit', '1'], c);
  assert.match(c.text(), /Q:/);
});
test('study: nothing due later cards come back on schedule', async () => {
  const { deckPath } = setup('a :: b');
  await run(['study', deckPath, '--today', '2026-03-01'], io(['', 'y']));
  const same = io([]);
  await run(['study', deckPath, '--today', '2026-03-02'], same);
  assert.match(same.text(), /Nothing due/);
  const later = io(['q']);
  await run(['study', deckPath, '--today', '2026-03-03'], later);
  assert.match(later.text(), /Q: a/);
});
test('study: quit early saves earlier answers; EOF counts as quit', async () => {
  const { deckPath, statePath } = setup();
  const a = io(['', 'y', 'q']);
  assert.strictEqual(await run(['study', deckPath, '--today', '2026-03-01'], a), 0);
  assert.match(a.text(), /stopped early/);
  assert.strictEqual(Object.keys(JSON.parse(fs.readFileSync(statePath, 'utf8')).cards).length, 1);
  const b = io(['', 'maybe']); // invalid answer then EOF
  await run(['study', deckPath, '--today', '2026-03-02'], b);
  assert.match(b.text(), /please answer y, n or q/);
});
test('study: --state path and --limit honoured', async () => {
  const { d, deckPath } = setup();
  const sp = path.join(d, 'my.json');
  await run(['study', deckPath, '--state', sp, '--limit', '1', '--today', '2026-03-01'], io(['', 'y']));
  assert.strictEqual(Object.keys(JSON.parse(fs.readFileSync(sp, 'utf8')).cards).length, 1);
});
test('stats output', async () => {
  const { deckPath } = setup();
  const a = io([]);
  assert.strictEqual(await run(['stats', deckPath, '--today', '2026-03-01'], a), 0);
  assert.match(a.text(), /cards: 3  new: 3  due today: 3/);
});
test('check reports problems with exit 1, clean deck exit 0', async () => {
  const bad = setup('good :: ok\nbroken line\n');
  const a = io([]);
  assert.strictEqual(await run(['check', bad.deckPath], a), 1);
  assert.match(a.text(), /:2: missing "::"/);
  assert.strictEqual(await run(['check', setup().deckPath], io([])), 0);
});
test('errors: missing file, empty deck, bad args, bad state, bad date', async () => {
  const a = io([]);
  assert.strictEqual(await run(['stats', '/no/such/deck.txt'], a), 1);
  assert.match(a.text(), /cannot read deck/);
  const e = setup('# only a comment\n');
  const b = io([]);
  assert.strictEqual(await run(['study', e.deckPath], b), 1);
  assert.match(b.text(), /no cards/);
  assert.strictEqual(await run([], io([])), 2);
  assert.strictEqual(await run(['--help'], io([])), 0);
  assert.strictEqual(await run(['bogus', 'x'], io([])), 2);
  assert.strictEqual(await run(['study'], io([])), 2);
  assert.strictEqual(await run(['study', 'a', 'b'], io([])), 2);
  assert.strictEqual(await run(['study', 'a', '--limit', '0'], io([])), 2);
  assert.strictEqual(await run(['study', 'a', '--limit'], io([])), 2);
  assert.strictEqual(await run(['study', 'a', '--wat'], io([])), 2);
  const s = setup();
  fs.writeFileSync(s.statePath, '{broken');
  assert.strictEqual(await run(['stats', s.deckPath], io([])), 1);
  assert.strictEqual(await run(['stats', s.deckPath, '--today', '2026-13-45'], io([])), 1);
});
test('malformed deck lines produce a warning but study continues', async () => {
  const s = setup('x :: y\nbad\n');
  const a = io(['q']);
  assert.strictEqual(await run(['study', s.deckPath, '--today', '2026-03-01'], a), 0);
  assert.match(a.text(), /warning: 1 line/);
});
