use pathcheck::*;
use std::io::Write;
use std::process::ExitCode;

const USAGE: &str = "pathcheck - audit the PATH environment variable

usage:
  pathcheck [options]            check every entry of PATH
  pathcheck which NAME [options] list every match for NAME in lookup order

options:
  -p, --path STRING   audit this colon-separated string instead of $PATH
  -s, --shadows       also list commands hidden by an earlier directory
      --strict        count notes (duplicates, shadows) as problems for the exit code
  -h, --help          show this help

exit codes: 0 clean, 1 problems found, 2 usage error";

struct Opts {
    path: Option<String>,
    shadows: bool,
    strict: bool,
    which: Option<String>,
}

fn parse(args: &[String]) -> Result<Option<Opts>, String> {
    let mut o = Opts { path: None, shadows: false, strict: false, which: None };
    let mut i = 0;
    let mut positional: Vec<String> = Vec::new();
    while i < args.len() {
        match args[i].as_str() {
            "-h" | "--help" => return Ok(None),
            "-s" | "--shadows" => o.shadows = true,
            "--strict" => o.strict = true,
            "-p" | "--path" => {
                i += 1;
                match args.get(i) {
                    Some(v) => o.path = Some(v.clone()),
                    None => return Err("--path needs a value".into()),
                }
            }
            a if a.starts_with('-') && a.len() > 1 => return Err(format!("unknown option {a}")),
            a => positional.push(a.to_string()),
        }
        i += 1;
    }
    match positional.as_slice() {
        [] => {}
        [cmd, name] if cmd == "which" => o.which = Some(name.clone()),
        [cmd] if cmd == "which" => return Err("which needs a command name".into()),
        other => return Err(format!("unexpected argument {:?}", other[0])),
    }
    Ok(Some(o))
}

pub fn run(args: &[String], env_path: Option<String>, out: &mut dyn Write, err: &mut dyn Write) -> u8 {
    let o = match parse(args) {
        Ok(Some(o)) => o,
        Ok(None) => {
            let _ = writeln!(out, "{USAGE}");
            return 0;
        }
        Err(e) => {
            let _ = writeln!(err, "pathcheck: {e}\n\n{USAGE}");
            return 2;
        }
    };
    let path = match o.path.or(env_path) {
        Some(p) => p,
        None => {
            let _ = writeln!(err, "pathcheck: PATH is not set; pass --path");
            return 2;
        }
    };
    if let Some(name) = o.which {
        let hits = find_command(&path, &name);
        if hits.is_empty() {
            let _ = writeln!(err, "pathcheck: {name} not found in PATH");
            return 1;
        }
        for (n, h) in hits.iter().enumerate() {
            let tag = if n == 0 { "runs " } else { "hidden" };
            let link = if h.real != h.path { format!(" -> {}", h.real.display()) } else { String::new() };
            let _ = writeln!(out, "{tag} #{}: {}{link}", h.index, h.path.display());
        }
        return 0;
    }
    if path.is_empty() {
        let _ = writeln!(out, "PATH is empty: no command can be found without a full path.");
        return 1;
    }
    let mut findings = check_entries(&path);
    if o.shadows {
        findings.extend(shadow_findings(&path));
    }
    if findings.is_empty() {
        let n = split_path(&path).len();
        let _ = writeln!(out, "ok: {n} PATH entries, no problems found");
        return 0;
    }
    for f in &findings {
        let _ = writeln!(out, "{}", render(f));
    }
    let warns = findings.iter().filter(|f| f.severity == Severity::Warn).count();
    let notes = findings.len() - warns;
    let _ = writeln!(out, "\n{warns} warning(s), {notes} note(s)");
    if warns > 0 || (o.strict && notes > 0) { 1 } else { 0 }
}

fn main() -> ExitCode {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let stdout = std::io::stdout();
    let stderr = std::io::stderr();
    let code = run(&args, std::env::var("PATH").ok(), &mut stdout.lock(), &mut stderr.lock());
    ExitCode::from(code)
}
