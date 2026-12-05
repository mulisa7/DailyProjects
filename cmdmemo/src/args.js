import { parseDuration } from './duration.js';

export const USAGE = `usage: cmdmemo [options] -- COMMAND [ARGS...]
       cmdmemo --list | --clear | --prune [--ttl DURATION]

options:
  --ttl DURATION      how long a result stays fresh (default 10m; e.g. 30s, 2h, 1d)
  --watch FILE        also key on FILE's size and mtime (repeatable)
  --env NAME          also key on the value of an environment variable (repeatable)
  --cache-failures    cache non-zero exits too (default: only exit 0 is cached)
  --refresh           run the command and overwrite the cached result
  --verbose           say on stderr whether the result was cached or fresh
  --list              show cached entries
  --clear             delete all cached entries
  --prune             delete entries older than --ttl
  -h, --help          show this help
`;

export function parseArgs(argv) {
  const o = {
    ttl: 600, watch: [], env: [], cacheFailures: false, refresh: false,
    verbose: false, mode: 'run', command: [], help: false,
  };
  let i = 0;
  const need = (flag) => {
    if (i + 1 >= argv.length) throw new Error(`${flag} needs a value`);
    return argv[++i];
  };
  for (; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--') {
      o.command = argv.slice(i + 1);
      break;
    }
    switch (a) {
      case '--ttl': o.ttl = parseDuration(need(a)); break;
      case '--watch': o.watch.push(need(a)); break;
      case '--env': o.env.push(need(a)); break;
      case '--cache-failures': o.cacheFailures = true; break;
      case '--refresh': o.refresh = true; break;
      case '--verbose': o.verbose = true; break;
      case '--list': o.mode = 'list'; break;
      case '--clear': o.mode = 'clear'; break;
      case '--prune': o.mode = 'prune'; break;
      case '-h': case '--help': o.help = true; break;
      default:
        if (a.startsWith('-')) throw new Error(`unknown option ${a} (put the command after --)`);
        // First bare word starts the command, so `cmdmemo ls -l` works too.
        o.command = argv.slice(i);
        i = argv.length;
    }
  }
  if (o.mode === 'run' && !o.help && o.command.length === 0) {
    throw new Error('no command given (usage: cmdmemo [options] -- COMMAND [ARGS...])');
  }
  return o;
}
