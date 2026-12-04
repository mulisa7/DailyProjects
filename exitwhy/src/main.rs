use std::io::{self, BufRead, IsTerminal};
use std::process::exit;

use exitwhy::{explain, list_all, render_json, render_text};

const USAGE: &str = "usage: exitwhy [--tool NAME] [--json] CODE [CODE...]
       exitwhy [--tool NAME] --list
       echo 137 | exitwhy

CODE may be decimal, hex (0x89) or negative. Reads codes from stdin if none given.
Tools: curl rsync grep diff ssh git timeout make docker python node";

fn main() {
    let mut args: Vec<String> = std::env::args().skip(1).collect();
    let mut tool: Option<String> = None;
    let mut json = false;
    let mut list = false;
    let mut codes: Vec<String> = Vec::new();
    let mut i = 0;
    while i < args.len() {
        match args[i].as_str() {
            "-h" | "--help" => {
                println!("{}", USAGE);
                return;
            }
            "--json" => json = true,
            "--list" => list = true,
            "--tool" | "-t" => {
                i += 1;
                match args.get(i) {
                    Some(t) => tool = Some(t.clone()),
                    None => fail("--tool needs a name"),
                }
            }
            a if a.starts_with("--") => fail(&format!("unknown option '{}'", a)),
            // A lone "-1" style value is a code, not an option.
            _ => codes.push(std::mem::take(&mut args[i])),
        }
        i += 1;
    }

    if list {
        match list_all(tool.as_deref()) {
            Ok(s) => print!("{}", s),
            Err(e) => fail(&e),
        }
        return;
    }

    if codes.is_empty() {
        let stdin = io::stdin();
        if stdin.is_terminal() {
            eprintln!("{}", USAGE);
            exit(2);
        }
        for line in stdin.lock().lines() {
            let line = line.unwrap_or_default();
            codes.extend(line.split_whitespace().map(String::from));
        }
        if codes.is_empty() {
            fail("no exit codes given on the command line or stdin");
        }
    }

    let mut results = Vec::new();
    let mut bad = false;
    for c in &codes {
        match explain(c, tool.as_deref()) {
            Ok(e) => results.push(e),
            Err(msg) => {
                if msg.starts_with("unknown tool") {
                    fail(&msg);
                }
                eprintln!("exitwhy: {}", msg);
                bad = true;
            }
        }
    }
    if json {
        println!("{}", render_json(&results));
    } else {
        for e in &results {
            print!("{}", render_text(e));
        }
    }
    if bad {
        exit(1);
    }
}

fn fail(msg: &str) -> ! {
    eprintln!("exitwhy: {}\n{}", msg, USAGE);
    exit(2);
}
