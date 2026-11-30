import { formatTime } from "./time.js";

export const MIN_CHAPTERS = 3;
export const MIN_LENGTH = 10;

/** Return a copy with every chapter moved by `offset` seconds. */
export function shift(chapters, offset) {
  return chapters.map((c) => ({ ...c, time: c.time + offset }));
}

/**
 * Optional repairs: sort by time, and add a first chapter at 0:00 if the
 * list starts later. Returns { chapters, notes }.
 */
export function fix(chapters, introTitle = "Intro") {
  const notes = [];
  const sorted = [...chapters].sort((a, b) => a.time - b.time);
  if (sorted.some((c, i) => c !== chapters[i])) notes.push("sorted chapters by time");
  if (sorted.length > 0 && Math.round(sorted[0].time) > 0) {
    sorted.unshift({ time: 0, title: introTitle, source: "added" });
    notes.push(`added "0:00 ${introTitle}" because the first chapter started later`);
  }
  return { chapters: sorted, notes };
}

/**
 * Check the rules YouTube applies before it shows chapters.
 * Returns an array of { level: "error" | "warning", message }.
 */
export function validate(chapters, { duration = null } = {}) {
  const issues = [];
  const err = (message) => issues.push({ level: "error", message });
  const warn = (message) => issues.push({ level: "warning", message });

  if (chapters.length === 0) {
    err("no chapters found");
    return issues;
  }
  if (chapters.length < MIN_CHAPTERS) {
    err(`YouTube needs at least ${MIN_CHAPTERS} chapters, found ${chapters.length}`);
  }
  chapters.forEach((c, i) => {
    if (c.time < 0) err(`chapter ${i + 1} ("${c.title}") would start before 0:00 after shifting`);
    if (c.title.trim() === "") err(`chapter ${i + 1} at ${formatTime(Math.max(0, c.time))} has no title`);
  });
  if (Math.round(chapters[0].time) !== 0) {
    err(`the first chapter must start at 0:00, but it starts at ${formatTime(Math.max(0, chapters[0].time))}`);
  }
  for (let i = 1; i < chapters.length; i++) {
    const a = Math.round(chapters[i - 1].time);
    const b = Math.round(chapters[i].time);
    if (b < a) {
      err(`chapter ${i + 1} (${formatTime(b)}) comes before chapter ${i} (${formatTime(a)}); use --fix or --sort order`);
    } else if (b === a) {
      err(`chapters ${i} and ${i + 1} both start at ${formatTime(a)}`);
    } else if (b - a < MIN_LENGTH) {
      err(`chapter ${i} ("${chapters[i - 1].title}") is only ${b - a}s long; chapters must be at least ${MIN_LENGTH}s`);
    }
  }
  if (duration !== null) {
    const last = chapters[chapters.length - 1];
    const t = Math.round(last.time);
    if (t >= Math.round(duration)) {
      err(`the last chapter starts at ${formatTime(t)}, at or after the video end (${formatTime(duration)})`);
    } else if (Math.round(duration) - t < MIN_LENGTH) {
      err(`the last chapter is only ${Math.round(duration) - t}s long; chapters must be at least ${MIN_LENGTH}s`);
    }
  }
  const seen = new Map();
  chapters.forEach((c, i) => {
    const key = c.title.trim().toLowerCase();
    if (key === "") return;
    if (seen.has(key)) warn(`chapters ${seen.get(key)} and ${i + 1} share the title "${c.title}"`);
    else seen.set(key, i + 1);
  });
  return issues;
}

export function render(chapters) {
  return chapters.map((c) => `${formatTime(c.time)} ${c.title}`.trimEnd()).join("\n");
}
