//! Lookup logic for exitwhy. Pure functions, no I/O.

#[derive(Debug, PartialEq, Clone)]
pub struct Meaning {
    pub source: String,
    pub text: String,
}

#[derive(Debug, PartialEq)]
pub struct Explanation {
    /// The code as the user typed it.
    pub input: String,
    /// The value after reduction to what a POSIX shell can see (0..=255).
    pub code: u8,
    pub notes: Vec<String>,
    pub meanings: Vec<Meaning>,
}

pub const TOOLS: &[&str] = &[
    "curl", "rsync", "grep", "diff", "ssh", "git", "timeout", "make", "docker", "python", "node",
];

const SIGNALS: &[(u8, &str, &str)] = &[
    (1, "SIGHUP", "terminal closed or controlling process hung up"),
    (2, "SIGINT", "interrupted, usually Ctrl+C"),
    (3, "SIGQUIT", "quit, usually Ctrl+Backslash; may leave a core dump"),
    (4, "SIGILL", "illegal CPU instruction"),
    (5, "SIGTRAP", "trace or breakpoint trap"),
    (6, "SIGABRT", "abort(); often a failed assertion or a detected heap corruption"),
    (7, "SIGBUS", "bus error; bad memory access or a truncated mmap'd file"),
    (8, "SIGFPE", "arithmetic error such as integer divide by zero"),
    (9, "SIGKILL", "killed and cannot be caught; commonly the Linux OOM killer, `kill -9`, or a container memory limit"),
    (10, "SIGUSR1", "user-defined signal 1 (Linux numbering)"),
    (11, "SIGSEGV", "segmentation fault; invalid memory access"),
    (12, "SIGUSR2", "user-defined signal 2 (Linux numbering)"),
    (13, "SIGPIPE", "wrote to a pipe or socket whose reader went away"),
    (14, "SIGALRM", "alarm clock timer expired"),
    (15, "SIGTERM", "asked to terminate; normal `kill`, service stop or container stop"),
    (24, "SIGXCPU", "CPU time limit exceeded"),
    (25, "SIGXFSZ", "file size limit exceeded"),
    (31, "SIGSYS", "bad system call; often a seccomp filter denying a call"),
];

fn sig(n: u8) -> Option<(&'static str, &'static str)> {
    SIGNALS.iter().find(|s| s.0 == n).map(|s| (s.1, s.2))
}

const SYSEXITS: &[(u8, &str, &str)] = &[
    (64, "EX_USAGE", "command line usage error"),
    (65, "EX_DATAERR", "input data was incorrect"),
    (66, "EX_NOINPUT", "an input file did not exist or was not readable"),
    (67, "EX_NOUSER", "addressee unknown"),
    (68, "EX_NOHOST", "host name unknown"),
    (69, "EX_UNAVAILABLE", "a required service is unavailable"),
    (70, "EX_SOFTWARE", "internal software error"),
    (71, "EX_OSERR", "operating system error such as fork failing"),
    (72, "EX_OSFILE", "a system file is missing or malformed"),
    (73, "EX_CANTCREAT", "cannot create the output file"),
    (74, "EX_IOERR", "I/O error"),
    (75, "EX_TEMPFAIL", "temporary failure; retrying may work"),
    (76, "EX_PROTOCOL", "remote system returned something invalid in a protocol exchange"),
    (77, "EX_NOPERM", "permission denied"),
    (78, "EX_CONFIG", "configuration error"),
];

fn m(source: &str, text: &str) -> Meaning {
    Meaning { source: source.to_string(), text: text.to_string() }
}

fn tool_meaning(tool: &str, code: u8) -> Option<&'static str> {
    Some(match (tool, code) {
        ("curl", 1) => "unsupported protocol",
        ("curl", 2) => "failed to initialise",
        ("curl", 3) => "URL is malformed",
        ("curl", 6) => "could not resolve host (DNS)",
        ("curl", 7) => "failed to connect to host or proxy",
        ("curl", 22) => "HTTP error status with --fail (400 or above)",
        ("curl", 23) => "write error; cannot save the output",
        ("curl", 28) => "operation timed out",
        ("curl", 35) => "TLS handshake failed",
        ("curl", 52) => "server returned an empty reply",
        ("curl", 56) => "failure receiving network data (connection reset)",
        ("curl", 60) => "TLS certificate could not be verified",
        ("rsync", 1) => "syntax or usage error",
        ("rsync", 2) => "protocol incompatibility",
        ("rsync", 3) => "errors selecting input/output files or directories",
        ("rsync", 5) => "error starting client-server protocol",
        ("rsync", 10) => "error in socket I/O",
        ("rsync", 11) => "error in file I/O (disk full or permissions)",
        ("rsync", 12) => "error in the data stream",
        ("rsync", 23) => "partial transfer due to error; some files could not be read",
        ("rsync", 24) => "partial transfer; source files vanished while running",
        ("rsync", 30) => "timeout in data send or receive",
        ("rsync", 35) => "timeout waiting for daemon connection",
        ("grep", 1) => "no lines matched (not an error)",
        ("grep", 2) => "an error occurred, such as an unreadable file or a bad pattern",
        ("diff", 1) => "the inputs differ (not an error)",
        ("diff", 2) => "trouble, such as a missing file",
        ("ssh", 255) => "ssh itself failed (connection, auth or config); any other value is the remote command's status",
        ("git", 1) => "generic failure, or a command such as `git diff --exit-code` found differences",
        ("git", 128) => "fatal error, for example not a repository or unreachable remote",
        ("git", 129) => "usage error; bad option or arguments",
        ("timeout", 124) => "the command timed out",
        ("timeout", 125) => "timeout itself failed",
        ("timeout", 126) => "the command was found but could not be run",
        ("timeout", 127) => "the command was not found",
        ("timeout", 137) => "the command was killed with SIGKILL (timeout -k)",
        ("make", 1) => "`make -q` says something needs rebuilding",
        ("make", 2) => "an error occurred; a recipe failed or the makefile is broken",
        ("docker", 125) => "the docker daemon itself failed (bad flag, daemon error)",
        ("docker", 126) => "the container command could not be invoked (not executable)",
        ("docker", 127) => "the container command was not found",
        ("docker", 137) => "container killed with SIGKILL; often out of memory or `docker kill`",
        ("docker", 139) => "container process segfaulted",
        ("docker", 143) => "container stopped with SIGTERM",
        ("python", 1) => "uncaught exception, or sys.exit(1)",
        ("python", 2) => "command line misuse (argparse) or interpreter usage error",
        ("node", 1) => "uncaught fatal exception",
        ("node", 7) => "internal exception handler itself threw",
        ("node", 9) => "invalid argument to node",
        ("node", 12) => "invalid debug argument",
        _ => return None,
    })
}

/// Parse "137", "0x89", "-1", "256" or a big Windows status like "3221225477".
pub fn parse_code(s: &str) -> Result<i64, String> {
    let t = s.trim();
    if t.is_empty() {
        return Err("empty value".to_string());
    }
    let (neg, body) = match t.strip_prefix('-') {
        Some(rest) => (true, rest),
        None => (false, t),
    };
    let v = if let Some(h) = body.strip_prefix("0x").or_else(|| body.strip_prefix("0X")) {
        i64::from_str_radix(h, 16)
    } else {
        body.parse::<i64>()
    }
    .map_err(|_| format!("'{}' is not a number (try 137, 0x89 or -1)", s))?;
    Ok(if neg { -v } else { v })
}

fn windows_status(v: i64) -> Option<(&'static str, &'static str)> {
    Some(match v as u64 & 0xFFFF_FFFF {
        0xC000_0005 if v >= 0 => ("STATUS_ACCESS_VIOLATION", "invalid memory access, the Windows segfault"),
        0xC000_0135 if v >= 0 => ("STATUS_DLL_NOT_FOUND", "a required DLL was not found"),
        0xC000_013A if v >= 0 => ("STATUS_CONTROL_C_EXIT", "terminated by Ctrl+C"),
        0xC000_00FD if v >= 0 => ("STATUS_STACK_OVERFLOW", "stack overflow"),
        0xC000_0409 if v >= 0 => ("STATUS_STACK_BUFFER_OVERRUN", "fast-fail; a stack check or abort() fired"),
        0xC000_0142 if v >= 0 => ("STATUS_DLL_INIT_FAILED", "a DLL failed to initialise"),
        _ => return None,
    })
}

pub fn explain(input: &str, tool: Option<&str>) -> Result<Explanation, String> {
    if let Some(t) = tool {
        if !TOOLS.contains(&t) {
            return Err(format!("unknown tool '{}'; known tools: {}", t, TOOLS.join(", ")));
        }
    }
    let v = parse_code(input)?;
    let mut notes = Vec::new();
    let mut meanings = Vec::new();

    if let Some((name, text)) = windows_status(v) {
        meanings.push(m("windows", &format!("{}: {}", name, text)));
        notes.push("This is a Windows NTSTATUS value; it does not fit in a POSIX exit status.".to_string());
    }

    let code = v.rem_euclid(256) as u8;
    if !(0..=255).contains(&v) && meanings.is_empty() {
        notes.push(format!(
            "{} is outside 0-255; a POSIX shell sees it as {} (value mod 256).",
            v, code
        ));
        if v == -1 {
            notes.push("-1 usually means exit(-1) or a failed call whose result was returned directly.".to_string());
        }
    }
    let reduced = !(0..=255).contains(&v);
    if meanings.is_empty() || !reduced {
        match code {
            0 => meanings.push(m("posix", "success")),
            1 => meanings.push(m("bash", "general failure; the catch-all used by most programs")),
            2 => meanings.push(m("bash", "misuse of a shell builtin or bad command line usage")),
            126 => meanings.push(m("bash", "command found but not executable (permissions or wrong file type)")),
            127 => meanings.push(m("bash", "command not found (check PATH and spelling)")),
            128 => meanings.push(m("bash", "invalid argument to exit")),
            255 => meanings.push(m("bash", "exit status out of range, or the program returned -1")),
            _ => {}
        }
        if code > 128 && code < 255 {
            let n = code - 128;
            match sig(n) {
                Some((name, text)) => meanings.push(m(
                    "signal",
                    &format!("128 + {} = {}: {}", n, name, text),
                )),
                None => meanings.push(m(
                    "signal",
                    &format!("128 + {}: signal {} (no common name; see `kill -l`)", n, n),
                )),
            }
            notes.push(format!(
                "Shells report death-by-signal as 128 + signal number; a program may also exit({}) on its own.",
                code
            ));
        }
        if let Some(s) = SYSEXITS.iter().find(|s| s.0 == code) {
            meanings.push(m("sysexits", &format!("{}: {}", s.1, s.2)));
            notes.push("64-78 are only meaningful for programs that follow sysexits.h.".to_string());
        }
    }

    if let Some(t) = tool {
        match tool_meaning(t, code) {
            Some(text) => meanings.push(m(t, text)),
            None => notes.push(format!("No specific entry for {} with code {}.", t, code)),
        }
    }
    if meanings.is_empty() {
        notes.push(format!(
            "{} has no standard meaning; it is application-defined. Check the program's documentation.",
            code
        ));
    }
    Ok(Explanation { input: input.trim().to_string(), code, notes, meanings })
}

fn esc(s: &str) -> String {
    let mut o = String::new();
    for c in s.chars() {
        match c {
            '"' => o.push_str("\\\""),
            '\\' => o.push_str("\\\\"),
            '\n' => o.push_str("\\n"),
            c if (c as u32) < 0x20 => o.push_str(&format!("\\u{:04x}", c as u32)),
            c => o.push(c),
        }
    }
    o
}

pub fn render_text(e: &Explanation) -> String {
    let mut s = if e.input == e.code.to_string() {
        format!("exit {}\n", e.code)
    } else {
        format!("exit {} (read as {})\n", e.input, e.code)
    };
    for x in &e.meanings {
        s.push_str(&format!("  [{}] {}\n", x.source, x.text));
    }
    for n in &e.notes {
        s.push_str(&format!("  note: {}\n", n));
    }
    s
}

pub fn render_json(list: &[Explanation]) -> String {
    let items: Vec<String> = list
        .iter()
        .map(|e| {
            let ms: Vec<String> = e
                .meanings
                .iter()
                .map(|x| format!("{{\"source\":\"{}\",\"text\":\"{}\"}}", esc(&x.source), esc(&x.text)))
                .collect();
            let ns: Vec<String> = e.notes.iter().map(|n| format!("\"{}\"", esc(n))).collect();
            format!(
                "{{\"input\":\"{}\",\"code\":{},\"meanings\":[{}],\"notes\":[{}]}}",
                esc(&e.input),
                e.code,
                ms.join(","),
                ns.join(",")
            )
        })
        .collect();
    format!("[{}]", items.join(","))
}

/// A table of every code this program knows something about.
pub fn list_all(tool: Option<&str>) -> Result<String, String> {
    let mut out = String::new();
    for c in 0..=255u16 {
        let e = explain(&c.to_string(), tool)?;
        if e.meanings.is_empty() {
            continue;
        }
        let texts: Vec<String> = e.meanings.iter().map(|x| format!("[{}] {}", x.source, x.text)).collect();
        out.push_str(&format!("{:>3}  {}\n", c, texts.join("; ")));
    }
    Ok(out)
}
