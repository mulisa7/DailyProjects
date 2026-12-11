'use strict';
const { flatten } = require('./parse');
const { normalizeUrl } = require('./normalize');

// sources: [{ name, tree }]. First occurrence wins for title and folder;
// the earliest add date across duplicates is kept.
function merge(sources, opts = {}) {
  const seen = new Map();
  const skipped = [];
  const stats = { total: 0, unique: 0, duplicates: 0, invalid: 0, perSource: {} };
  for (const { name, tree } of sources) {
    const links = flatten(tree);
    stats.perSource[name] = links.length;
    for (const l of links) {
      stats.total++;
      const key = normalizeUrl(l.url, opts);
      if (key === null) { stats.invalid++; skipped.push({ source: name, url: l.url, reason: 'unsupported or invalid URL' }); continue; }
      const prev = seen.get(key);
      if (!prev) {
        seen.set(key, { ...l, key, sources: [name], dupes: 0 });
      } else {
        prev.dupes++;
        stats.duplicates++;
        if (!prev.sources.includes(name)) prev.sources.push(name);
        if (l.addDate != null && (prev.addDate == null || l.addDate < prev.addDate)) prev.addDate = l.addDate;
        if (!prev.title && l.title) prev.title = l.title;
      }
    }
  }
  stats.unique = seen.size;
  return { entries: [...seen.values()], stats, skipped };
}

function toTree(entries) {
  const root = { children: new Map(), links: [] };
  for (const e of entries) {
    let n = root;
    for (const p of e.path) {
      if (!n.children.has(p)) n.children.set(p, { children: new Map(), links: [] });
      n = n.children.get(p);
    }
    n.links.push(e);
  }
  return root;
}

module.exports = { merge, toTree };
