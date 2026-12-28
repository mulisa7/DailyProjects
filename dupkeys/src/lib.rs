//! JSON scanner that reports duplicate object keys and syntax errors
//! with line/column positions. Strict JSON, optional NDJSON mode.

use std::collections::HashMap;

#[derive(Debug, Clone, PartialEq)]
pub struct Dup {
    pub path: String,
    pub key: String,
    pub first: (usize, usize),
    pub again: (usize, usize),
    /// true when the keys are equal only after case folding
    pub case_only: bool,
}

#[derive(Debug, Clone, PartialEq)]
pub struct SyntaxError {
    pub line: usize,
    pub col: usize,
    pub msg: String,
}

#[derive(Debug, Default)]
pub struct Options {
    pub fold_case: bool,
}

struct P<'a> {
    s: &'a [u8],
    i: usize,
    line: usize,
    col: usize,
    depth: usize,
    dups: Vec<Dup>,
    opts: &'a Options,
}

const MAX_DEPTH: usize = 512;

impl<'a> P<'a> {
    fn err<T>(&self, msg: &str) -> Result<T, SyntaxError> {
        Err(SyntaxError { line: self.line, col: self.col, msg: msg.to_string() })
    }
    fn peek(&self) -> Option<u8> {
        self.s.get(self.i).copied()
    }
    fn bump(&mut self) -> Option<u8> {
        let b = self.peek()?;
        self.i += 1;
        if b == b'\n' {
            self.line += 1;
            self.col = 1;
        } else if (b & 0xC0) != 0x80 {
            self.col += 1; // count characters, not UTF-8 continuation bytes
        }
        Some(b)
    }
    fn ws(&mut self) {
        while matches!(self.peek(), Some(b' ' | b'\t' | b'\n' | b'\r')) {
            self.bump();
        }
    }
    fn value(&mut self, path: &str) -> Result<(), SyntaxError> {
        self.ws();
        match self.peek() {
            None => self.err("unexpected end of input, expected a value"),
            Some(b'{') => self.object(path),
            Some(b'[') => self.array(path),
            Some(b'"') => self.string().map(|_| ()),
            Some(b't') => self.lit("true"),
            Some(b'f') => self.lit("false"),
            Some(b'n') => self.lit("null"),
            Some(b'-' | b'0'..=b'9') => self.number(),
            Some(c) => self.err(&format!("unexpected character {:?}", c as char)),
        }
    }
    fn lit(&mut self, w: &str) -> Result<(), SyntaxError> {
        for b in w.bytes() {
            if self.peek() != Some(b) {
                return self.err(&format!("invalid literal, expected {}", w));
            }
            self.bump();
        }
        Ok(())
    }
    fn number(&mut self) -> Result<(), SyntaxError> {
        if self.peek() == Some(b'-') {
            self.bump();
        }
        match self.peek() {
            Some(b'0') => {
                self.bump();
                if matches!(self.peek(), Some(b'0'..=b'9')) {
                    return self.err("leading zeros are not allowed in numbers");
                }
            }
            Some(b'1'..=b'9') => self.digits(),
            _ => return self.err("invalid number"),
        }
        if self.peek() == Some(b'.') {
            self.bump();
            if !matches!(self.peek(), Some(b'0'..=b'9')) {
                return self.err("expected digits after decimal point");
            }
            self.digits();
        }
        if matches!(self.peek(), Some(b'e' | b'E')) {
            self.bump();
            if matches!(self.peek(), Some(b'+' | b'-')) {
                self.bump();
            }
            if !matches!(self.peek(), Some(b'0'..=b'9')) {
                return self.err("expected digits in exponent");
            }
            self.digits();
        }
        Ok(())
    }
    fn digits(&mut self) {
        while matches!(self.peek(), Some(b'0'..=b'9')) {
            self.bump();
        }
    }
    fn hex4(&mut self) -> Result<u32, SyntaxError> {
        let mut v = 0;
        for _ in 0..4 {
            match self.peek().and_then(|c| (c as char).to_digit(16)) {
                Some(d) => v = v * 16 + d,
                None => return self.err("invalid \\u escape"),
            }
            self.bump();
        }
        Ok(v)
    }
    /// Parses a string and returns its decoded content, so "a" and "\u0061" match.
    fn string(&mut self) -> Result<String, SyntaxError> {
        self.bump(); // opening quote
        let mut out: Vec<u8> = Vec::new();
        loop {
            match self.peek() {
                None => return self.err("unterminated string"),
                Some(b'"') => {
                    self.bump();
                    return Ok(String::from_utf8_lossy(&out).into_owned());
                }
                Some(c) if c < 0x20 => return self.err("control character in string"),
                Some(b'\\') => {
                    self.bump();
                    let e = match self.bump() {
                        Some(e) => e,
                        None => return self.err("unterminated escape"),
                    };
                    match e {
                        b'"' => out.push(b'"'),
                        b'\\' => out.push(b'\\'),
                        b'/' => out.push(b'/'),
                        b'b' => out.push(8),
                        b'f' => out.push(12),
                        b'n' => out.push(b'\n'),
                        b'r' => out.push(b'\r'),
                        b't' => out.push(b'\t'),
                        b'u' => {
                            let mut cp = self.hex4()?;
                            if (0xD800..0xDC00).contains(&cp) {
                                if self.peek() == Some(b'\\') {
                                    self.bump();
                                    if self.bump() != Some(b'u') {
                                        return self.err("invalid surrogate pair");
                                    }
                                    let lo = self.hex4()?;
                                    if !(0xDC00..0xE000).contains(&lo) {
                                        return self.err("invalid surrogate pair");
                                    }
                                    cp = 0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00);
                                } else {
                                    cp = 0xFFFD;
                                }
                            } else if (0xDC00..0xE000).contains(&cp) {
                                cp = 0xFFFD;
                            }
                            let ch = char::from_u32(cp).unwrap_or('\u{FFFD}');
                            let mut buf = [0u8; 4];
                            out.extend_from_slice(ch.encode_utf8(&mut buf).as_bytes());
                        }
                        _ => return self.err("invalid escape sequence"),
                    }
                }
                Some(c) => {
                    self.bump();
                    out.push(c);
                }
            }
        }
    }
    fn array(&mut self, path: &str) -> Result<(), SyntaxError> {
        self.enter()?;
        self.bump();
        self.ws();
        if self.peek() == Some(b']') {
            self.bump();
            self.depth -= 1;
            return Ok(());
        }
        let mut idx = 0;
        loop {
            self.value(&format!("{}[{}]", path, idx))?;
            idx += 1;
            self.ws();
            match self.peek() {
                Some(b',') => {
                    self.bump();
                    self.ws();
                    if self.peek() == Some(b']') {
                        return self.err("trailing comma before ']'");
                    }
                }
                Some(b']') => {
                    self.bump();
                    self.depth -= 1;
                    return Ok(());
                }
                None => return self.err("unterminated array"),
                _ => return self.err("expected ',' or ']'"),
            }
        }
    }
    fn enter(&mut self) -> Result<(), SyntaxError> {
        self.depth += 1;
        if self.depth > MAX_DEPTH {
            return self.err("nesting too deep");
        }
        Ok(())
    }
    fn object(&mut self, path: &str) -> Result<(), SyntaxError> {
        self.enter()?;
        self.bump();
        self.ws();
        if self.peek() == Some(b'}') {
            self.bump();
            self.depth -= 1;
            return Ok(());
        }
        // exact key -> position; folded key -> (original key, position)
        let mut seen: HashMap<String, (usize, usize)> = HashMap::new();
        let mut folded: HashMap<String, (String, (usize, usize))> = HashMap::new();
        loop {
            self.ws();
            if self.peek() != Some(b'"') {
                return match self.peek() {
                    None => self.err("unterminated object"),
                    Some(b'}') => self.err("trailing comma before '}'"),
                    _ => self.err("expected a string key"),
                };
            }
            let pos = (self.line, self.col);
            let key = self.string()?;
            self.ws();
            if self.peek() != Some(b':') {
                return self.err("expected ':' after key");
            }
            self.bump();
            let child = if path.is_empty() { format!(".{}", key) } else { format!("{}.{}", path, key) };
            if let Some(&first) = seen.get(&key) {
                self.dups.push(Dup { path: path_or_root(path), key: key.clone(), first, again: pos, case_only: false });
            } else {
                seen.insert(key.clone(), pos);
                if self.opts.fold_case {
                    let f = key.to_lowercase();
                    if let Some((orig, first)) = folded.get(&f) {
                        self.dups.push(Dup { path: path_or_root(path), key: orig.clone(), first: *first, again: pos, case_only: true });
                    } else {
                        folded.insert(f, (key.clone(), pos));
                    }
                }
            }
            self.value(&child)?;
            self.ws();
            match self.peek() {
                Some(b',') => {
                    self.bump();
                }
                Some(b'}') => {
                    self.bump();
                    self.depth -= 1;
                    return Ok(());
                }
                None => return self.err("unterminated object"),
                _ => return self.err("expected ',' or '}'"),
            }
        }
    }
}

fn path_or_root(p: &str) -> String {
    if p.is_empty() { "(root)".to_string() } else { p.to_string() }
}

/// Scan one JSON document. Returns duplicates found (in document order),
/// or the first syntax error (duplicates found before it are still returned).
pub fn scan(text: &str, opts: &Options) -> (Vec<Dup>, Option<SyntaxError>) {
    scan_from(text, opts, 1)
}

fn scan_from(text: &str, opts: &Options, first_line: usize) -> (Vec<Dup>, Option<SyntaxError>) {
    let text = text.strip_prefix('\u{FEFF}').unwrap_or(text);
    let mut p = P { s: text.as_bytes(), i: 0, line: first_line, col: 1, depth: 0, dups: vec![], opts };
    let r = p.value("").and_then(|_| {
        p.ws();
        if p.peek().is_some() { p.err("unexpected data after the JSON value") } else { Ok(()) }
    });
    (p.dups, r.err())
}

/// Scan newline-delimited JSON: each non-blank line is its own document.
pub fn scan_ndjson(text: &str, opts: &Options) -> (Vec<Dup>, Vec<SyntaxError>) {
    let mut dups = vec![];
    let mut errs = vec![];
    for (n, line) in text.lines().enumerate() {
        if line.trim().is_empty() {
            continue;
        }
        let (d, e) = scan_from(line, opts, n + 1);
        dups.extend(d);
        errs.extend(e);
    }
    (dups, errs)
}
