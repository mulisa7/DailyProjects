use hoursum::*;
use std::io::Read;
use std::process::exit;

const USAGE: &str = "usage: hoursum [options] [FILE|-]

Sums time ranges (9:00-12:30 project note) from a plain text log.

options:
  --from DATE      only entries on or after DATE (YYYY-MM-DD)
  --to DATE        only entries on or before DATE
  --project NAME   only this project (case-insensitive)
  --round N        round each range up to a multiple of N minutes
  --rate AMOUNT    also print the amount for the total at AMOUNT per hour
  --csv            print per-project totals as CSV
  -h, --help       show this help

Exit codes: 0 ok, 1 some lines could not be read, 2 bad usage or unreadable file.";

fn usage_error(msg: &str) -> ! {
    eprintln!("hoursum: {}\n\n{}", msg, USAGE);
    exit(2);
}

fn main() {
    let mut args = std::env::args().skip(1);
    let mut file: Option<String> = None;
    let mut filter = Filter::default();
    let mut round = 0u32;
    let mut rate: Option<f64> = None;
    let mut csv = false;
    while let Some(a) = args.next() {
        let mut value = |name: &str| args.next().unwrap_or_else(|| usage_error(&format!("{} needs a value", name)));
        match a.as_str() {
            "-h" | "--help" => {
                println!("{}", USAGE);
                return;
            }
            "--csv" => csv = true,
            "--from" | "--to" => {
                let v = value(&a);
                if !is_valid_date(&v) {
                    usage_error(&format!("{} expects a date like 2026-03-31, got '{}'", a, v));
                }
                if a == "--from" { filter.from = Some(v) } else { filter.to = Some(v) }
            }
            "--project" => filter.project = Some(value(&a)),
            "--round" => {
                let v = value(&a);
                round = match v.parse::<u32>() {
                    Ok(n) if (1..=1440).contains(&n) => n,
                    _ => usage_error(&format!("--round expects minutes between 1 and 1440, got '{}'", v)),
                };
            }
            "--rate" => {
                let v = value(&a);
                rate = match v.parse::<f64>() {
                    Ok(r) if r.is_finite() && r >= 0.0 => Some(r),
                    _ => usage_error(&format!("--rate expects a non-negative number, got '{}'", v)),
                };
            }
            s if s.starts_with('-') && s != "-" => usage_error(&format!("unknown option '{}'", s)),
            _ => {
                if file.is_some() {
                    usage_error("only one input file is allowed");
                }
                file = Some(a);
            }
        }
    }
    if let (Some(f), Some(t)) = (&filter.from, &filter.to) {
        if f > t {
            usage_error("--from is after --to");
        }
    }
    let mut text = String::new();
    let read = match file.as_deref() {
        None | Some("-") => std::io::stdin().read_to_string(&mut text).map(|_| ()),
        Some(p) => std::fs::read(p).and_then(|b| {
            text = String::from_utf8(b)
                .map_err(|_| std::io::Error::new(std::io::ErrorKind::InvalidData, "file is not valid UTF-8"))?;
            Ok(())
        }),
    };
    if let Err(e) = read {
        eprintln!("hoursum: cannot read {}: {}", file.as_deref().unwrap_or("stdin"), e);
        exit(2);
    }
    let parsed = parse(&text);
    for e in &parsed.errors {
        eprintln!("hoursum: {}", e);
    }
    let mut entries = apply_filter(parsed.entries, &filter);
    round_up(&mut entries, round);
    for o in find_overlaps(&entries) {
        eprintln!("hoursum: warning: {}", o);
    }
    if csv {
        print!("{}", render_csv(&entries));
    } else {
        print!("{}", render_text(&entries, rate));
    }
    if !parsed.errors.is_empty() {
        exit(1);
    }
}
