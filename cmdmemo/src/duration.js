// Parse durations like "90", "30s", "10m", "2h", "1d", "1h30m".
const UNITS = { s: 1, m: 60, h: 3600, d: 86400 };

export function parseDuration(text) {
  if (typeof text !== 'string' || text.trim() === '') {
    throw new Error('duration is empty');
  }
  const s = text.trim().toLowerCase();
  if (/^\d+$/.test(s)) return Number(s);
  if (!/^(\d+[smhd])+$/.test(s)) {
    throw new Error(`cannot read duration "${text}" (use e.g. 90, 30s, 10m, 2h, 1d, 1h30m)`);
  }
  let total = 0;
  for (const [, n, u] of s.matchAll(/(\d+)([smhd])/g)) total += Number(n) * UNITS[u];
  return total;
}

export function formatAge(seconds) {
  if (seconds < 0) seconds = 0;
  if (seconds < 60) return `${Math.floor(seconds)}s`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)}h`;
  return `${Math.floor(seconds / 86400)}d`;
}
