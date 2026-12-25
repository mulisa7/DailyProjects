'use strict';

const DELIMS = [',', ';', '\t', '|'];

// Decode bytes to text. Returns { text, issues, bom }.
function decode(buf) {
  const issues = [];
  let bom = false;
  if (buf.length >= 2 && ((buf[0] === 0xff && buf[1] === 0xfe) || (buf[0] === 0xfe && buf[1] === 0xff))) {
    issues.push({ line: 1, code: 'utf16', message: 'file looks like UTF-16 (byte order mark FF FE or FE FF); convert it to UTF-8 first' });
    return { text: null, issues, bom };
  }
  let start = 0;
  if (buf.length >= 3 && buf[0] === 0xef && buf[1] === 0xbb && buf[2] === 0xbf) {
    bom = true;
    start = 3;
    issues.push({ line: 1, code: 'bom', severity: 'warning', message: 'file starts with a UTF-8 byte order mark; some tools will glue it onto the first header name' });
  }
  const body = buf.subarray(start);
  let text;
  try {
    text = new TextDecoder('utf-8', { fatal: true }).decode(body);
  } catch (e) {
    text = new TextDecoder('utf-8').decode(body);
    const line = firstBadLine(body);
    issues.push({ line, code: 'encoding', message: 'not valid UTF-8 (probably Latin-1 or Windows-1252); first bad byte is on this line' });
  }
  if (text.indexOf('\u0000') !== -1) {
    issues.push({ line: 1, code: 'binary', message: 'file contains NUL bytes; it is probably not a text CSV' });
  }
  return { text, issues, bom };
}

function firstBadLine(body) {
  const dec = new TextDecoder('utf-8', { fatal: true });
  let line = 1;
  let lineStart = 0;
  for (let i = 0; i <= body.length; i++) {
    if (i === body.length || body[i] === 0x0a) {
      try { dec.decode(body.subarray(lineStart, i)); } catch (e) { return line; }
      line++;
      lineStart = i + 1;
    }
  }
  return 1;
}

// Pick the delimiter whose per-line count is most consistent over the first lines.
function detectDelimiter(text) {
  const lines = text.split(/\r\n|\n|\r/).filter((l) => l.length > 0).slice(0, 20);
  let best = ',';
  let bestScore = 0;
  for (const d of DELIMS) {
    const counts = lines.map((l) => countOutsideQuotes(l, d));
    if (!counts.length || counts[0] === 0) continue;
    const same = counts.filter((c) => c === counts[0]).length;
    const score = same * 1000 + counts[0];
    if (score > bestScore) { bestScore = score; best = d; }
  }
  return best;
}

function countOutsideQuotes(line, d) {
  let q = false;
  let n = 0;
  for (const ch of line) {
    if (ch === '"') q = !q;
    else if (ch === d && !q) n++;
  }
  return n;
}

// Split text into records, collecting quote problems on the way.
function parse(text, delim) {
  const records = [];
  const issues = [];
  const eols = new Set();
  let line = 1;
  let fields = [];
  let field = '';
  let recStart = 1;
  let state = 'start'; // start | unq | q | afterq
  let sawAny = false;

  const endField = () => { fields.push(field); field = ''; };
  const endRecord = () => {
    endField();
    records.push({ line: recStart, fields, blank: fields.length === 1 && fields[0] === '' && !sawAny });
    fields = [];
    state = 'start';
    sawAny = false;
  };

  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (state === 'q') {
      if (ch === '"') {
        if (text[i + 1] === '"') { field += '"'; i++; } else state = 'afterq';
      } else {
        if (ch === '\n') line++;
        field += ch;
      }
      continue;
    }
    const isEol = ch === '\n' || ch === '\r';
    if (isEol) {
      if (ch === '\r' && text[i + 1] === '\n') { eols.add('CRLF'); i++; }
      else eols.add(ch === '\r' ? 'CR' : 'LF');
      endRecord();
      line++;
      recStart = line;
      continue;
    }
    if (ch === delim) { sawAny = true; endField(); state = 'start'; continue; }
    sawAny = true;
    if (state === 'start') {
      if (ch === '"') { state = 'q'; } else { field += ch; state = 'unq'; }
    } else if (state === 'unq') {
      if (ch === '"') {
        issues.push({ line, code: 'stray-quote', message: 'quote character inside an unquoted field; wrap the field in quotes and double the inner quote' });
      }
      field += ch;
    } else if (state === 'afterq') {
      issues.push({ line, code: 'text-after-quote', message: 'text after a closing quote in the same field' });
      field += ch;
      state = 'unq';
    }
  }
  if (state === 'q') {
    issues.push({ line: recStart, code: 'unterminated-quote', message: 'quoted field starting here is never closed; everything after it is read as one field' });
    endRecord();
  } else if (state !== 'start' || fields.length > 0 || field !== '') {
    endRecord();
  }
  return { records, issues, eols };
}

function check(buf, opts = {}) {
  const dec = decode(buf);
  const issues = dec.issues.map((i) => ({ severity: 'error', ...i }));
  const result = { delimiter: null, header: [], rows: 0, issues };
  if (dec.text === null) return finish(result);
  if (dec.text.length === 0 || dec.text.trim() === '') {
    issues.push({ severity: 'error', line: 1, code: 'empty', message: 'file is empty' });
    return finish(result);
  }

  const delim = opts.delimiter || detectDelimiter(dec.text);
  result.delimiter = delim;
  const p = parse(dec.text, delim);
  for (const i of p.issues) issues.push({ severity: 'error', ...i });
  if (p.eols.size > 1) {
    issues.push({ severity: 'warning', line: 1, code: 'mixed-eol', message: 'mixed line endings (' + [...p.eols].sort().join(', ') + ')' });
  }

  let recs = p.records;
  // drop trailing blank records (a final newline is normal)
  while (recs.length && recs[recs.length - 1].blank) recs = recs.slice(0, -1);
  if (!recs.length) {
    issues.push({ severity: 'error', line: 1, code: 'empty', message: 'file has no records' });
    return finish(result);
  }

  const header = recs[0].fields;
  result.header = header;
  const seen = new Map();
  header.forEach((h, idx) => {
    const name = h;
    if (name.trim() === '') {
      issues.push({ severity: 'error', line: recs[0].line, code: 'empty-header', message: 'header column ' + (idx + 1) + ' has no name' });
      return;
    }
    if (name !== name.trim()) {
      issues.push({ severity: 'warning', line: recs[0].line, code: 'header-space', message: 'header "' + name + '" has leading or trailing spaces' });
    }
    const key = name.trim().toLowerCase();
    if (seen.has(key)) {
      issues.push({ severity: 'error', line: recs[0].line, code: 'duplicate-header', message: 'header "' + name.trim() + '" repeats column ' + seen.get(key) + ' (column ' + (idx + 1) + ')' });
    } else seen.set(key, idx + 1);
  });

  const width = opts.columns || header.length;
  for (let r = 1; r < recs.length; r++) {
    const rec = recs[r];
    if (rec.blank) {
      issues.push({ severity: 'warning', line: rec.line, code: 'blank-line', message: 'blank line between records' });
      continue;
    }
    result.rows++;
    if (rec.fields.length !== width) {
      issues.push({ severity: 'error', line: rec.line, code: 'ragged', message: 'expected ' + width + ' fields, found ' + rec.fields.length });
    }
  }
  return finish(result);
}

function finish(result) {
  result.issues.sort((a, b) => a.line - b.line);
  return result;
}

module.exports = { check, decode, detectDelimiter, parse };
