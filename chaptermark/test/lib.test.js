import test from "node:test";
import assert from "node:assert/strict";
import { parseClock, parseSeconds, parseOffset, formatTime } from "../src/time.js";
import { parse, detectFormat } from "../src/parse.js";
import { shift, fix, validate, render } from "../src/chapters.js";

const msgs = (ch, o) => validate(ch, o).filter((i) => i.level === "error").map((i) => i.message);
const mk = (...times) => times.map((t, i) => ({ time: t, title: `T${i}` }));

test("parseClock handles m:ss, h:mm:ss and fractions", () => {
  assert.equal(parseClock("1:05"), 65);
  assert.equal(parseClock("1:02:03"), 3723);
  assert.equal(parseClock("0:01.5"), 1.5);
  assert.equal(parseClock("0:01,25"), 1.25);
  assert.equal(parseClock("90:00"), 5400);
});
test("parseClock rejects bad input", () => {
  for (const bad of ["", "abc", "1:75", "1:61:00", "5", "1:2:3:4", "-1:00", "1::2"]) {
    assert.throws(() => parseClock(bad), /timestamp|range/, bad);
  }
});
test("parseSeconds and parseOffset", () => {
  assert.equal(parseSeconds("83.5"), 83.5);
  assert.throws(() => parseSeconds("1:00"));
  assert.throws(() => parseSeconds("-3"));
  assert.equal(parseOffset("-1:30"), -90);
  assert.equal(parseOffset("+10"), 10);
  assert.equal(parseOffset("2.5"), 2.5);
  assert.throws(() => parseOffset("-"));
  assert.throws(() => parseOffset("x"));
});
test("formatTime", () => {
  assert.equal(formatTime(0), "0:00");
  assert.equal(formatTime(59.6), "1:00");
  assert.equal(formatTime(3599), "59:59");
  assert.equal(formatTime(3600), "1:00:00");
  assert.equal(formatTime(36125), "10:02:05");
});

test("text parser accepts common list styles", () => {
  const { format, chapters } = parse("# my video\n0:00 Intro\n- 1:30 - Setup\n* [2:00] Demo\n(3:10): Wrap up\n\n4:00\n");
  assert.equal(format, "text");
  assert.deepEqual(chapters.map((c) => [c.time, c.title]), [[0, "Intro"], [90, "Setup"], [120, "Demo"], [190, "Wrap up"], [240, ""]]);
});
test("text parser handles CRLF and BOM", () => {
  const { chapters } = parse("﻿0:00 A\r\n0:20 B\r\n");
  assert.equal(chapters.length, 2);
  assert.equal(chapters[0].title, "A");
});
test("text parser reports the failing line", () => {
  assert.throws(() => parse("0:00 A\nIntro 1:00\n"), /line 2/);
  assert.throws(() => parse("0:00 A\n1:99 B\n"), /line 2.*range/);
});
test("empty input parses to no chapters", () => {
  assert.deepEqual(parse("").chapters, []);
  assert.deepEqual(parse("  \n# only comment\n").chapters, []);
});
test("audacity labels", () => {
  const txt = "0.000000\t0.000000\tIntro\n65.500000\t65.500000\tMain part\n\\\t100.0\t200.0\n";
  assert.equal(detectFormat(txt), "audacity");
  const { chapters } = parse(txt);
  assert.deepEqual(chapters.map((c) => [c.time, c.title]), [[0, "Intro"], [65.5, "Main part"]]);
});
test("audacity with a bad number fails", () => {
  assert.throws(() => parse("1.0\t2.0\tok\nx\ty\tz\n", "audacity"), /line 2/);
});
test("srt uses cue start and strips tags", () => {
  const srt = "1\n00:00:00,000 --> 00:00:04,000\n<i>Intro</i>\n\n2\n00:01:05,500 --> 00:01:09,000\nMain\npart\n";
  const { format, chapters } = parse(srt);
  assert.equal(format, "srt");
  assert.deepEqual(chapters.map((c) => [c.time, c.title]), [[0, "Intro"], [65.5, "Main part"]]);
});
test("srt block without time line fails", () => {
  assert.throws(() => parse("1\n00:00:00,000 --> 00:00:01,000\nA\n\n2\nno times\n", "srt"), /cue 2/);
});
test("cue sheet", () => {
  const cue = 'PERFORMER "x"\nTITLE "Album"\nFILE "a.wav" WAVE\n  TRACK 01 AUDIO\n    TITLE "One"\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    TITLE "Two"\n    INDEX 01 03:15:37\n';
  const { format, chapters } = parse(cue);
  assert.equal(format, "cue");
  assert.deepEqual(chapters.map((c) => c.title), ["One", "Two"]);
  assert.ok(Math.abs(chapters[1].time - (195 + 37 / 75)) < 1e-9);
});
test("cue sheet without INDEX 01 fails", () => {
  assert.throws(() => parse('TRACK 01 AUDIO\nTITLE "x"\nINDEX 00 00:00:00\nINDEX 01 \n', "cue"), /INDEX/);
});
test("unknown format is rejected", () => {
  assert.throws(() => parse("0:00 a", "mp3"), /unknown format/);
});

test("valid list passes", () => {
  assert.deepEqual(msgs(mk(0, 30, 90)), []);
});
test("fewer than three chapters", () => {
  assert.match(msgs(mk(0, 30))[0], /at least 3/);
});
test("empty list", () => {
  assert.deepEqual(msgs([]), ["no chapters found"]);
});
test("first chapter must be 0:00", () => {
  assert.ok(msgs(mk(5, 30, 90)).some((m) => /must start at 0:00/.test(m)));
});
test("short, duplicate and unordered chapters", () => {
  assert.ok(msgs(mk(0, 9, 60)).some((m) => /only 9s/.test(m)));
  assert.ok(msgs(mk(0, 10, 60)).length === 0);
  assert.ok(msgs(mk(0, 30, 30, 90)).some((m) => /both start/.test(m)));
  assert.ok(msgs(mk(0, 60, 30)).some((m) => /comes before/.test(m)));
});
test("missing title is an error, duplicate title a warning", () => {
  const ch = [{ time: 0, title: "A" }, { time: 30, title: " " }, { time: 60, title: "a" }];
  const issues = validate(ch);
  assert.ok(issues.some((i) => i.level === "error" && /no title/.test(i.message)));
  assert.ok(issues.some((i) => i.level === "warning" && /share the title/.test(i.message)));
});
test("duration checks the last chapter", () => {
  assert.ok(msgs(mk(0, 30, 95), { duration: 100 }).some((m) => /only 5s/.test(m)));
  assert.ok(msgs(mk(0, 30, 100), { duration: 100 }).some((m) => /at or after/.test(m)));
  assert.deepEqual(msgs(mk(0, 30, 60), { duration: 100 }), []);
});
test("shift moves chapters and negative result is reported", () => {
  const s = shift(mk(0, 30, 90), -10);
  assert.ok(msgs(s).some((m) => /before 0:00/.test(m)));
  assert.deepEqual(shift(mk(10, 40, 100), -10).map((c) => c.time), [0, 30, 90]);
});
test("fix sorts and adds intro", () => {
  const r = fix(mk(90, 20, 50), "Start");
  assert.deepEqual(r.chapters.map((c) => c.time), [0, 20, 50, 90]);
  assert.equal(r.chapters[0].title, "Start");
  assert.equal(r.notes.length, 2);
  assert.deepEqual(fix([]).chapters, []);
  assert.deepEqual(fix(mk(0, 20, 50)).notes, []);
});
test("render", () => {
  assert.equal(render([{ time: 0, title: "A" }, { time: 3700, title: "" }]), "0:00 A\n1:01:40");
});
