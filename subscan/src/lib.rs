//! Find recurring charges (subscriptions) in a transaction CSV.
use std::collections::BTreeMap;

// ---------- dates ----------

#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord)]
pub struct Date {
    pub y: i32,
    pub m: u32,
    pub d: u32,
}

fn is_leap(y: i32) -> bool {
    (y % 4 == 0 && y % 100 != 0) || y % 400 == 0
}

fn days_in_month(y: i32, m: u32) -> u32 {
    match m {
        1 | 3 | 5 | 7 | 8 | 10 | 12 => 31,
        4 | 6 | 9 | 11 => 30,
        _ => {
            if is_leap(y) {
                29
            } else {
                28
            }
        }
    }
}

impl Date {
    pub fn new(y: i32, m: u32, d: u32) -> Option<Date> {
        if !(1..=12).contains(&m) || d == 0 || d > days_in_month(y, m) || !(1900..=2200).contains(&y) {
            return None;
        }
        Some(Date { y, m, d })
    }

    /// Days since 1970-01-01.
    pub fn to_days(self) -> i64 {
        let y = if self.m <= 2 { self.y as i64 - 1 } else { self.y as i64 };
        let era = if y >= 0 { y } else { y - 399 } / 400;
        let yoe = y - era * 400;
        let mp = (self.m as i64 + 9) % 12;
        let doy = (153 * mp + 2) / 5 + self.d as i64 - 1;
        let doe = yoe * 365 + yoe / 4 - yoe / 100 + doy;
        era * 146097 + doe - 719468
    }

    pub fn from_days(z: i64) -> Date {
        let z = z + 719468;
        let era = if z >= 0 { z } else { z - 146096 } / 146097;
        let doe = z - era * 146097;
        let yoe = (doe - doe / 1460 + doe / 36524 - doe / 146096) / 365;
        let y = yoe + era * 400;
        let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
        let mp = (5 * doy + 2) / 153;
        let d = (doy - (153 * mp + 2) / 5 + 1) as u32;
        let m = if mp < 10 { mp + 3 } else { mp - 9 } as u32;
        let y = if m <= 2 { y + 1 } else { y } as i32;
        Date { y, m, d }
    }

    pub fn iso(self) -> String {
        format!("{:04}-{:02}-{:02}", self.y, self.m, self.d)
    }

    pub fn parse_iso(s: &str) -> Option<Date> {
        let p: Vec<&str> = s.trim().split('-').collect();
        if p.len() != 3 || p[0].len() != 4 {
            return None;
        }
        Date::new(p[0].parse().ok()?, p[1].parse().ok()?, p[2].parse().ok()?)
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum DateOrder {
    Auto,
    DayFirst,
    MonthFirst,
}

enum Raw {
    Iso(Date),
    Slash(u32, u32, i32),
}

fn parse_raw_date(s: &str) -> Option<Raw> {
    let s = s.trim();
    // Drop a time part such as "2025-03-01 10:22:00" or "2025-03-01T10:22".
    let s = s.split([' ', 'T']).next().unwrap_or(s);
    if let Some(d) = Date::parse_iso(s) {
        return Some(Raw::Iso(d));
    }
    let sep = if s.contains('/') {
        '/'
    } else if s.contains('.') {
        '.'
    } else {
        return None;
    };
    let p: Vec<&str> = s.split(sep).collect();
    if p.len() != 3 || p[2].len() != 4 {
        return None;
    }
    Some(Raw::Slash(p[0].parse().ok()?, p[1].parse().ok()?, p[2].parse().ok()?))
}

/// Parse a whole column of dates. For dd/mm vs mm/dd the order is decided
/// from the whole column; if it cannot be decided, an error is returned.
pub fn parse_dates(values: &[String], order: DateOrder) -> Result<Vec<Date>, String> {
    let mut raws = Vec::new();
    for (i, v) in values.iter().enumerate() {
        match parse_raw_date(v) {
            Some(r) => raws.push(r),
            None => return Err(format!("row {}: cannot read date '{}'", i + 1, v)),
        }
    }
    let mut order = order;
    if order == DateOrder::Auto {
        let (mut first_big, mut second_big, mut any_slash) = (false, false, false);
        for r in &raws {
            if let Raw::Slash(a, b, _) = r {
                any_slash = true;
                if *a > 12 {
                    first_big = true;
                }
                if *b > 12 {
                    second_big = true;
                }
            }
        }
        if any_slash {
            order = match (first_big, second_big) {
                (true, false) => DateOrder::DayFirst,
                (false, true) => DateOrder::MonthFirst,
                (true, true) => return Err("dates mix day-first and month-first values".into()),
                (false, false) => {
                    return Err("slash dates are ambiguous (every value fits both dd/mm and mm/dd); use --day-first or --month-first".into())
                }
            };
        }
    }
    let mut out = Vec::new();
    for (i, r) in raws.into_iter().enumerate() {
        let d = match r {
            Raw::Iso(d) => Some(d),
            Raw::Slash(a, b, y) => {
                if order == DateOrder::DayFirst {
                    Date::new(y, b, a)
                } else {
                    Date::new(y, a, b)
                }
            }
        };
        out.push(d.ok_or_else(|| format!("row {}: invalid date '{}'", i + 1, values[i]))?);
    }
    Ok(out)
}

// ---------- CSV ----------

pub fn detect_delimiter(header: &str) -> char {
    let mut best = (',', 0);
    for c in [',', ';', '\t'] {
        let n = header.matches(c).count();
        if n > best.1 {
            best = (c, n);
        }
    }
    best.0
}

/// Parse CSV text with quoted fields (including embedded delimiters,
/// doubled quotes and newlines inside quotes).
pub fn parse_csv(text: &str, delim: char) -> Result<Vec<Vec<String>>, String> {
    let text = text.strip_prefix('\u{feff}').unwrap_or(text);
    let mut rows = Vec::new();
    let mut row: Vec<String> = Vec::new();
    let mut field = String::new();
    let mut in_q = false;
    let mut chars = text.chars().peekable();
    let mut line = 1;
    while let Some(c) = chars.next() {
        if in_q {
            if c == '"' {
                if chars.peek() == Some(&'"') {
                    field.push('"');
                    chars.next();
                } else {
                    in_q = false;
                }
            } else {
                if c == '\n' {
                    line += 1;
                }
                field.push(c);
            }
        } else if c == '"' && field.is_empty() {
            in_q = true;
        } else if c == delim {
            row.push(std::mem::take(&mut field));
        } else if c == '\n' || c == '\r' {
            if c == '\r' && chars.peek() == Some(&'\n') {
                chars.next();
            }
            line += 1;
            row.push(std::mem::take(&mut field));
            if !(row.len() == 1 && row[0].trim().is_empty()) {
                rows.push(std::mem::take(&mut row));
            } else {
                row.clear();
            }
        } else {
            field.push(c);
        }
    }
    if in_q {
        return Err(format!("unterminated quote (file ends inside a quoted field that started before line {})", line));
    }
    if !field.is_empty() || !row.is_empty() {
        row.push(field);
        if !(row.len() == 1 && row[0].trim().is_empty()) {
            rows.push(row);
        }
    }
    Ok(rows)
}

/// Parse an amount like "-12.99", "1,234.50", "12,99", "(5.00)", "$9.99".
pub fn parse_amount(s: &str) -> Option<f64> {
    let mut t = s.trim().to_string();
    if t.is_empty() {
        return None;
    }
    let mut neg = false;
    if t.starts_with('(') && t.ends_with(')') {
        neg = true;
        t = t[1..t.len() - 1].to_string();
    }
    t.retain(|c| !matches!(c, '$' | '€' | '£' | ' ' | '\u{a0}'));
    if let Some(r) = t.strip_prefix('-') {
        neg = !neg;
        t = r.to_string();
    } else if let Some(r) = t.strip_prefix('+') {
        t = r.to_string();
    }
    if t.ends_with('-') {
        neg = !neg;
        t.pop();
    }
    let (lc, ld) = (t.rfind(','), t.rfind('.'));
    let t = match (lc, ld) {
        (Some(c), Some(d)) => {
            if c > d {
                t.replace('.', "").replace(',', ".")
            } else {
                t.replace(',', "")
            }
        }
        (Some(c), None) => {
            // "12,99" is a decimal comma; "1,234" has a thousands separator.
            if t.len() - c - 1 == 3 {
                t.replace(',', "")
            } else {
                t.replace(',', ".")
            }
        }
        _ => t,
    };
    if t.is_empty() || !t.chars().all(|c| c.is_ascii_digit() || c == '.') || t.matches('.').count() > 1 {
        return None;
    }
    let v: f64 = t.parse().ok()?;
    Some(if neg { -v } else { v })
}

// ---------- transactions ----------

#[derive(Debug, Clone)]
pub struct Txn {
    pub date: Date,
    pub desc: String,
    /// Positive number: money spent.
    pub spent: f64,
}

fn find_col(header: &[String], names: &[&str]) -> Option<usize> {
    for n in names {
        if let Some(i) = header.iter().position(|h| h.trim().to_lowercase() == *n) {
            return Some(i);
        }
    }
    None
}

pub struct LoadOptions {
    pub order: DateOrder,
    pub date_col: Option<String>,
    pub desc_col: Option<String>,
    pub amount_col: Option<String>,
}

fn named_col(header: &[String], name: &str, what: &str) -> Result<usize, String> {
    header
        .iter()
        .position(|h| h.trim().eq_ignore_ascii_case(name))
        .ok_or_else(|| format!("no {} column named '{}' (columns: {})", what, name, header.join(", ")))
}

/// Read transactions from CSV text. Spending is detected from the sign:
/// if any amount is negative, negatives are spending and positives (refunds,
/// income) are ignored; if none is negative, all positive amounts are spending.
pub fn load_transactions(text: &str, opts: &LoadOptions) -> Result<Vec<Txn>, String> {
    let first_line = text.trim_start_matches('\u{feff}').lines().next().unwrap_or("");
    if first_line.trim().is_empty() {
        return Err("input is empty".into());
    }
    let rows = parse_csv(text, detect_delimiter(first_line))?;
    if rows.len() < 2 {
        return Err("input has a header but no transactions".into());
    }
    let header = &rows[0];
    let di = match &opts.date_col {
        Some(n) => named_col(header, n, "date")?,
        None => find_col(header, &["date", "transaction date", "posting date", "posted date", "booking date", "datum"])
            .ok_or_else(|| format!("cannot find a date column (columns: {}); use --date-col", header.join(", ")))?,
    };
    let si = match &opts.desc_col {
        Some(n) => named_col(header, n, "description")?,
        None => find_col(header, &["description", "payee", "merchant", "name", "memo", "details", "narrative", "reference"])
            .ok_or_else(|| format!("cannot find a description column (columns: {}); use --desc-col", header.join(", ")))?,
    };
    let ai = match &opts.amount_col {
        Some(n) => named_col(header, n, "amount")?,
        None => find_col(header, &["amount", "value", "debit", "withdrawal", "betrag"])
            .ok_or_else(|| format!("cannot find an amount column (columns: {}); use --amount-col", header.join(", ")))?,
    };
    let need = di.max(si).max(ai);
    let mut dates_raw = Vec::new();
    let mut descs = Vec::new();
    let mut amounts = Vec::new();
    for (n, r) in rows.iter().enumerate().skip(1) {
        if r.len() <= need {
            return Err(format!("line {}: expected at least {} columns, found {}", n + 1, need + 1, r.len()));
        }
        let amt = match parse_amount(&r[ai]) {
            Some(a) => a,
            None if r[ai].trim().is_empty() => continue, // e.g. empty debit cell on a credit row
            None => return Err(format!("line {}: cannot read amount '{}'", n + 1, r[ai])),
        };
        dates_raw.push(r[di].clone());
        descs.push(r[si].trim().to_string());
        amounts.push(amt);
    }
    if amounts.is_empty() {
        return Err("no rows with an amount".into());
    }
    let dates = parse_dates(&dates_raw, opts.order)?;
    let has_neg = amounts.iter().any(|a| *a < 0.0);
    let mut out = Vec::new();
    for i in 0..amounts.len() {
        let spent = if has_neg {
            if amounts[i] < 0.0 { -amounts[i] } else { continue }
        } else {
            amounts[i]
        };
        if spent <= 0.0 {
            continue;
        }
        out.push(Txn { date: dates[i], desc: descs[i].clone(), spent });
    }
    Ok(out)
}

// ---------- merchant normalisation ----------

/// Reduce a bank description to a stable merchant key:
/// lowercase, drop card/ref numbers, dates and common processor prefixes.
pub fn normalize_merchant(desc: &str) -> String {
    let lower = desc.to_lowercase();
    let mut s = lower.as_str();
    for p in ["pos purchase ", "pos ", "card purchase ", "debit card ", "recurring payment ", "payment to ", "paypal *", "sq *", "tst* "] {
        if let Some(r) = s.strip_prefix(p) {
            s = r;
        }
    }
    let mut words: Vec<String> = Vec::new();
    for w in s.split(|c: char| !c.is_alphanumeric()) {
        if w.is_empty() {
            continue;
        }
        // any token containing a digit is a reference, date or card number
        if w.chars().any(|c| c.is_ascii_digit()) {
            continue;
        }
        if matches!(w, "com" | "www" | "inc" | "ltd" | "llc" | "payment" | "purchase" | "ref") {
            continue;
        }
        words.push(w.to_string());
        if words.len() == 3 {
            break;
        }
    }
    words.join(" ")
}

// ---------- detection ----------

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Cadence {
    Weekly,
    Biweekly,
    Monthly,
    Quarterly,
    Yearly,
}

impl Cadence {
    pub fn name(self) -> &'static str {
        match self {
            Cadence::Weekly => "weekly",
            Cadence::Biweekly => "biweekly",
            Cadence::Monthly => "monthly",
            Cadence::Quarterly => "quarterly",
            Cadence::Yearly => "yearly",
        }
    }
    fn days(self) -> f64 {
        match self {
            Cadence::Weekly => 7.0,
            Cadence::Biweekly => 14.0,
            Cadence::Monthly => 30.4,
            Cadence::Quarterly => 91.3,
            Cadence::Yearly => 365.25,
        }
    }
    fn tolerance(self) -> f64 {
        match self {
            Cadence::Weekly => 1.0,
            Cadence::Biweekly => 2.0,
            Cadence::Monthly => 4.0,
            Cadence::Quarterly => 7.0,
            Cadence::Yearly => 12.0,
        }
    }
    fn per_year(self) -> f64 {
        365.25 / self.days()
    }
}

#[derive(Debug, Clone)]
pub struct Subscription {
    pub merchant: String,
    pub cadence: Cadence,
    pub count: usize,
    pub typical: f64,
    pub last_amount: f64,
    pub first: Date,
    pub last: Date,
    pub next: Date,
    pub annual_cost: f64,
    pub active: bool,
    pub price_changed: bool,
}

pub struct DetectOptions {
    pub min_count: usize,
    pub today: Date,
    /// Allowed relative deviation of an amount from the typical amount.
    pub amount_tolerance: f64,
}

fn median(v: &mut Vec<f64>) -> f64 {
    v.sort_by(|a, b| a.partial_cmp(b).unwrap());
    let n = v.len();
    if n % 2 == 1 {
        v[n / 2]
    } else {
        (v[n / 2 - 1] + v[n / 2]) / 2.0
    }
}

pub fn detect(txns: &[Txn], opts: &DetectOptions) -> Vec<Subscription> {
    let mut groups: BTreeMap<String, Vec<&Txn>> = BTreeMap::new();
    for t in txns {
        let k = normalize_merchant(&t.desc);
        if k.is_empty() {
            continue;
        }
        groups.entry(k).or_default().push(t);
    }
    let mut out = Vec::new();
    for (merchant, mut list) in groups {
        list.sort_by_key(|t| t.date);
        // Several charges on one day (double posting) count once.
        list.dedup_by(|a, b| a.date == b.date && (a.spent - b.spent).abs() < 0.005);
        if list.len() < opts.min_count.max(2) {
            continue;
        }
        let mut amts: Vec<f64> = list.iter().map(|t| t.spent).collect();
        let typical = median(&mut amts);
        let mut gaps: Vec<f64> = list.windows(2).map(|w| (w[1].date.to_days() - w[0].date.to_days()) as f64).collect();
        let med_gap = median(&mut gaps.clone());
        let cadence = [Cadence::Weekly, Cadence::Biweekly, Cadence::Monthly, Cadence::Quarterly, Cadence::Yearly]
            .into_iter()
            .find(|c| (med_gap - c.days()).abs() <= c.tolerance());
        let cadence = match cadence {
            Some(c) => c,
            None => continue,
        };
        gaps.sort_by(|a, b| a.partial_cmp(b).unwrap());
        let fits = gaps.iter().filter(|g| (**g - cadence.days()).abs() <= cadence.tolerance() * 1.5).count();
        if (fits as f64) / (gaps.len() as f64) < 0.7 {
            continue;
        }
        // Amounts must be reasonably consistent: most within tolerance of the typical amount.
        let near = list.iter().filter(|t| (t.spent - typical).abs() <= typical * opts.amount_tolerance).count();
        let last = list.last().unwrap();
        let recent_changed = (last.spent - typical).abs() > typical * 0.02 && near < list.len();
        if (near as f64) / (list.len() as f64) < 0.6 && !recent_changed {
            continue;
        }
        let next = Date::from_days(last.date.to_days() + cadence.days().round() as i64);
        let overdue_after = (cadence.days() + cadence.tolerance() * 2.0).ceil() as i64;
        let active = opts.today.to_days() - last.date.to_days() <= overdue_after;
        out.push(Subscription {
            merchant,
            cadence,
            count: list.len(),
            typical,
            last_amount: last.spent,
            first: list[0].date,
            last: last.date,
            next,
            annual_cost: last.spent * cadence.per_year(),
            active,
            price_changed: (last.spent - typical).abs() > typical * 0.02,
        });
    }
    out.sort_by(|a, b| b.annual_cost.partial_cmp(&a.annual_cost).unwrap());
    out
}

// ---------- output ----------

pub fn render_text(subs: &[Subscription], show_lapsed: bool) -> String {
    let shown: Vec<&Subscription> = subs.iter().filter(|s| s.active || show_lapsed).collect();
    if shown.is_empty() {
        return "No recurring charges found.\n".to_string();
    }
    let w = shown.iter().map(|s| s.merchant.len()).max().unwrap().max(8);
    let mut o = format!(
        "{:<w$}  {:<9}  {:>9}  {:>10}  {:<10}  {:<10}  {}\n",
        "MERCHANT", "CADENCE", "AMOUNT", "PER YEAR", "LAST", "NEXT", "NOTES",
        w = w
    );
    let mut total = 0.0;
    for s in &shown {
        let mut notes = Vec::new();
        if !s.active {
            notes.push("lapsed".to_string());
        } else {
            total += s.annual_cost;
        }
        if s.price_changed {
            notes.push(format!("price changed from {:.2}", s.typical));
        }
        o.push_str(&format!(
            "{:<w$}  {:<9}  {:>9.2}  {:>10.2}  {:<10}  {:<10}  {}\n",
            s.merchant,
            s.cadence.name(),
            s.last_amount,
            s.annual_cost,
            s.last.iso(),
            if s.active { s.next.iso() } else { "-".into() },
            notes.join(", "),
            w = w
        ));
    }
    o.push_str(&format!("\nActive total: {:.2} per year ({:.2} per month)\n", total, total / 12.0));
    o
}

fn json_str(s: &str) -> String {
    let mut o = String::from("\"");
    for c in s.chars() {
        match c {
            '"' => o.push_str("\\\""),
            '\\' => o.push_str("\\\\"),
            '\n' => o.push_str("\\n"),
            c if (c as u32) < 0x20 => o.push_str(&format!("\\u{:04x}", c as u32)),
            c => o.push(c),
        }
    }
    o.push('"');
    o
}

pub fn render_json(subs: &[Subscription]) -> String {
    let items: Vec<String> = subs
        .iter()
        .map(|s| {
            format!(
                "  {{\"merchant\": {}, \"cadence\": \"{}\", \"charges\": {}, \"typical_amount\": {:.2}, \"last_amount\": {:.2}, \"annual_cost\": {:.2}, \"first\": \"{}\", \"last\": \"{}\", \"next\": \"{}\", \"active\": {}, \"price_changed\": {}}}",
                json_str(&s.merchant), s.cadence.name(), s.count, s.typical, s.last_amount, s.annual_cost,
                s.first.iso(), s.last.iso(), s.next.iso(), s.active, s.price_changed
            )
        })
        .collect();
    if items.is_empty() {
        "[]\n".to_string()
    } else {
        format!("[\n{}\n]\n", items.join(",\n"))
    }
}
