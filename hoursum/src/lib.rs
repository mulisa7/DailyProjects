//! Parsing and totalling for plain text time logs.

use std::collections::BTreeMap;
use std::fmt;

#[derive(Debug, Clone, PartialEq)]
pub struct Entry {
    pub line: usize,
    pub date: Option<String>,
    pub start: u32, // minutes since midnight
    pub end: u32,   // minutes since midnight, may exceed 1440 for overnight
    pub minutes: u32,
    pub overnight: bool,
    pub project: String,
    pub note: String,
}

#[derive(Debug, Clone, PartialEq)]
pub struct ParseError {
    pub line: usize,
    pub message: String,
}

impl fmt::Display for ParseError {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        write!(f, "line {}: {}", self.line, self.message)
    }
}

#[derive(Debug, Default)]
pub struct Parsed {
    pub entries: Vec<Entry>,
    pub errors: Vec<ParseError>,
}

fn days_in_month(y: u32, m: u32) -> u32 {
    match m {
        1 | 3 | 5 | 7 | 8 | 10 | 12 => 31,
        4 | 6 | 9 | 11 => 30,
        _ => {
            if (y % 4 == 0 && y % 100 != 0) || y % 400 == 0 {
                29
            } else {
                28
            }
        }
    }
}

/// Returns true for a real calendar date written YYYY-MM-DD.
pub fn is_valid_date(s: &str) -> bool {
    let b = s.as_bytes();
    if b.len() != 10 || b[4] != b'-' || b[7] != b'-' {
        return false;
    }
    let digits = |r: std::ops::Range<usize>| s[r].bytes().all(|c| c.is_ascii_digit());
    if !(digits(0..4) && digits(5..7) && digits(8..10)) {
        return false;
    }
    let y: u32 = s[0..4].parse().unwrap();
    let m: u32 = s[5..7].parse().unwrap();
    let d: u32 = s[8..10].parse().unwrap();
    (1..=12).contains(&m) && d >= 1 && d <= days_in_month(y, m)
}

/// Parses "9", "9:30", "17:05", "9am", "5:30pm" into minutes since midnight.
pub fn parse_time(tok: &str) -> Result<u32, String> {
    let lower = tok.to_ascii_lowercase();
    let (body, ampm) = if let Some(b) = lower.strip_suffix("am") {
        (b, Some(false))
    } else if let Some(b) = lower.strip_suffix("pm") {
        (b, Some(true))
    } else {
        (lower.as_str(), None)
    };
    let (h_str, m_str) = match body.split_once(':') {
        Some((h, m)) => (h, Some(m)),
        None => (body, None),
    };
    let bad = || format!("cannot read time '{}'", tok);
    if h_str.is_empty() || h_str.len() > 2 || !h_str.bytes().all(|c| c.is_ascii_digit()) {
        return Err(bad());
    }
    let mut h: u32 = h_str.parse().map_err(|_| bad())?;
    let m: u32 = match m_str {
        Some(s) => {
            if s.len() != 2 || !s.bytes().all(|c| c.is_ascii_digit()) {
                return Err(bad());
            }
            s.parse().map_err(|_| bad())?
        }
        None => 0,
    };
    if m > 59 {
        return Err(format!("minutes out of range in '{}'", tok));
    }
    match ampm {
        Some(pm) => {
            if !(1..=12).contains(&h) {
                return Err(format!("hour out of range in '{}'", tok));
            }
            if h == 12 {
                h = 0;
            }
            if pm {
                h += 12;
            }
        }
        None => {
            if h > 24 || (h == 24 && m != 0) {
                return Err(format!("hour out of range in '{}'", tok));
            }
        }
    }
    Ok(h * 60 + m)
}

fn split_range(tok: &str) -> Option<(&str, &str)> {
    let tok = tok.trim_end_matches(',');
    tok.split_once('-').or_else(|| tok.split_once('\u{2013}'))
}

/// Parse a whole log. Bad lines are collected, good lines are kept.
pub fn parse(input: &str) -> Parsed {
    let mut out = Parsed::default();
    let mut date: Option<String> = None;
    for (i, raw) in input.lines().enumerate() {
        let n = i + 1;
        let line = raw.split('#').next().unwrap_or("").trim();
        if line.is_empty() {
            continue;
        }
        // A line that looks like a date header.
        if line.len() == 10 && line.as_bytes()[0].is_ascii_digit() && line.matches('-').count() == 2 {
            if is_valid_date(line) {
                date = Some(line.to_string());
            } else {
                out.errors.push(ParseError { line: n, message: format!("'{}' is not a valid date", line) });
            }
            continue;
        }
        let mut flat: Vec<&str> = Vec::new();
        for t in line.split_whitespace() {
            if t.as_bytes()[0].is_ascii_digit() && t.contains(',') {
                flat.extend(t.split(',').filter(|p| !p.is_empty()));
            } else {
                flat.push(t);
            }
        }
        let mut toks = flat.into_iter().peekable();
        let mut ranges: Vec<(u32, u32, bool)> = Vec::new();
        let mut failed: Option<String> = None;
        while let Some(&t) = toks.peek() {
            if t == "," {
                toks.next();
                continue;
            }
            if !t.as_bytes()[0].is_ascii_digit() {
                break;
            }
            toks.next();
            let Some((a, b)) = split_range(t) else {
                failed = Some(format!("'{}' is not a time range like 9:00-12:30", t));
                break;
            };
            match (parse_time(a), parse_time(b)) {
                (Ok(s), Ok(e)) => {
                    if s == e {
                        failed = Some(format!("range '{}' has zero length", t));
                        break;
                    }
                    if e > s {
                        ranges.push((s, e, false));
                    } else {
                        ranges.push((s, e + 1440, true));
                    }
                }
                (Err(m), _) | (_, Err(m)) => {
                    failed = Some(m);
                    break;
                }
            }
        }
        if let Some(m) = failed {
            out.errors.push(ParseError { line: n, message: m });
            continue;
        }
        if ranges.is_empty() {
            out.errors.push(ParseError {
                line: n,
                message: format!("expected a date or a time range, got '{}'", line),
            });
            continue;
        }
        let rest: Vec<&str> = toks.collect();
        let (project, note) = match rest.first() {
            Some(p) => (p.trim_end_matches(':').to_string(), rest[1..].join(" ")),
            None => ("(none)".to_string(), String::new()),
        };
        let project = if project.is_empty() { "(none)".to_string() } else { project };
        for (s, e, over) in ranges {
            out.entries.push(Entry {
                line: n,
                date: date.clone(),
                start: s,
                end: e,
                minutes: e - s,
                overnight: over,
                project: project.clone(),
                note: note.clone(),
            });
        }
    }
    out
}

/// Round each entry up to a multiple of `step` minutes (0 or 1 means no rounding).
pub fn round_up(entries: &mut [Entry], step: u32) {
    if step <= 1 {
        return;
    }
    for e in entries.iter_mut() {
        e.minutes = e.minutes.div_ceil(step) * step;
    }
}

/// Describes overlaps between ranges on the same date.
pub fn find_overlaps(entries: &[Entry]) -> Vec<String> {
    let mut by_day: BTreeMap<Option<&str>, Vec<&Entry>> = BTreeMap::new();
    for e in entries {
        by_day.entry(e.date.as_deref()).or_default().push(e);
    }
    let mut out = Vec::new();
    for (day, mut v) in by_day {
        v.sort_by_key(|e| (e.start, e.end));
        for w in v.windows(2) {
            if w[1].start < w[0].end {
                out.push(format!(
                    "{}: lines {} and {} overlap ({} - {} and {} - {})",
                    day.unwrap_or("no date"),
                    w[0].line,
                    w[1].line,
                    fmt_clock(w[0].start),
                    fmt_clock(w[0].end),
                    fmt_clock(w[1].start),
                    fmt_clock(w[1].end)
                ));
            }
        }
    }
    out
}

pub fn fmt_clock(m: u32) -> String {
    format!("{:02}:{:02}", (m / 60) % 24, m % 60)
}

pub fn fmt_hm(minutes: u32) -> String {
    format!("{}h{:02}m", minutes / 60, minutes % 60)
}

pub fn fmt_dec(minutes: u32) -> String {
    format!("{:.2}", minutes as f64 / 60.0)
}

#[derive(Debug, Default)]
pub struct Filter {
    pub from: Option<String>,
    pub to: Option<String>,
    pub project: Option<String>,
}

pub fn apply_filter(entries: Vec<Entry>, f: &Filter) -> Vec<Entry> {
    entries
        .into_iter()
        .filter(|e| {
            if f.from.is_some() || f.to.is_some() {
                match &e.date {
                    None => return false,
                    Some(d) => {
                        if let Some(from) = &f.from {
                            if d < from {
                                return false;
                            }
                        }
                        if let Some(to) = &f.to {
                            if d > to {
                                return false;
                            }
                        }
                    }
                }
            }
            if let Some(p) = &f.project {
                if !e.project.eq_ignore_ascii_case(p) {
                    return false;
                }
            }
            true
        })
        .collect()
}

/// Totals per project (case-insensitive, first spelling kept), sorted by minutes descending.
pub fn by_project(entries: &[Entry]) -> Vec<(String, u32)> {
    let mut map: BTreeMap<String, (String, u32)> = BTreeMap::new();
    for e in entries {
        let slot = map
            .entry(e.project.to_ascii_lowercase())
            .or_insert_with(|| (e.project.clone(), 0));
        slot.1 += e.minutes;
    }
    let mut v: Vec<(String, u32)> = map.into_values().collect();
    v.sort_by(|a, b| b.1.cmp(&a.1).then_with(|| a.0.cmp(&b.0)));
    v
}

/// Totals per date, ascending; undated entries last.
pub fn by_day(entries: &[Entry]) -> Vec<(String, u32)> {
    let mut map: BTreeMap<String, u32> = BTreeMap::new();
    let mut undated = 0;
    for e in entries {
        match &e.date {
            Some(d) => *map.entry(d.clone()).or_insert(0) += e.minutes,
            None => undated += e.minutes,
        }
    }
    let mut v: Vec<(String, u32)> = map.into_iter().collect();
    if undated > 0 {
        v.push(("(no date)".to_string(), undated));
    }
    v
}

pub fn total(entries: &[Entry]) -> u32 {
    entries.iter().map(|e| e.minutes).sum()
}

pub fn render_text(entries: &[Entry], rate: Option<f64>) -> String {
    if entries.is_empty() {
        return "No time entries found.\n".to_string();
    }
    let mut s = String::new();
    let projects = by_project(entries);
    let w = projects.iter().map(|p| p.0.chars().count()).max().unwrap_or(0).max(5);
    s.push_str("By project\n");
    for (p, m) in &projects {
        s.push_str(&format!("  {:<w$}  {:>8}  {:>7}\n", p, fmt_hm(*m), fmt_dec(*m), w = w));
    }
    s.push_str("\nBy day\n");
    for (d, m) in by_day(entries) {
        s.push_str(&format!("  {:<10}  {:>8}  {:>7}\n", d, fmt_hm(m), fmt_dec(m)));
    }
    let t = total(entries);
    s.push_str(&format!("\nTotal: {} ({} hours)\n", fmt_hm(t), fmt_dec(t)));
    if let Some(r) = rate {
        s.push_str(&format!("At {:.2} per hour: {:.2}\n", r, r * t as f64 / 60.0));
    }
    s
}

fn csv_field(s: &str) -> String {
    if s.contains(',') || s.contains('"') || s.contains('\n') {
        format!("\"{}\"", s.replace('"', "\"\""))
    } else {
        s.to_string()
    }
}

pub fn render_csv(entries: &[Entry]) -> String {
    let mut s = String::from("project,minutes,hours\n");
    for (p, m) in by_project(entries) {
        s.push_str(&format!("{},{},{}\n", csv_field(&p), m, fmt_dec(m)));
    }
    s
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn times() {
        assert_eq!(parse_time("9"), Ok(540));
        assert_eq!(parse_time("09:05"), Ok(545));
        assert_eq!(parse_time("12am"), Ok(0));
        assert_eq!(parse_time("12pm"), Ok(720));
        assert_eq!(parse_time("5:30PM"), Ok(1050));
        assert_eq!(parse_time("24:00"), Ok(1440));
        for bad in ["", "abc", "25", "24:30", "9:7", "9:60", "13pm", "0am", "9:", ":30", "123"] {
            assert!(parse_time(bad).is_err(), "{}", bad);
        }
    }

    #[test]
    fn dates() {
        assert!(is_valid_date("2024-02-29"));
        assert!(!is_valid_date("2025-02-29"));
        assert!(!is_valid_date("2026-00-10"));
        assert!(!is_valid_date("26-01-01"));
        assert!(!is_valid_date("2026/01/01"));
    }

    #[test]
    fn basic_entry() {
        let p = parse("2026-01-05\n9:00-12:30 acme: fix login page\n");
        assert!(p.errors.is_empty());
        let e = &p.entries[0];
        assert_eq!((e.minutes, e.project.as_str(), e.note.as_str()), (210, "acme", "fix login page"));
        assert_eq!(e.date.as_deref(), Some("2026-01-05"));
    }

    #[test]
    fn multiple_ranges_and_no_project() {
        let p = parse("9-10, 11-12\n");
        assert_eq!(p.entries.len(), 2);
        assert_eq!(p.entries[0].project, "(none)");
        assert_eq!(total(&p.entries), 120);
    }

    #[test]
    fn overnight() {
        let p = parse("22:00-01:30 oncall\n");
        assert!(p.entries[0].overnight);
        assert_eq!(p.entries[0].minutes, 210);
    }

    #[test]
    fn comments_and_blank() {
        let p = parse("# header\n\n9-10 a # trailing\n");
        assert_eq!(p.entries.len(), 1);
        assert_eq!(p.entries[0].project, "a");
    }

    #[test]
    fn errors() {
        let p = parse("hello world\n9-9 a\n2026-02-30\n9:00 a\n9-x a\n");
        assert_eq!(p.errors.len(), 5);
        assert!(p.entries.is_empty());
        assert_eq!(p.errors[0].line, 1);
    }

    #[test]
    fn unicode_does_not_panic() {
        let p = parse("9–10 café\n日本語\n9-10 \u{1F600}\n");
        assert_eq!(p.entries.len(), 2);
        assert_eq!(p.errors.len(), 1);
    }

    #[test]
    fn grouping_is_case_insensitive() {
        let p = parse("9-10 Acme\n10-11 acme\n11-11:30 beta\n");
        assert_eq!(by_project(&p.entries), vec![("Acme".to_string(), 120), ("beta".to_string(), 30)]);
    }

    #[test]
    fn rounding() {
        let mut p = parse("9:00-9:10 a\n10:00-10:30 a\n");
        round_up(&mut p.entries, 15);
        assert_eq!(p.entries[0].minutes, 15);
        assert_eq!(p.entries[1].minutes, 30);
    }

    #[test]
    fn undated_excluded_by_date_filter() {
        let p = parse("9-10 a\n2026-01-01\n9-10 b\n");
        let f = Filter { from: Some("2026-01-01".into()), ..Default::default() };
        let kept = apply_filter(p.entries, &f);
        assert_eq!(kept.len(), 1);
        assert_eq!(kept[0].project, "b");
    }

    #[test]
    fn overlaps_only_within_a_day() {
        let p = parse("2026-01-01\n9-11 a\n10-12 b\n2026-01-02\n9-11 c\n");
        assert_eq!(find_overlaps(&p.entries).len(), 1);
        let p = parse("2026-01-01\n9-10 a\n10-12 b\n");
        assert!(find_overlaps(&p.entries).is_empty());
    }

    #[test]
    fn csv_quotes() {
        let p = parse("9-10 a\"b\n");
        assert!(render_csv(&p.entries).contains("\"a\"\"b\",60,1.00"));
    }
}
