import { ParseError, parseClock, parseSeconds } from "./time.js";

export const FORMATS = ["auto", "text", "audacity", "srt", "cue"];

/** Guess the input format from the content. */
export function detectFormat(input) {
  if (input.includes("-->")) return "srt";
  if (/^\s*INDEX\s+01\s/im.test(input)) return "cue";
  const lines = input.split(/\r?\n/).filter((l) => l.trim() !== "");
  if (
    lines.length > 0 &&
    lines.every((l) => /^\\/.test(l) || /^\s*\d+(?:[.,]\d+)?\t\d+(?:[.,]\d+)?(?:\t|$)/.test(l))
  ) {
    return "audacity";
  }
  return "text";
}

export function parse(input, format = "auto") {
  if (!FORMATS.includes(format)) throw new ParseError(`unknown format "${format}"`);
  const clean = input.replace(/^﻿/, "");
  const fmt = format === "auto" ? detectFormat(clean) : format;
  const chapters = { text: parseText, audacity: parseAudacity, srt: parseSrt, cue: parseCue }[fmt](clean);
  return { format: fmt, chapters };
}

const TEXT_LINE =
  /^\s*(?:[-*•]\s+)?[\[(]?(\d+(?::\d{1,2}){1,2}(?:[.,]\d+)?)[\])]?\s*(?:[-–—:|]\s*)?(.*?)\s*$/;

function parseText(input) {
  const out = [];
  input.split(/\r?\n/).forEach((raw, i) => {
    const line = raw.trim();
    if (line === "" || line.startsWith("#")) return;
    const m = TEXT_LINE.exec(line);
    if (!m) throw new ParseError(`line ${i + 1}: no timestamp at the start of "${line}"`);
    try {
      out.push({ time: parseClock(m[1]), title: m[2], source: `line ${i + 1}` });
    } catch (e) {
      throw new ParseError(`line ${i + 1}: ${e.message}`);
    }
  });
  return out;
}

function parseAudacity(input) {
  const out = [];
  input.split(/\r?\n/).forEach((raw, i) => {
    if (raw.trim() === "" || raw.startsWith("\\")) return;
    const parts = raw.split("\t");
    if (parts.length < 2) throw new ParseError(`line ${i + 1}: expected tab separated start, end, label`);
    try {
      out.push({ time: parseSeconds(parts[0]), title: (parts[2] ?? "").trim(), source: `line ${i + 1}` });
    } catch (e) {
      throw new ParseError(`line ${i + 1}: ${e.message}`);
    }
  });
  return out;
}

function parseSrt(input) {
  const out = [];
  const blocks = input.split(/\r?\n\s*\r?\n/);
  blocks.forEach((block, n) => {
    const lines = block.split(/\r?\n/).filter((l) => l.trim() !== "");
    if (lines.length === 0) return;
    const at = lines.findIndex((l) => l.includes("-->"));
    if (at === -1) throw new ParseError(`cue ${n + 1}: no "-->" time line`);
    const start = lines[at].split("-->")[0].trim();
    let time;
    try {
      time = parseClock(start);
    } catch (e) {
      throw new ParseError(`cue ${n + 1}: ${e.message}`);
    }
    const title = lines.slice(at + 1).join(" ").replace(/<[^>]+>/g, "").replace(/\s+/g, " ").trim();
    out.push({ time, title, source: `cue ${n + 1}` });
  });
  return out;
}

function parseCue(input) {
  const out = [];
  let current = null;
  input.split(/\r?\n/).forEach((raw, i) => {
    const line = raw.trim();
    if (/^TRACK\s/i.test(line)) {
      current = { title: "", time: null, source: `track starting line ${i + 1}` };
      out.push(current);
    } else if (current && /^TITLE\s/i.test(line)) {
      current.title = line.replace(/^TITLE\s+/i, "").replace(/^"(.*)"$/, "$1").trim();
    } else if (current && /^INDEX\s+01\s/i.test(line)) {
      const m = /^INDEX\s+01\s+(\d+):(\d{2}):(\d{2})$/i.exec(line);
      if (!m) throw new ParseError(`line ${i + 1}: bad INDEX time "${line}"`);
      if (Number(m[2]) > 59 || Number(m[3]) > 74) throw new ParseError(`line ${i + 1}: INDEX time out of range`);
      current.time = Number(m[1]) * 60 + Number(m[2]) + Number(m[3]) / 75;
    }
  });
  for (const c of out) {
    if (c.time === null) throw new ParseError(`${c.source}: no INDEX 01 found`);
  }
  return out;
}
