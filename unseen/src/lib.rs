//! Detection of invisible or direction-changing Unicode characters in text.

use std::fmt;

#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord)]
pub enum Severity {
    Low,
    Medium,
    High,
}

impl Severity {
    pub fn parse(s: &str) -> Option<Severity> {
        match s.to_ascii_lowercase().as_str() {
            "low" => Some(Severity::Low),
            "medium" => Some(Severity::Medium),
            "high" => Some(Severity::High),
            _ => None,
        }
    }
}

impl fmt::Display for Severity {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(match self {
            Severity::Low => "low",
            Severity::Medium => "medium",
            Severity::High => "high",
        })
    }
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Finding {
    pub line: usize,
    pub col: usize,
    pub code: u32,
    pub name: &'static str,
    pub severity: Severity,
    /// The line with every flagged character replaced by a visible <U+XXXX> marker.
    pub context: String,
}

/// Characters that look like part of an emoji sequence, used to avoid
/// flagging ordinary emoji joiners and variation selectors.
fn emoji_like(c: char) -> bool {
    let u = c as u32;
    (0x1F000..=0x1FAFF).contains(&u)
        || (0x2600..=0x27BF).contains(&u)
        || (0x2190..=0x21FF).contains(&u)
        || (0x2B00..=0x2BFF).contains(&u)
        || u == 0x00A9
        || u == 0x00AE
        || u == 0x203C
        || u == 0x2049
        || u == 0x2122
}

fn keycap_base(c: char) -> bool {
    c.is_ascii_digit() || c == '#' || c == '*'
}

/// Classify one character. `prev` and `next` are the neighbours on the same line.
pub fn classify(c: char, prev: Option<char>, next: Option<char>) -> Option<(&'static str, Severity)> {
    use Severity::*;
    let u = c as u32;
    let r = match u {
        0x202A => ("LEFT-TO-RIGHT EMBEDDING", High),
        0x202B => ("RIGHT-TO-LEFT EMBEDDING", High),
        0x202C => ("POP DIRECTIONAL FORMATTING", High),
        0x202D => ("LEFT-TO-RIGHT OVERRIDE", High),
        0x202E => ("RIGHT-TO-LEFT OVERRIDE", High),
        0x2066 => ("LEFT-TO-RIGHT ISOLATE", High),
        0x2067 => ("RIGHT-TO-LEFT ISOLATE", High),
        0x2068 => ("FIRST STRONG ISOLATE", High),
        0x2069 => ("POP DIRECTIONAL ISOLATE", High),
        0x200E => ("LEFT-TO-RIGHT MARK", Medium),
        0x200F => ("RIGHT-TO-LEFT MARK", Medium),
        0x061C => ("ARABIC LETTER MARK", Medium),
        0x200B => ("ZERO WIDTH SPACE", Medium),
        0x2060 => ("WORD JOINER", Medium),
        0xFEFF => ("ZERO WIDTH NO-BREAK SPACE (BOM)", Medium),
        0x00AD => ("SOFT HYPHEN", Medium),
        0x180E => ("MONGOLIAN VOWEL SEPARATOR", Medium),
        0x2061 => ("FUNCTION APPLICATION", Medium),
        0x2062 => ("INVISIBLE TIMES", Medium),
        0x2063 => ("INVISIBLE SEPARATOR", Medium),
        0x2064 => ("INVISIBLE PLUS", Medium),
        0x3164 => ("HANGUL FILLER", Medium),
        0xFFA0 => ("HALFWIDTH HANGUL FILLER", Medium),
        0x115F => ("HANGUL CHOSEONG FILLER", Medium),
        0x1160 => ("HANGUL JUNGSEONG FILLER", Medium),
        0x200C => {
            // Legitimate in Persian and some Indic scripts between letters.
            let letters = prev.map_or(false, |p| !p.is_ascii() && p.is_alphabetic())
                && next.map_or(false, |n| !n.is_ascii() && n.is_alphabetic());
            ("ZERO WIDTH NON-JOINER", if letters { Low } else { Medium })
        }
        0x200D => {
            let emoji = prev.map_or(false, |p| emoji_like(p) || p as u32 == 0xFE0F)
                && next.map_or(false, emoji_like);
            if emoji {
                return None;
            }
            ("ZERO WIDTH JOINER", Medium)
        }
        0xFE0E | 0xFE0F => {
            let ok = prev.map_or(false, |p| emoji_like(p) || keycap_base(p));
            if ok {
                return None;
            }
            ("VARIATION SELECTOR (no emoji before it)", High)
        }
        0xFE00..=0xFE0D => ("VARIATION SELECTOR", High),
        0xE0100..=0xE01EF => ("VARIATION SELECTOR SUPPLEMENT", High),
        0xE0000..=0xE007F => ("TAG CHARACTER", High),
        0xE000..=0xF8FF | 0xF0000..=0xFFFFD | 0x100000..=0x10FFFD => ("PRIVATE USE CHARACTER", High),
        0x00A0 => ("NO-BREAK SPACE", Low),
        0x1680 | 0x2000..=0x200A | 0x202F | 0x205F | 0x3000 => ("NON-STANDARD SPACE", Low),
        0x2028 => ("LINE SEPARATOR", Medium),
        0x2029 => ("PARAGRAPH SEPARATOR", Medium),
        0x0000..=0x0008 | 0x000B | 0x000C | 0x000E..=0x001F | 0x007F => ("CONTROL CHARACTER", Medium),
        0x0080..=0x009F => ("C1 CONTROL CHARACTER", Medium),
        _ => return None,
    };
    Some(r)
}

/// Scan text and return findings at or above `min`. A BOM as the very first
/// character of the text is reported as low severity, anywhere else as medium.
pub fn scan_text(text: &str, min: Severity) -> Vec<Finding> {
    let mut out = Vec::new();
    for (i, raw_line) in text.split('\n').enumerate() {
        let line = raw_line.strip_suffix('\r').unwrap_or(raw_line);
        let chars: Vec<char> = line.chars().collect();
        let mut hits: Vec<(usize, u32, &'static str, Severity)> = Vec::new();
        for (j, &c) in chars.iter().enumerate() {
            let prev = if j > 0 { Some(chars[j - 1]) } else { None };
            let next = chars.get(j + 1).copied();
            if let Some((name, mut sev)) = classify(c, prev, next) {
                if c == '\u{FEFF}' && i == 0 && j == 0 {
                    sev = Severity::Low;
                }
                hits.push((j, c as u32, name, sev));
            }
        }
        if hits.is_empty() {
            continue;
        }
        let context = sanitize(&chars, &hits);
        for (j, code, name, sev) in hits {
            if sev >= min {
                out.push(Finding { line: i + 1, col: j + 1, code, name, severity: sev, context: context.clone() });
            }
        }
    }
    out
}

fn sanitize(chars: &[char], hits: &[(usize, u32, &'static str, Severity)]) -> String {
    let mut s = String::new();
    for (j, &c) in chars.iter().enumerate() {
        if hits.iter().any(|h| h.0 == j) {
            s.push_str(&format!("<U+{:04X}>", c as u32));
        } else if c == '\t' {
            s.push(' ');
        } else {
            s.push(c);
        }
    }
    // Keep output short for minified lines.
    if s.chars().count() > 100 {
        let cut: String = s.chars().take(100).collect();
        return format!("{}...", cut);
    }
    s
}
