'use strict';
const { escapeHtml } = require('./parse');
const { toTree } = require('./merge');

function render(entries) {
  const lines = [
    '<!DOCTYPE NETSCAPE-Bookmark-file-1>',
    '<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">',
    '<TITLE>Bookmarks</TITLE>',
    '<H1>Bookmarks</H1>',
    '<DL><p>',
  ];
  const walk = (node, depth) => {
    const pad = '    '.repeat(depth);
    for (const l of node.links) {
      const add = l.addDate != null ? ` ADD_DATE="${l.addDate}"` : '';
      lines.push(`${pad}<DT><A HREF="${escapeHtml(l.url)}"${add}>${escapeHtml(l.title || l.url)}</A>`);
    }
    for (const [name, child] of node.children) {
      lines.push(`${pad}<DT><H3>${escapeHtml(name)}</H3>`, `${pad}<DL><p>`);
      walk(child, depth + 1);
      lines.push(`${pad}</DL><p>`);
    }
  };
  walk(toTree(entries), 1);
  lines.push('</DL><p>', '');
  return lines.join('\n');
}

module.exports = { render };
