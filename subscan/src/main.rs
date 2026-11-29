use std::io::Read;
use std::process::exit;
use subscan::*;

const USAGE: &str = "subscan - find recurring charges in a transaction CSV

USAGE:
    subscan [OPTIONS] <file.csv | ->

OPTIONS:
    --min-count <n>      charges needed to call something recurring (default 3)
    --today <YYYY-MM-DD> reference date for active/lapsed (default: system date)
    --tolerance <pct>    allowed amount variation in percent (default 10)
    --day-first          read 01/02/2025 as 1 February
    --month-first        read 01/02/2025 as January 2
    --date-col <name>    date column name
    --desc-col <name>    description column name
    --amount-col <name>  amount column name
    --all                also list lapsed subscriptions
    --json               JSON output
    -h, --help           show this help

EXIT CODES: 0 ok, 1 nothing recurring found, 2 bad input or usage";

fn die(msg: &str) -> ! {
    eprintln!("subscan: {}", msg);
    exit(2);
}

fn system_today() -> Date {
    let secs = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|d| d.as_secs() as i64)
        .unwrap_or(0);
    Date::from_days(secs / 86400)
}

fn main() {
    let mut args = std::env::args().skip(1);
    let mut file: Option<String> = None;
    let mut min_count = 3usize;
    let mut today: Option<Date> = None;
    let mut tol = 10.0f64;
    let mut order = DateOrder::Auto;
    let (mut dc, mut sc, mut ac) = (None, None, None);
    let (mut all, mut json) = (false, false);
    while let Some(a) = args.next() {
        let mut val = |name: &str| args.next().unwrap_or_else(|| die(&format!("{} needs a value", name)));
        match a.as_str() {
            "-h" | "--help" => {
                println!("{}", USAGE);
                return;
            }
            "--min-count" => {
                min_count = val("--min-count").parse().ok().filter(|n| *n >= 2).unwrap_or_else(|| die("--min-count must be a whole number of at least 2"))
            }
            "--today" => today = Some(Date::parse_iso(&val("--today")).unwrap_or_else(|| die("--today must be a valid YYYY-MM-DD date"))),
            "--tolerance" => {
                tol = val("--tolerance").parse().ok().filter(|t: &f64| *t >= 0.0 && *t <= 100.0).unwrap_or_else(|| die("--tolerance must be a number from 0 to 100"))
            }
            "--day-first" => order = DateOrder::DayFirst,
            "--month-first" => order = DateOrder::MonthFirst,
            "--date-col" => dc = Some(val("--date-col")),
            "--desc-col" => sc = Some(val("--desc-col")),
            "--amount-col" => ac = Some(val("--amount-col")),
            "--all" => all = true,
            "--json" => json = true,
            "-" => file = Some("-".into()),
            s if s.starts_with('-') => die(&format!("unknown option '{}' (try --help)", s)),
            s => {
                if file.is_some() {
                    die("only one input file is accepted");
                }
                file = Some(s.to_string());
            }
        }
    }
    let file = file.unwrap_or_else(|| die("no input file given (try --help)"));
    let text = if file == "-" {
        let mut b = Vec::new();
        std::io::stdin().read_to_end(&mut b).unwrap_or_else(|e| die(&format!("cannot read stdin: {}", e)));
        b
    } else {
        std::fs::read(&file).unwrap_or_else(|e| die(&format!("cannot read '{}': {}", file, e)))
    };
    let text = String::from_utf8(text).unwrap_or_else(|_| die("input is not valid UTF-8; convert it first"));
    let opts = LoadOptions { order, date_col: dc, desc_col: sc, amount_col: ac };
    let txns = load_transactions(&text, &opts).unwrap_or_else(|e| die(&e));
    if txns.is_empty() {
        eprintln!("subscan: no spending rows found in the file");
        exit(1);
    }
    let today = today.unwrap_or_else(system_today);
    let subs = detect(&txns, &DetectOptions { min_count, today, amount_tolerance: tol / 100.0 });
    let visible: Vec<Subscription> = subs.into_iter().filter(|s| all || s.active).collect();
    if json {
        print!("{}", render_json(&visible));
    } else {
        print!("{}", render_text(&visible, true));
    }
    if visible.is_empty() {
        exit(1);
    }
}
