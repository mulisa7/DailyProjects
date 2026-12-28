use dupkeys::{scan, scan_ndjson, Dup, Options, SyntaxError};
use std::io::{Read, Write};
use std::process::exit;

const USAGE: &str = "usage: dupkeys [--ndjson] [--ignore-case] [--quiet] [FILE...]
Reports duplicate keys in JSON objects. Reads stdin if no FILE or FILE is '-'.
exit codes: 0 clean, 1 duplicates or syntax errors found, 2 usage or I/O error";

/// Runs the tool; returns the exit code. Separate from main so tests can call it.
pub fn run(args: &[String], stdin: &mut dyn Read, out: &mut dyn Write, err: &mut dyn Write) -> i32 {
    let mut ndjson = false;
    let mut opts = Options::default();
    let mut quiet = false;
    let mut files: Vec<String> = vec![];
    for a in args {
        match a.as_str() {
            "--ndjson" => ndjson = true,
            "--ignore-case" => opts.fold_case = true,
            "--quiet" | "-q" => quiet = true,
            "-h" | "--help" => {
                let _ = writeln!(out, "{}", USAGE);
                return 0;
            }
            "-" => files.push("-".into()),
            s if s.starts_with('-') => {
                let _ = writeln!(err, "dupkeys: unknown option {}\n{}", s, USAGE);
                return 2;
            }
            s => files.push(s.to_string()),
        }
    }
    if files.is_empty() {
        files.push("-".into());
    }
    let mut code = 0;
    let mut total = 0;
    for f in &files {
        let mut bytes = Vec::new();
        let r = if f == "-" { stdin.read_to_end(&mut bytes).map(|_| ()) } else { std::fs::read(f).map(|b| bytes = b) };
        if let Err(e) = r {
            let _ = writeln!(err, "dupkeys: {}: {}", f, e);
            return 2;
        }
        let text = match String::from_utf8(bytes) {
            Ok(t) => t,
            Err(_) => {
                let _ = writeln!(err, "dupkeys: {}: not valid UTF-8", f);
                return 2;
            }
        };
        if text.trim().is_empty() {
            let _ = writeln!(err, "dupkeys: {}: empty input, nothing to check", f);
            return 2;
        }
        let name = if f == "-" { "<stdin>" } else { f.as_str() };
        let (dups, errs): (Vec<Dup>, Vec<SyntaxError>) = if ndjson {
            scan_ndjson(&text, &opts)
        } else {
            let (d, e) = scan(&text, &opts);
            (d, e.into_iter().collect())
        };
        for d in &dups {
            let kind = if d.case_only { "key differs only by case" } else { "duplicate key" };
            let _ = writeln!(
                out,
                "{}:{}:{}: {} \"{}\" in {} (first at {}:{})",
                name, d.again.0, d.again.1, kind, d.key, d.path, d.first.0, d.first.1
            );
        }
        for e in &errs {
            let _ = writeln!(out, "{}:{}:{}: syntax error: {}", name, e.line, e.col, e.msg);
        }
        total += dups.len();
        if !dups.is_empty() || !errs.is_empty() {
            code = 1;
        }
    }
    if !quiet && code == 0 {
        let _ = writeln!(out, "no duplicate keys found");
    } else if !quiet && total > 0 {
        let _ = writeln!(out, "{} duplicate key(s) found", total);
    }
    code
}

fn main() {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let code = run(&args, &mut std::io::stdin(), &mut std::io::stdout(), &mut std::io::stderr());
    exit(code);
}
