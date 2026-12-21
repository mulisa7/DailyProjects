'use strict';
const crypto = require('crypto');

const INTERVALS = [1, 2, 4, 8, 16]; // days for boxes 1..5
const MAX_BOX = INTERVALS.length;

class DeckError extends Error {}

function cardId(front) {
  const norm = front.trim().replace(/\s+/g, ' ').toLowerCase();
  return crypto.createHash('sha1').update(norm).digest('hex').slice(0, 12);
}

// Deck format: one card per line, "front :: back". Blank lines and lines
// starting with # are ignored. Returns { cards, problems }.
function parseDeck(text) {
  const cards = [];
  const problems = [];
  const seen = new Map();
  text.replace(/^\uFEFF/, '').split(/\r?\n/).forEach((raw, i) => {
    const n = i + 1;
    const line = raw.trim();
    if (line === '' || line.startsWith('#')) return;
    const idx = line.indexOf('::');
    if (idx === -1) { problems.push({ line: n, message: 'missing "::" separator' }); return; }
    const front = line.slice(0, idx).trim();
    const back = line.slice(idx + 2).trim();
    if (!front) { problems.push({ line: n, message: 'empty question' }); return; }
    if (!back) { problems.push({ line: n, message: 'empty answer' }); return; }
    const id = cardId(front);
    if (seen.has(id)) {
      problems.push({ line: n, message: `duplicate of question on line ${seen.get(id)}` });
      return;
    }
    seen.set(id, n);
    cards.push({ id, front, back, line: n });
  });
  return { cards, problems };
}

function parseDate(s) {
  if (typeof s !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(s)) throw new DeckError(`invalid date "${s}", expected YYYY-MM-DD`);
  const d = new Date(s + 'T00:00:00Z');
  if (Number.isNaN(d.getTime()) || d.toISOString().slice(0, 10) !== s) throw new DeckError(`invalid date "${s}"`);
  return d;
}

function addDays(dateStr, days) {
  const d = parseDate(dateStr);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

function emptyState() { return { version: 1, cards: {} }; }

function validateState(obj) {
  if (!obj || typeof obj !== 'object' || typeof obj.cards !== 'object' || obj.cards === null) {
    throw new DeckError('state file is not valid (missing "cards")');
  }
  for (const [id, c] of Object.entries(obj.cards)) {
    if (!Number.isInteger(c.box) || c.box < 1 || c.box > MAX_BOX) throw new DeckError(`state for ${id} has bad box`);
    parseDate(c.due);
  }
  return obj;
}

function parseState(text) {
  if (text.trim() === '') return emptyState();
  let obj;
  try { obj = JSON.parse(text); } catch (e) { throw new DeckError('state file is not valid JSON: ' + e.message); }
  return validateState(obj);
}

// Cards not in state are new (box 1, due immediately).
function dueCards(cards, state, today) {
  parseDate(today);
  return cards.filter((c) => {
    const s = state.cards[c.id];
    return !s || s.due <= today;
  });
}

function grade(state, id, correct, today) {
  const prev = state.cards[id];
  const box = correct ? Math.min(MAX_BOX, (prev ? prev.box : 1) + 1) : 1;
  // A first correct answer on a new card moves it to box 2.
  const due = correct ? addDays(today, INTERVALS[box - 1]) : today;
  state.cards[id] = { box, due, seen: (prev ? prev.seen : 0) + 1, last: today };
  return state.cards[id];
}

function prune(state, cards) {
  const ids = new Set(cards.map((c) => c.id));
  let removed = 0;
  for (const id of Object.keys(state.cards)) {
    if (!ids.has(id)) { delete state.cards[id]; removed++; }
  }
  return removed;
}

function stats(cards, state, today) {
  const boxes = Array(MAX_BOX).fill(0);
  let fresh = 0;
  for (const c of cards) {
    const s = state.cards[c.id];
    if (!s) fresh++; else boxes[s.box - 1]++;
  }
  return { total: cards.length, new: fresh, boxes, due: dueCards(cards, state, today).length };
}

function shuffle(arr, rand = Math.random) {
  const a = arr.slice();
  for (let i = a.length - 1; i > 0; i--) {
    const j = Math.floor(rand() * (i + 1));
    [a[i], a[j]] = [a[j], a[i]];
  }
  return a;
}

module.exports = { INTERVALS, MAX_BOX, DeckError, cardId, parseDeck, parseDate, addDays, parseState, emptyState, dueCards, grade, prune, stats, shuffle };
