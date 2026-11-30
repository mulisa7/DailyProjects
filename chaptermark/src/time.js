// Time parsing and formatting helpers. All values are seconds (numbers).

export class ParseError extends Error {}

/** Parse "m:ss", "h:mm:ss" with optional fraction ("1:02.5", "1:02,5"). */
export function parseClock(text) {
  const m = /^(\d+)(?::(\d{1,2}))(?::(\d{1,2}))?(?:[.,](\d+))?$/.exec(String(text).trim());
  if (!m) throw new ParseError(`not a timestamp: "${text}"`);
  let h = 0, min, sec;
  if (m[3] !== undefined) {
    h = Number(m[1]); min = Number(m[2]); sec = Number(m[3]);
    if (min > 59) throw new ParseError(`minutes out of range in "${text}"`);
  } else {
    min = Number(m[1]); sec = Number(m[2]);
  }
  if (sec > 59) throw new ParseError(`seconds out of range in "${text}"`);
  const frac = m[4] ? Number("0." + m[4]) : 0;
  return h * 3600 + min * 60 + sec + frac;
}

/** Parse a plain number of seconds such as "83.5". */
export function parseSeconds(text) {
  const t = String(text).trim();
  if (!/^\d+(?:[.,]\d+)?$/.test(t)) throw new ParseError(`not a number of seconds: "${text}"`);
  return Number(t.replace(",", "."));
}

/** Parse an offset for --shift / --duration: "30", "-1:05", "+0:10", "1.5". */
export function parseOffset(text) {
  const t = String(text).trim();
  const sign = t.startsWith("-") ? -1 : 1;
  const body = t.replace(/^[+-]/, "");
  if (body === "") throw new ParseError(`empty offset`);
  return sign * (body.includes(":") ? parseClock(body) : parseSeconds(body));
}

/** Format as YouTube expects: m:ss below an hour, h:mm:ss from an hour up. */
export function formatTime(seconds) {
  const total = Math.round(seconds);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const ss = String(s).padStart(2, "0");
  if (h > 0) return `${h}:${String(m).padStart(2, "0")}:${ss}`;
  return `${m}:${ss}`;
}
