#!/usr/bin/env node
import { readFileSync } from "node:fs";
import { parse, FORMATS } from "../src/parse.js";
import { shift, fix, validate, render } from "../src/chapters.js";
import { parseOffset, formatTime, ParseError } from "../src/time.js";

const USAGE = `Usage: chaptermark [options] [file]

Reads chapter markers from a file (or stdin when the file is "-" or omitted),
checks the YouTube chapter rules and prints description-ready lines.

Options:
  -f, --format <name>   auto (default), text, audacity, srt or cue
  -s, --shift <time>    move every chapter, e.g. -s 5, -s -1:30, -s +0:02
  -d, --duration <time> video length, to check the last chapter
      --fix             sort by time and add a 0:00 chapter if missing
      --intro-title <t> title for the added chapter (default "Intro")
  -c, --check           only validate, print no chapter lines
  -h, --help            show this help

Exit codes: 0 ok, 1 rules broken, 2 bad input or usage.`;

function fail(msg) {
  process.stderr.write(`chaptermark: ${msg}\n`);
  process.exit(2);
}

function parseArgs(argv) {
  const o = { format: "auto", shift: 0, duration: null, fix: false, intro: "Intro", check: false, file: null };
  const need = (i, name) => {
    if (i + 1 >= argv.length) fail(`${name} needs a value`);
    return argv[i + 1];
  };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    try {
      if (a === "-h" || a === "--help") { console.log(USAGE); process.exit(0); }
      else if (a === "-f" || a === "--format") { o.format = need(i++, a); if (!FORMATS.includes(o.format)) fail(`unknown format "${o.format}"`); }
      else if (a === "-s" || a === "--shift") o.shift = parseOffset(need(i++, a));
      else if (a === "-d" || a === "--duration") o.duration = parseOffset(need(i++, a));
      else if (a === "--fix") o.fix = true;
      else if (a === "--intro-title") o.intro = need(i++, a);
      else if (a === "-c" || a === "--check") o.check = true;
      else if (a !== "-" && a.startsWith("-")) fail(`unknown option ${a}\n\n${USAGE}`);
      else if (o.file !== null) fail("only one input file is accepted");
      else o.file = a;
    } catch (e) {
      if (e instanceof ParseError) fail(`${a}: ${e.message}`);
      throw e;
    }
  }
  return o;
}

const opts = parseArgs(process.argv.slice(2));
let input;
try {
  input = readFileSync(opts.file && opts.file !== "-" ? opts.file : 0, "utf8");
} catch (e) {
  fail(e.code === "ENOENT" ? `file not found: ${opts.file}` : `cannot read input: ${e.message}`);
}

let parsed;
try {
  parsed = parse(input, opts.format);
} catch (e) {
  if (e instanceof ParseError) fail(e.message);
  throw e;
}

let chapters = opts.shift ? shift(parsed.chapters, opts.shift) : parsed.chapters;
if (opts.fix) {
  const r = fix(chapters, opts.intro);
  chapters = r.chapters;
  r.notes.forEach((n) => process.stderr.write(`fixed: ${n}\n`));
}

const issues = validate(chapters, { duration: opts.duration });
for (const i of issues) process.stderr.write(`${i.level}: ${i.message}\n`);
const errors = issues.filter((i) => i.level === "error").length;

if (errors > 0) {
  process.stderr.write(`${errors} problem${errors === 1 ? "" : "s"} found, nothing printed\n`);
  process.exit(1);
}
if (!opts.check) console.log(render(chapters));
else process.stderr.write(`ok: ${chapters.length} chapters, last at ${formatTime(chapters[chapters.length - 1].time)}\n`);
