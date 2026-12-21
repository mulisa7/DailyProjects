#!/usr/bin/env node
'use strict';
const fs = require('fs');
const readline = require('readline');
const lib = require('./lib');

const USAGE = `usage: leitner <command> <deck> [options]

commands:
  study <deck>   quiz the cards that are due
  stats <deck>   show cards per box and how many are due
  check <deck>   report malformed or duplicate lines in the deck

options:
  --state FILE   state file (default: <deck>.state.json)
  --limit N      study at most N cards this session
  --today DATE   pretend today is DATE (YYYY-MM-DD)
  --shuffle      study in random order
  -h, --help     show this help

deck format: one "question :: answer" per line; # starts a comment.`;

function parseArgs(argv) {
  const opts = { shuffle: false };
  const pos = [];
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '-h' || a === '--help') opts.help = true;
    else if (a === '--shuffle') opts.shuffle = true;
    else if (a === '--state' || a === '--limit' || a === '--today') {
      const v = argv[++i];
      if (v === undefined) throw new lib.DeckError(`${a} needs a value`);
      opts[a.slice(2)] = v;
    } else if (a.startsWith('-')) throw new lib.DeckError(`unknown option ${a}`);
    else pos.push(a);
  }
  if (opts.limit !== undefined) {
    if (!/^\d+$/.test(opts.limit) || Number(opts.limit) < 1) throw new lib.DeckError('--limit must be a positive integer');
    opts.limit = Number(opts.limit);
  }
  return { opts, pos };
}

function todayStr() { return new Date().toISOString().slice(0, 10); }

function loadDeck(path) {
  let text;
  try { text = fs.readFileSync(path, 'utf8'); } catch (e) { throw new lib.DeckError(`cannot read deck ${path}: ${e.code || e.message}`); }
  return lib.parseDeck(text);
}

function loadState(path) {
  if (!fs.existsSync(path)) return lib.emptyState();
  return lib.parseState(fs.readFileSync(path, 'utf8'));
}

function saveState(path, state) {
  fs.writeFileSync(path + '.tmp', JSON.stringify(state, null, 2) + '\n');
  fs.renameSync(path + '.tmp', path);
}

// io: { out(str), ask(prompt) -> Promise<string|null> }  (null = end of input)
async function run(argv, io, rand = Math.random) {
  let parsed;
  try { parsed = parseArgs(argv); } catch (e) { io.out(`error: ${e.message}\n`); return 2; }
  const { opts, pos } = parsed;
  if (opts.help || pos.length === 0) { io.out(USAGE + '\n'); return opts.help ? 0 : 2; }
  const [cmd, deckPath] = pos;
  if (!['study', 'stats', 'check'].includes(cmd)) { io.out(`error: unknown command "${cmd}"\n${USAGE}\n`); return 2; }
  if (!deckPath || pos.length > 2) { io.out('error: expected exactly one deck file\n'); return 2; }
  try {
    const today = opts.today || todayStr();
    lib.parseDate(today);
    const { cards, problems } = loadDeck(deckPath);
    if (cmd === 'check') {
      for (const p of problems) io.out(`${deckPath}:${p.line}: ${p.message}\n`);
      io.out(`${cards.length} valid card(s), ${problems.length} problem(s)\n`);
      return problems.length ? 1 : 0;
    }
    if (problems.length) io.out(`warning: ${problems.length} line(s) skipped (run "check" for details)\n`);
    if (cards.length === 0) { io.out('error: the deck has no cards\n'); return 1; }
    const statePath = opts.state || deckPath + '.state.json';
    const state = loadState(statePath);
    if (cmd === 'stats') {
      const s = lib.stats(cards, state, today);
      io.out(`cards: ${s.total}  new: ${s.new}  due today: ${s.due}\n`);
      s.boxes.forEach((n, i) => io.out(`box ${i + 1} (every ${lib.INTERVALS[i]}d): ${n}\n`));
      return 0;
    }
    let queue = lib.dueCards(cards, state, today);
    if (opts.shuffle) queue = lib.shuffle(queue, rand);
    if (opts.limit) queue = queue.slice(0, opts.limit);
    if (queue.length === 0) { io.out('Nothing due today.\n'); return 0; }
    let right = 0, wrong = 0, quit = false;
    const retry = [];
    for (const card of queue) {
      io.out(`\nQ: ${card.front}\n`);
      const a = await io.ask('(enter to reveal, q to quit) ');
      if (a === null || a.trim().toLowerCase() === 'q') { quit = true; break; }
      io.out(`A: ${card.back}\n`);
      let ans;
      for (;;) {
        ans = await io.ask('right? [y/n/q] ');
        if (ans === null) { ans = 'q'; break; }
        ans = ans.trim().toLowerCase();
        if (['y', 'n', 'q'].includes(ans)) break;
        io.out('please answer y, n or q\n');
      }
      if (ans === 'q') { quit = true; break; }
      if (ans === 'y') { lib.grade(state, card.id, true, today); right++; }
      else { lib.grade(state, card.id, false, today); wrong++; retry.push(card); }
      saveState(statePath, state);
    }
    io.out(`\nSession${quit ? ' (stopped early)' : ''}: ${right} right, ${wrong} wrong.\n`);
    if (retry.length) io.out(`${retry.length} missed card(s) stay due; they come back next session.\n`);
    return 0;
  } catch (e) {
    if (e instanceof lib.DeckError) { io.out(`error: ${e.message}\n`); return 1; }
    throw e;
  }
}

if (require.main === module) {
  const rl = readline.createInterface({ input: process.stdin, output: process.stdout, terminal: false });
  const lines = [];
  let ended = false, waiter = null;
  rl.on('line', (l) => { if (waiter) { const w = waiter; waiter = null; w(l); } else lines.push(l); });
  rl.on('close', () => { ended = true; if (waiter) { const w = waiter; waiter = null; w(null); } });
  const io = {
    out: (s) => process.stdout.write(s),
    ask: (p) => { process.stdout.write(p); return new Promise((res) => { if (lines.length) res(lines.shift()); else if (ended) res(null); else waiter = res; }); },
  };
  run(process.argv.slice(2), io).then((c) => { rl.close(); process.exitCode = c; });
}

module.exports = { run, parseArgs };
