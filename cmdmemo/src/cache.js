import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

export function defaultDir(env = process.env) {
  if (env.CMDMEMO_DIR) return env.CMDMEMO_DIR;
  const base = env.XDG_CACHE_HOME || path.join(os.homedir(), '.cache');
  return path.join(base, 'cmdmemo');
}

// Build the cache key from everything that should change the output.
export function makeKey({ argv, cwd, envVars = {}, files = [] }) {
  const h = createHash('sha256');
  h.update(JSON.stringify({ argv, cwd, envVars }));
  for (const f of files) {
    let st;
    try {
      st = fs.statSync(f);
    } catch {
      throw new Error(`--watch file not found: ${f}`);
    }
    h.update(`\0${path.resolve(f)}:${st.size}:${Math.floor(st.mtimeMs)}`);
  }
  return h.digest('hex');
}

const entryPath = (dir, key) => path.join(dir, `${key}.json`);

export function load(dir, key, ttlSeconds, now = Date.now()) {
  let raw;
  try {
    raw = fs.readFileSync(entryPath(dir, key), 'utf8');
  } catch {
    return null;
  }
  let e;
  try {
    e = JSON.parse(raw);
  } catch {
    return null; // corrupt entry: treat as a miss
  }
  if (!e || typeof e.time !== 'number' || typeof e.stdout !== 'string') return null;
  if (ttlSeconds !== Infinity && (now - e.time) / 1000 > ttlSeconds) return null;
  return e;
}

export function save(dir, key, entry) {
  fs.mkdirSync(dir, { recursive: true });
  const p = entryPath(dir, key);
  const tmp = `${p}.${process.pid}.tmp`;
  fs.writeFileSync(tmp, JSON.stringify(entry));
  fs.renameSync(tmp, p); // atomic, so a concurrent reader never sees half a file
}

export function list(dir) {
  let names;
  try {
    names = fs.readdirSync(dir);
  } catch {
    return [];
  }
  const out = [];
  for (const n of names) {
    if (!n.endsWith('.json')) continue;
    try {
      const e = JSON.parse(fs.readFileSync(path.join(dir, n), 'utf8'));
      out.push({ key: n.slice(0, -5), ...e });
    } catch {
      out.push({ key: n.slice(0, -5), corrupt: true, time: 0, argv: [] });
    }
  }
  return out.sort((a, b) => b.time - a.time);
}

export function remove(dir, keys) {
  let n = 0;
  for (const k of keys) {
    try {
      fs.unlinkSync(entryPath(dir, k));
      n++;
    } catch { /* already gone */ }
  }
  return n;
}
