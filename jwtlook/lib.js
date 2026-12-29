'use strict';

const B64URL = /^[A-Za-z0-9_-]*$/;

class TokenError extends Error {}

function cleanToken(raw) {
  let t = String(raw).trim();
  t = t.replace(/^authorization:\s*/i, '').replace(/^bearer\s+/i, '');
  t = t.replace(/^["']|["']$/g, '').trim();
  return t;
}

function b64urlDecode(s, what) {
  if (!B64URL.test(s)) throw new TokenError(`${what} is not base64url (found characters outside A-Z a-z 0-9 - _)`);
  if (s.length % 4 === 1) throw new TokenError(`${what} has an impossible base64 length`);
  return Buffer.from(s, 'base64url');
}

function parseJsonPart(s, what) {
  const buf = b64urlDecode(s, what);
  if (buf.length === 0) throw new TokenError(`${what} is empty`);
  let text;
  try {
    text = new TextDecoder('utf-8', { fatal: true }).decode(buf);
  } catch {
    throw new TokenError(`${what} is not valid UTF-8`);
  }
  let obj;
  try {
    obj = JSON.parse(text);
  } catch (e) {
    throw new TokenError(`${what} is not valid JSON (${e.message})`);
  }
  if (obj === null || typeof obj !== 'object' || Array.isArray(obj)) {
    throw new TokenError(`${what} must be a JSON object`);
  }
  return obj;
}

function parseToken(raw) {
  const t = cleanToken(raw);
  if (!t) throw new TokenError('empty input');
  const parts = t.split('.');
  if (parts.length === 5) {
    throw new TokenError('this looks like an encrypted token (JWE, 5 parts); the contents cannot be read without the key');
  }
  if (parts.length !== 3) {
    throw new TokenError(`expected 3 dot-separated parts, found ${parts.length}`);
  }
  const header = parseJsonPart(parts[0], 'header');
  const payload = parseJsonPart(parts[1], 'payload');
  const sig = parts[2];
  if (!B64URL.test(sig)) throw new TokenError('signature is not base64url');
  return { header, payload, signature: sig, signatureBytes: sig ? Buffer.from(sig, 'base64url').length : 0 };
}

const DAY = 86400;

function fmtDuration(sec) {
  const neg = sec < 0;
  let s = Math.abs(Math.round(sec));
  const units = [['d', 86400], ['h', 3600], ['m', 60], ['s', 1]];
  const out = [];
  for (const [n, v] of units) {
    if (s >= v) { out.push(`${Math.floor(s / v)}${n}`); s %= v; }
    if (out.length === 2) break;
  }
  return (neg ? '-' : '') + (out.join(' ') || '0s');
}

function isTime(v) {
  return typeof v === 'number' && Number.isFinite(v) && v >= 0 && v < 1e11;
}

function describeTimes(payload, nowSec) {
  const out = [];
  for (const k of ['iat', 'nbf', 'exp']) {
    if (!(k in payload)) continue;
    const v = payload[k];
    if (!isTime(v)) { out.push({ claim: k, value: v, valid: false }); continue; }
    const iso = new Date(v * 1000).toISOString();
    const diff = v - nowSec;
    out.push({
      claim: k, value: v, valid: true, iso,
      relative: diff >= 0 ? `in ${fmtDuration(diff)}` : `${fmtDuration(-diff)} ago`,
    });
  }
  return out;
}

const SAFE_ALGS = new Set(['HS256', 'HS384', 'HS512', 'RS256', 'RS384', 'RS512', 'ES256', 'ES384', 'ES512', 'PS256', 'PS384', 'PS512', 'EdDSA', 'ES256K']);

function audit(tok, nowSec, opts = {}) {
  const maxLife = (opts.maxLifetimeHours ?? 24) * 3600;
  const leeway = opts.leewaySeconds ?? 0;
  const f = [];
  const add = (severity, code, message) => f.push({ severity, code, message });
  const { header: h, payload: p } = tok;

  const alg = h.alg;
  if (alg === undefined) add('error', 'no-alg', 'header has no "alg" field');
  else if (typeof alg !== 'string') add('error', 'bad-alg', 'header "alg" is not a string');
  else if (alg.toLowerCase() === 'none') {
    add('error', 'alg-none', 'alg is "none": the token is unsigned and anyone can forge it');
    if (alg !== 'none') add('warn', 'alg-none-case', `alg is spelled "${alg}"; some libraries match "none" case-insensitively`);
  } else if (!SAFE_ALGS.has(alg)) add('warn', 'unknown-alg', `unrecognised alg "${alg}"`);

  const isNone = typeof alg === 'string' && alg.toLowerCase() === 'none';
  if (!isNone && tok.signature === '') add('error', 'empty-signature', `alg is ${alg} but the signature part is empty`);
  if (isNone && tok.signature !== '') add('warn', 'none-with-signature', 'alg is "none" but a signature is present');

  if (typeof alg === 'string') {
    const want = { HS256: 32, HS384: 48, HS512: 64, ES256: 64, ES384: 96, ES512: 132, RS256: null }[alg];
    if (want && tok.signature !== '' && tok.signatureBytes !== want) {
      add('warn', 'sig-length', `${alg} signatures are normally ${want} bytes, this one is ${tok.signatureBytes}`);
    }
  }

  for (const k of ['jku', 'x5u', 'jwk']) {
    if (k in h) add('warn', `header-${k}`, `header contains "${k}": a verifier that trusts it lets the token choose its own key`);
  }
  if (typeof h.kid === 'string' && /[\/\\']|\.\.|;|--/.test(h.kid)) {
    add('warn', 'odd-kid', 'kid contains path or SQL-like characters; make sure it is never used in a file path or query');
  }
  if ('crit' in h) add('info', 'crit', 'header has "crit": the verifier must understand every listed extension');

  for (const k of ['exp', 'nbf', 'iat']) {
    const millis = typeof p[k] === 'number' && p[k] >= 1e11;
    if (millis) add('error', `${k}-millis`, `"${k}" looks like milliseconds, not seconds`);
    else if (k in p && !isTime(p[k])) add('error', `bad-${k}`, `"${k}" must be a number of seconds since 1970 (got ${JSON.stringify(p[k])}); milliseconds are a common mistake`);
  }

  if (!('exp' in p)) add('warn', 'no-exp', 'no "exp" claim: the token never expires');
  else if (isTime(p.exp)) {
    if (p.exp + leeway < nowSec) add('error', 'expired', `expired ${fmtDuration(nowSec - p.exp)} ago`);
    else if (p.exp - nowSec < 300) add('info', 'expires-soon', `expires in ${fmtDuration(p.exp - nowSec)}`);
  }
  if (isTime(p.nbf) && p.nbf - leeway > nowSec) add('error', 'not-yet-valid', `not valid for another ${fmtDuration(p.nbf - nowSec)} (nbf)`);
  if (isTime(p.iat) && p.iat - leeway > nowSec) add('warn', 'iat-future', 'iat is in the future; check clock skew');
  if (isTime(p.exp) && isTime(p.iat)) {
    if (p.exp < p.iat) add('error', 'exp-before-iat', 'exp is earlier than iat');
    else if (p.exp - p.iat > maxLife) add('warn', 'long-lived', `lifetime is ${fmtDuration(p.exp - p.iat)}, longer than ${fmtDuration(maxLife)}`);
  }
  if (!('iss' in p)) add('info', 'no-iss', 'no "iss" claim');
  if (!('aud' in p)) add('info', 'no-aud', 'no "aud" claim: nothing stops the token being replayed against another service');
  if (!('sub' in p)) add('info', 'no-sub', 'no "sub" claim');

  const order = { error: 0, warn: 1, info: 2 };
  f.sort((a, b) => order[a.severity] - order[b.severity]);
  return f;
}

function inspect(raw, nowSec, opts) {
  const tok = parseToken(raw);
  return {
    header: tok.header,
    payload: tok.payload,
    signatureBytes: tok.signatureBytes,
    times: describeTimes(tok.payload, nowSec),
    findings: audit(tok, nowSec, opts),
  };
}

module.exports = { TokenError, cleanToken, parseToken, audit, inspect, describeTimes, fmtDuration };
