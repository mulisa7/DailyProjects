use std::fs;
use std::path::{Path, PathBuf};
use std::process::ExitCode;
use unseen::{scan_text, Severity};

const USAGE: &str = "usage: unseen [--min low|medium|high] [--json] [--quiet] PATH [PATH...]

Scans files (directories are walked recursively) for invisible and
bidirectional Unicode characters. Exit codes: 0 clean, 1 findings, 2 error.";

const SKIP_DIRS: &[&str] = &[".git", "node_modules", "target", ".hg", ".svn"];

struct Opts {
    min: Severity,
    json: bool,
    quiet: bool,
    paths: Vec<PathBuf>,
}

fn parse_args(args: &[String]) -> Result<Opts, String> {
    let mut o = Opts { min: Severity::Medium, json: false, quiet: false, paths: vec![] };
    let mut i = 0;
    while i < args.len() {
        match args[i].as_str() {
            "--min" => {
                i += 1;
                let v = args.get(i).ok_or("--min needs a value")?;
                o.min = Severity::parse(v).ok_or(format!("invalid severity '{}': use low, medium or high", v))?;
            }
            "--json" => o.json = true,
            "--quiet" | "-q" => o.quiet = true,
            "-h" | "--help" => return Err(String::new()),
            a if a.starts_with("--") => return Err(format!("unknown option '{}'", a)),
            a => o.paths.push(PathBuf::from(a)),
        }
        i += 1;
    }
    if o.paths.is_empty() {
        return Err("no paths given".to_string());
    }
    Ok(o)
}

fn collect(path: &Path, out: &mut Vec<PathBuf>, errors: &mut Vec<String>) {
    let meta = match fs::metadata(path) {
        Ok(m) => m,
        Err(e) => {
            errors.push(format!("{}: {}", path.display(), e));
            return;
        }
    };
    if meta.is_dir() {
        let rd = match fs::read_dir(path) {
            Ok(r) => r,
            Err(e) => {
                errors.push(format!("{}: {}", path.display(), e));
                return;
            }
        };
        let mut entries: Vec<PathBuf> = rd.filter_map(|e| e.ok().map(|e| e.path())).collect();
        entries.sort();
        for p in entries {
            let name = p.file_name().and_then(|n| n.to_str()).unwrap_or("");
            // Do not follow symlinked directories, to avoid loops.
            let is_link = fs::symlink_metadata(&p).map(|m| m.file_type().is_symlink()).unwrap_or(false);
            if p.is_dir() && (SKIP_DIRS.contains(&name) || is_link) {
                continue;
            }
            collect(&p, out, errors);
        }
    } else {
        out.push(path.to_path_buf());
    }
}

fn json_escape(s: &str) -> String {
    let mut o = String::new();
    for c in s.chars() {
        match c {
            '"' => o.push_str("\\\""),
            '\\' => o.push_str("\\\\"),
            c if (c as u32) < 0x20 => o.push_str(&format!("\\u{:04x}", c as u32)),
            c => o.push(c),
        }
    }
    o
}

fn main() -> ExitCode {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let opts = match parse_args(&args) {
        Ok(o) => o,
        Err(msg) => {
            if !msg.is_empty() {
                eprintln!("unseen: {}", msg);
            }
            eprintln!("{}", USAGE);
            return ExitCode::from(2);
        }
    };
    let mut files = Vec::new();
    let mut errors = Vec::new();
    for p in &opts.paths {
        collect(p, &mut files, &mut errors);
    }
    let mut total = 0usize;
    let mut skipped = 0usize;
    let mut scanned = 0usize;
    let mut flagged_files = 0usize;
    let mut json_items = Vec::new();
    for f in &files {
        let bytes = match fs::read(f) {
            Ok(b) => b,
            Err(e) => {
                errors.push(format!("{}: {}", f.display(), e));
                continue;
            }
        };
        if bytes.contains(&0) {
            skipped += 1; // binary
            continue;
        }
        let text = match String::from_utf8(bytes) {
            Ok(t) => t,
            Err(_) => {
                skipped += 1; // not UTF-8
                continue;
            }
        };
        scanned += 1;
        let findings = scan_text(&text, opts.min);
        if findings.is_empty() {
            continue;
        }
        flagged_files += 1;
        for fd in findings {
            total += 1;
            if opts.json {
                json_items.push(format!(
                    "{{\"file\":\"{}\",\"line\":{},\"col\":{},\"code\":\"U+{:04X}\",\"name\":\"{}\",\"severity\":\"{}\"}}",
                    json_escape(&f.display().to_string()), fd.line, fd.col, fd.code, fd.name, fd.severity
                ));
            } else if !opts.quiet {
                println!("{}:{}:{}: U+{:04X} {} [{}]", f.display(), fd.line, fd.col, fd.code, fd.name, fd.severity);
                println!("    {}", fd.context);
            }
        }
    }
    if opts.json {
        println!("[{}]", json_items.join(","));
    }
    for e in &errors {
        eprintln!("unseen: {}", e);
    }
    if !opts.json {
        eprintln!(
            "scanned {} file(s), skipped {} binary or non-UTF-8, {} finding(s) in {} file(s)",
            scanned,
            skipped,
            total,
            flagged_files
        );
        if files.is_empty() && errors.is_empty() {
            eprintln!("unseen: no files found to scan");
        }
    }
    if !errors.is_empty() {
        ExitCode::from(2)
    } else if total > 0 {
        ExitCode::from(1)
    } else {
        ExitCode::SUCCESS
    }
}
