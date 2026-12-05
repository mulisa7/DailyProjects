import { spawnSync } from 'node:child_process';
import { defaultDir, makeKey, load, save, list, remove } from './cache.js';
import { parseArgs, USAGE } from './args.js';
import { formatAge } from './duration.js';

const MAX_BUFFER = 64 * 1024 * 1024;

export function main(argv, { env = process.env, cwd = process.cwd(), now = Date.now, out, err } = {}) {
  out = out || ((s) => process.stdout.write(s));
  err = err || ((s) => process.stderr.write(s));
  let o;
  try {
    o = parseArgs(argv);
  } catch (e) {
    err(`cmdmemo: ${e.message}\n`);
    return 2;
  }
  if (o.help) { out(USAGE); return 0; }
  const dir = defaultDir(env);

  if (o.mode === 'list') {
    const entries = list(dir);
    if (entries.length === 0) { out('cache is empty\n'); return 0; }
    for (const e of entries) {
      if (e.corrupt) { out(`${e.key.slice(0, 8)}  (unreadable entry)\n`); continue; }
      const age = formatAge((now() - e.time) / 1000);
      out(`${e.key.slice(0, 8)}  ${age.padStart(4)} old  exit ${e.status}  ${e.argv.join(' ')}\n`);
    }
    return 0;
  }
  if (o.mode === 'clear') {
    const n = remove(dir, list(dir).map((e) => e.key));
    out(`removed ${n} ${n === 1 ? 'entry' : 'entries'}\n`);
    return 0;
  }
  if (o.mode === 'prune') {
    const old = list(dir).filter((e) => e.corrupt || (now() - e.time) / 1000 > o.ttl);
    const n = remove(dir, old.map((e) => e.key));
    out(`removed ${n} ${n === 1 ? 'entry' : 'entries'}\n`);
    return 0;
  }

  const envVars = {};
  for (const name of o.env) envVars[name] = env[name] ?? null;
  let key;
  try {
    key = makeKey({ argv: o.command, cwd, envVars, files: o.watch });
  } catch (e) {
    err(`cmdmemo: ${e.message}\n`);
    return 2;
  }

  if (!o.refresh) {
    const hit = load(dir, key, o.ttl, now());
    if (hit) {
      if (o.verbose) err(`cmdmemo: cached (${formatAge((now() - hit.time) / 1000)} old)\n`);
      out(hit.stdout);
      if (hit.stderr) err(hit.stderr);
      return hit.status;
    }
  }

  const r = spawnSync(o.command[0], o.command.slice(1), {
    cwd, env, encoding: 'utf8', maxBuffer: MAX_BUFFER, stdio: ['ignore', 'pipe', 'pipe'],
  });
  if (r.error) {
    err(`cmdmemo: cannot run "${o.command[0]}": ${r.error.code === 'ENOENT' ? 'command not found' : r.error.message}\n`);
    return 127;
  }
  const status = r.status === null ? 128 + (signalNumber(r.signal) || 0) : r.status;
  if (o.verbose) err('cmdmemo: fresh run\n');
  out(r.stdout);
  if (r.stderr) err(r.stderr);

  if (status === 0 || o.cacheFailures) {
    try {
      save(dir, key, { time: now(), argv: o.command, cwd, status, stdout: r.stdout, stderr: r.stderr });
    } catch (e) {
      err(`cmdmemo: warning: could not write cache: ${e.message}\n`);
    }
  }
  return status;
}

function signalNumber(sig) {
  const map = { SIGHUP: 1, SIGINT: 2, SIGQUIT: 3, SIGABRT: 6, SIGKILL: 9, SIGSEGV: 11, SIGPIPE: 13, SIGALRM: 14, SIGTERM: 15 };
  return map[sig];
}
