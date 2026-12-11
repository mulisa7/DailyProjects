'use strict';
const TRACKING = /^(utm_[a-z]+|fbclid|gclid|dclid|msclkid|mc_cid|mc_eid|igshid|yclid|_hsenc|_hsmi|ref_src)$/i;

// Returns a key used to decide whether two bookmarks point at the same page,
// or null if the URL is not something we can compare (javascript:, place:, junk).
function normalizeUrl(raw, opts = {}) {
  const { keepWww = false, keepScheme = false, keepFragment = false } = opts;
  let u;
  try { u = new URL(String(raw).trim()); } catch { return null; }
  const proto = u.protocol;
  if (proto !== 'http:' && proto !== 'https:') {
    return /^(javascript|place|data):/i.test(proto) ? null : u.href;
  }
  let host = u.hostname.toLowerCase();
  if (!keepWww) host = host.replace(/^www\./, '');
  const params = [...u.searchParams.entries()].filter(([k]) => !TRACKING.test(k));
  params.sort((a, b) => (a[0] === b[0] ? a[1].localeCompare(b[1]) : a[0].localeCompare(b[0])));
  const qs = new URLSearchParams(params).toString();
  let path = u.pathname.replace(/\/+$/, '') || '';
  const scheme = keepScheme ? proto : 'https:';
  const port = u.port && !((proto === 'http:' && u.port === '80') || (proto === 'https:' && u.port === '443')) ? ':' + u.port : '';
  return `${scheme}//${host}${port}${path}${qs ? '?' + qs : ''}${keepFragment && u.hash ? u.hash : ''}`;
}

module.exports = { normalizeUrl };
