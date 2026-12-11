'use strict';
// Parses Netscape-format bookmark exports (Chrome, Firefox, Edge, Safari, Brave).
// Returns a tree: { type:'folder', name, children:[...] } and { type:'link', url, title, addDate }.

const ENTITIES = { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'", '#39': "'" };

function decode(s) {
  return s.replace(/&(#x[0-9a-f]+|#\d+|[a-z]+);/gi, (m, e) => {
    const k = e.toLowerCase();
    if (k[0] === '#') {
      const n = k[1] === 'x' ? parseInt(k.slice(2), 16) : parseInt(k.slice(1), 10);
      if (Number.isFinite(n) && n > 0 && n <= 0x10ffff) return String.fromCodePoint(n);
      return m;
    }
    return Object.prototype.hasOwnProperty.call(ENTITIES, k) ? ENTITIES[k] : m;
  });
}

function escapeHtml(s) {
  return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

function attrs(str) {
  const out = {};
  const re = /([a-zA-Z_:-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))/g;
  let m;
  while ((m = re.exec(str))) out[m[1].toLowerCase()] = decode(m[2] ?? m[3] ?? m[4] ?? '');
  return out;
}

function parse(html) {
  if (typeof html !== 'string') throw new TypeError('input must be a string');
  if (!/<dl[\s>]/i.test(html) || !/<a\s/i.test(html)) {
    throw new Error('no bookmarks found (expected a Netscape bookmark HTML export)');
  }
  const root = { type: 'folder', name: '', children: [] };
  const stack = [root];
  let pendingFolder = null;
  const re = /<(\/?)(dl|h3|a)\b([^>]*)>([\s\S]*?(?=<))?/gi;
  let m;
  while ((m = re.exec(html))) {
    const closing = m[1] === '/';
    const tag = m[2].toLowerCase();
    const text = m[4] || '';
    const top = stack[stack.length - 1];
    if (tag === 'h3' && !closing) {
      const f = { type: 'folder', name: decode(text.trim()), children: [] };
      top.children.push(f);
      pendingFolder = f;
    } else if (tag === 'dl') {
      if (!closing) {
        if (pendingFolder) { stack.push(pendingFolder); pendingFolder = null; }
        else if (stack.length === 1 && root.children.length === 0 && !root.opened) root.opened = true;
        else stack.push({ type: 'folder', name: '', children: [], anon: true, parent: top });
      } else if (stack.length > 1) {
        const f = stack.pop();
        if (f.anon) { for (const c of f.children) f.parent.children.push(c); }
      }
    } else if (tag === 'a' && !closing) {
      const a = attrs(m[3]);
      if (!a.href) continue;
      const add = parseInt(a.add_date, 10);
      top.children.push({ type: 'link', url: a.href.trim(), title: decode(text.trim()), addDate: Number.isFinite(add) ? add : null });
    }
  }
  return root;
}

function flatten(node, path = [], out = []) {
  for (const c of node.children) {
    if (c.type === 'folder') flatten(c, c.name ? path.concat(c.name) : path, out);
    else out.push({ ...c, path });
  }
  return out;
}

module.exports = { parse, flatten, escapeHtml, decode };
