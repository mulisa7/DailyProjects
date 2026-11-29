use std::io::Write;
use std::process::{Command, Stdio};
use subscan::*;

fn txt() -> String {
    let mut s = String::from("Date,Description,Amount\n");
    for m in 1..=6 {
        s += &format!("2025-{:02}-05,NETFLIX.COM 8812{},-15.99\n", m, m);
        s += &format!("2025-{:02}-17,\"Gym, Fit Club #{}\",-30.00\n", m, m * 7);
    }
    s += "2025-02-11,CORNER CAFE,-4.50\n2025-04-02,CORNER CAFE,-9.10\n2025-06-20,PAYROLL,2500.00\n";
    // price rise
    s += "2025-07-05,NETFLIX.COM 99,-17.99\n";
    s
}

fn opts() -> LoadOptions {
    LoadOptions { order: DateOrder::Auto, date_col: None, desc_col: None, amount_col: None }
}

fn d(s: &str) -> Date {
    Date::parse_iso(s).unwrap()
}

fn run(text: &str, today: &str) -> Vec<Subscription> {
    let t = load_transactions(text, &opts()).unwrap();
    detect(&t, &DetectOptions { min_count: 3, today: d(today), amount_tolerance: 0.1 })
}

#[test]
fn finds_monthly_and_flags_price_change() {
    let subs = run(&txt(), "2025-07-20");
    let names: Vec<&str> = subs.iter().map(|s| s.merchant.as_str()).collect();
    assert!(names.contains(&"netflix"));
    assert!(names.contains(&"gym fit club"));
    assert!(!names.contains(&"corner cafe"));
    assert!(!names.contains(&"payroll"));
    let n = subs.iter().find(|s| s.merchant == "netflix").unwrap();
    assert_eq!(n.cadence, Cadence::Monthly);
    assert!(n.price_changed);
    assert_eq!(n.last_amount, 17.99);
    assert_eq!(n.count, 7);
    assert_eq!(n.next, d("2025-08-04"));
}

#[test]
fn lapsed_when_last_charge_is_old() {
    let subs = run(&txt(), "2025-12-01");
    assert!(subs.iter().all(|s| !s.active));
}

#[test]
fn weekly_and_yearly() {
    let mut s = String::from("date,description,amount\n");
    for i in 0..5 {
        s += &format!("{},BUS PASS,-10\n", Date::from_days(d("2025-01-01").to_days() + 7 * i).iso());
    }
    for y in 2022..2025 {
        s += &format!("{}-03-14,DOMAIN RENEWAL,-12.00\n", y);
    }
    let subs = run(&s, "2025-02-01");
    assert_eq!(subs.iter().find(|x| x.merchant == "bus pass").unwrap().cadence, Cadence::Weekly);
    assert_eq!(subs.iter().find(|x| x.merchant == "domain renewal").unwrap().cadence, Cadence::Yearly);
}

#[test]
fn irregular_gaps_are_not_subscriptions() {
    let s = "date,description,amount\n2025-01-01,SHOP,-5\n2025-01-09,SHOP,-5\n2025-03-30,SHOP,-5\n2025-04-02,SHOP,-5\n";
    assert!(run(s, "2025-04-10").is_empty());
}

#[test]
fn all_positive_amounts_count_as_spending() {
    let s = "date,description,amount\n2025-01-01,SPOTIFY,9.99\n2025-02-01,SPOTIFY,9.99\n2025-03-01,SPOTIFY,9.99\n";
    assert_eq!(run(s, "2025-03-15").len(), 1);
}

#[test]
fn errors() {
    assert!(load_transactions("", &opts()).unwrap_err().contains("empty"));
    assert!(load_transactions("date,description,amount\n", &opts()).unwrap_err().contains("no transactions"));
    assert!(load_transactions("a,b,c\n1,2,3\n", &opts()).unwrap_err().contains("date column"));
    assert!(load_transactions("date,description,amount\n2025-13-01,X,-1\n", &opts()).unwrap_err().contains("cannot read date"));
    assert!(load_transactions("date,description,amount\n2025-01-01,X,abc\n", &opts()).unwrap_err().contains("amount"));
    assert!(load_transactions("date,description,amount\n2025-01-01,X\n", &opts()).unwrap_err().contains("columns"));
    assert!(load_transactions("date,description,amount\n2025-01-01,\"X,-1\n", &opts()).unwrap_err().contains("quote"));
}

#[test]
fn slash_dates() {
    let v = |a: &[&str]| a.iter().map(|s| s.to_string()).collect::<Vec<_>>();
    assert_eq!(parse_dates(&v(&["25/01/2025", "02/03/2025"]), DateOrder::Auto).unwrap()[1], d("2025-03-02"));
    assert_eq!(parse_dates(&v(&["01/25/2025", "02/03/2025"]), DateOrder::Auto).unwrap()[1], d("2025-02-03"));
    assert!(parse_dates(&v(&["01/02/2025"]), DateOrder::Auto).unwrap_err().contains("ambiguous"));
    assert_eq!(parse_dates(&v(&["01/02/2025"]), DateOrder::DayFirst).unwrap()[0], d("2025-02-01"));
    assert!(parse_dates(&v(&["31/02/2025"]), DateOrder::DayFirst).is_err());
    assert_eq!(parse_dates(&v(&["2025-03-01 10:22:00"]), DateOrder::Auto).unwrap()[0], d("2025-03-01"));
}

#[test]
fn amounts() {
    assert_eq!(parse_amount("-12.99"), Some(-12.99));
    assert_eq!(parse_amount("(5.00)"), Some(-5.0));
    assert_eq!(parse_amount("$1,234.50"), Some(1234.5));
    assert_eq!(parse_amount("12,99"), Some(12.99));
    assert_eq!(parse_amount("1.234,50"), Some(1234.5));
    assert_eq!(parse_amount("1,234"), Some(1234.0));
    assert_eq!(parse_amount("5-"), Some(-5.0));
    assert_eq!(parse_amount(""), None);
    assert_eq!(parse_amount("1.2.3"), None);
    assert_eq!(parse_amount("abc"), None);
}

#[test]
fn csv_parsing() {
    let r = parse_csv("a;b\n\"x;y\";\"he said \"\"hi\"\"\"\r\n\r\nlast;1", ';').unwrap();
    assert_eq!(r.len(), 3);
    assert_eq!(r[1], vec!["x;y", "he said \"hi\""]);
    assert_eq!(detect_delimiter("a;b;c"), ';');
    let t = load_transactions("\u{feff}Datum;Name;Betrag\n2025-01-01;A;-1,50\n", &opts()).unwrap();
    assert_eq!(t[0].spent, 1.5);
}

#[test]
fn date_math_roundtrip() {
    assert_eq!(d("1970-01-01").to_days(), 0);
    assert_eq!(d("2024-02-29").to_days() - d("2024-02-28").to_days(), 1);
    assert_eq!(Date::from_days(d("2025-12-31").to_days() + 1).iso(), "2026-01-01");
    assert!(Date::new(2025, 2, 29).is_none());
}

#[test]
fn merchant_normalisation() {
    assert_eq!(normalize_merchant("NETFLIX.COM 123456"), "netflix");
    assert_eq!(normalize_merchant("POS PURCHASE Spotify P3A1B2 Stockholm"), "spotify stockholm");
    assert_eq!(normalize_merchant("12345"), "");
}

#[test]
fn output_formats() {
    let subs = run(&txt(), "2025-07-20");
    let t = render_text(&subs, true);
    assert!(t.contains("netflix") && t.contains("price changed from 15.99") && t.contains("Active total"));
    assert!(render_json(&subs).contains("\"merchant\": \"netflix\""));
    assert_eq!(render_json(&[]), "[]\n");
    assert!(render_text(&[], true).contains("No recurring"));
}

fn cli(args: &[&str], input: &str) -> (i32, String, String) {
    let mut c = Command::new(env!("CARGO_BIN_EXE_subscan"))
        .args(args)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    c.stdin.take().unwrap().write_all(input.as_bytes()).unwrap();
    let o = c.wait_with_output().unwrap();
    (o.status.code().unwrap(), String::from_utf8_lossy(&o.stdout).into(), String::from_utf8_lossy(&o.stderr).into())
}

#[test]
fn cli_behaviour() {
    let (c, out, _) = cli(&["--today", "2025-07-20", "-"], &txt());
    assert_eq!(c, 0);
    assert!(out.contains("netflix"));
    let (c, out, _) = cli(&["--today", "2025-12-30", "--all", "--json", "-"], &txt());
    assert_eq!(c, 0);
    assert!(out.contains("\"active\": false"));
    let (c, _, _) = cli(&["--today", "2025-12-30", "-"], &txt());
    assert_eq!(c, 1);
    let (c, _, e) = cli(&["-"], "");
    assert_eq!(c, 2);
    assert!(e.contains("empty"));
    assert_eq!(cli(&["--bogus", "-"], "").0, 2);
    assert_eq!(cli(&[], "").0, 2);
    assert_eq!(cli(&["nonexistent.csv"], "").0, 2);
    assert_eq!(cli(&["--min-count", "1", "-"], &txt()).0, 2);
    assert_eq!(cli(&["--today", "2025-02-30", "-"], &txt()).0, 2);
    assert_eq!(cli(&["--help"], "").0, 0);
}
