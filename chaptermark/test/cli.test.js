import test from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { writeFileSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const bin = new URL("../bin/chaptermark.js", import.meta.url).pathname;
const run = (args, input = "") => spawnSync(process.execPath, [bin, ...args], { input, encoding: "utf8" });

test("prints clean lines from stdin", () => {
  const r = run([], "0:00 - Intro\n0:30 Two\n1:30 Three\n");
  assert.equal(r.status, 0);
  assert.equal(r.stdout, "0:00 Intro\n0:30 Two\n1:30 Three\n");
});
test("broken rules give exit 1 and no stdout", () => {
  const r = run([], "0:05 A\n0:30 B\n1:30 C\n");
  assert.equal(r.status, 1);
  assert.equal(r.stdout, "");
  assert.match(r.stderr, /must start at 0:00/);
});
test("--fix repairs and prints", () => {
  const r = run(["--fix"], "1:30 C\n0:30 B\n0:50 A\n");
  assert.equal(r.status, 0);
  assert.equal(r.stdout, "0:00 Intro\n0:30 B\n0:50 A\n1:30 C\n");
});
test("--shift and --duration", () => {
  const r = run(["-s", "-0:05", "-d", "2:00"], "0:05 A\n0:35 B\n1:35 C\n");
  assert.equal(r.status, 0);
  assert.match(r.stdout, /^0:00 A\n0:30 B\n1:30 C\n$/);
  assert.equal(run(["-d", "1:35"], "0:00 A\n0:35 B\n1:35 C\n").status, 1);
});
test("--check prints no chapter lines", () => {
  const r = run(["--check"], "0:00 A\n0:35 B\n1:35 C\n");
  assert.equal(r.status, 0);
  assert.equal(r.stdout, "");
  assert.match(r.stderr, /ok: 3 chapters/);
});
test("empty input is a rules error, not a crash", () => {
  const r = run([], "");
  assert.equal(r.status, 1);
  assert.match(r.stderr, /no chapters found/);
});
test("bad input gives exit 2 with line number", () => {
  const r = run([], "0:00 A\nnope\n");
  assert.equal(r.status, 2);
  assert.match(r.stderr, /line 2/);
});
test("usage errors", () => {
  assert.equal(run(["--bogus"]).status, 2);
  assert.equal(run(["--shift"]).status, 2);
  assert.equal(run(["--shift", "abc"]).status, 2);
  assert.equal(run(["--format", "zip"]).status, 2);
  assert.equal(run(["a.txt", "b.txt"]).status, 2);
  assert.match(run(["/no/such/file.txt"]).stderr, /file not found/);
  assert.equal(run(["--help"]).status, 0);
});
test("reads a file argument and explicit format", () => {
  const dir = mkdtempSync(join(tmpdir(), "cm-"));
  try {
    const f = join(dir, "labels.txt");
    writeFileSync(f, "0.0\t0.0\tIntro\n30.4\t30.4\tTwo\n95\t95\tThree\n");
    const r = run(["-f", "audacity", f]);
    assert.equal(r.status, 0);
    assert.equal(r.stdout, "0:00 Intro\n0:30 Two\n1:35 Three\n");
  } finally {
    rmSync(dir, { recursive: true });
  }
});
