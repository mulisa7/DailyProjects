# portwho

## The problem

"Address already in use" is one of the most searched errors there is, and the usual answers are `lsof -i :PORT`, `ss -ltnp | grep ...` or `netstat -aon | findstr`. They work, but the output is wide and the flags are easy to forget. Worse, they tell you the process name (`node`, `python3`) and not which project it belongs to, which is what you actually need when three dev servers are running.

## The solution

`portwho` reads Linux `/proc` directly and prints one table: port, protocol, address, PID, process name and the process's working directory. That folder is usually enough to tell which project left a server running.

## Features

- Lists listening TCP sockets (IPv4 and IPv6) and bound UDP sockets
- Filter by one or more ports; exit code 1 when the port is free, so it can be used in scripts
- `--tcp` / `--udp` filters, `-l` for the full command line, `--json` for scripts
- Warns when a socket has no visible owner (another user's process)
- No dependencies, standard library only

## Install

Needs Rust (stable, 2021 edition) and Linux.

```
cd portwho
cargo build --release
./target/release/portwho --help
```

## Usage

```
portwho                 # everything that is listening
portwho 3000 8080       # only these ports
portwho 8080 -l         # include the full command line
portwho --udp           # UDP only
portwho --json 5432     # machine readable
```

Example:

```
PORT   PROTO ADDRESS                  PID     PROCESS          FOLDER
8765   tcp   0.0.0.0                  1032    python3          /home/me/site
```

Exit codes: 0 something matched, 1 the requested port(s) are free or nothing is listening, 2 bad arguments or no usable `/proc`.

## Configuration

None. The hidden `--proc DIR` option points it at another /proc-shaped directory; the tests use it with a fake tree.

## Project structure

```
src/lib.rs      parsing /proc/net/*, mapping socket inodes to processes, rendering
src/main.rs     argument handling and exit codes
tests/cli.rs    unit and end-to-end tests against a fake /proc tree
```

## Tests

```
cd portwho
cargo test
```

The tests build a fake /proc with IPv4, IPv6 and UDP tables, two owning processes, an unreadable process and malformed rows. One smoke test opens a real listener and checks portwho finds its own process.

## Limitations

- Linux only. macOS and Windows have no /proc; they are not supported.
- Only shows owners you can read. Other users' sockets appear as "(not visible)" unless you run as root.
- Does not look inside other network namespaces, so it will not see a container's ports unless run inside it.
- Shows the first owner only in the table when a socket is shared by several processes (the JSON output lists all).
- Does not kill processes. That is deliberate; use the PID it prints.
- Tested on one Linux machine with a real listener; not tested on other distributions or kernels, or with IPv6 sockets on a real system (only fixture data).

## Future improvements

- Show the git repository root of the working directory
- A `--kill` option with a confirmation prompt
- macOS support through `lsof` output parsing
