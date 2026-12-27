// Shared by qbs's local web pages: escaping and a small Markdown renderer.
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#39;' })[c]);

// Markdown: escape everything first, then add a small, known set of tags.
// link maps each link or image address, so a page can point relative ones at its own.
// ponytail: covers headings, lists (nested), tasks, quotes, fences, tables, code, bold/italic, links, images; swap for a library if notes need more.
// TASK matches the same task lines md() renders as checkboxes: whitespace must follow the box.
const TASK = /^((?:\s*>)*\s*(?:[-*+]|\d+[.)])\s+)\[([ xX])\](?=\s)/;
function md(src, link = href => href) {
  let task = 0;
  const safeHref = h => /^(https?:|mailto:|#|\/|\.)/i.test(h) || !h.includes(':') ? h : '#';
  const emphasis = s => esc(s)
    .replace(/\*\*(.+?)\*\*/g, '<strong>$1</strong>')
    .replace(/(^|[^*\w])\*(?!\s)(.+?)\*(?!\w)/g, '$1<em>$2</em>');
  // Code spans, links, and images are split out first, so emphasis never reaches inside them.
  const inline = s => s.split(/(`[^`]+`|!?\[[^\]]*\]\([^)\s]+\))/).map((part, i) => {
    if (i % 2 === 0) return emphasis(part);
    if (part[0] === '`') return `<code>${esc(part.slice(1, -1))}</code>`;
    const [, img, text, to] = part.match(/^(!?)\[([^\]]*)\]\(([^)\s]+)\)$/), href = link(to);
    if (img) return `<img src="${esc(safeHref(href))}" alt="${esc(text)}">`;
    return `<a href="${esc(safeHref(href))}" target="_blank" rel="noopener">${emphasis(text)}</a>`;
  }).join('');
  const isList = l => /^\s*([-*+]|\d+[.)])\s+/.test(l);
  const isBlock = l => /^(#{1,6}\s|```|>|\s*([-*_])(\s*\2){2,}\s*$)/.test(l) || isList(l);
  const indent = l => l.match(/^\s*/)[0].length;

  function blocks(lines) {
    const out = [];
    for (let i = 0; i < lines.length;) {
      const l = lines[i];
      let m;
      if (!l.trim()) { i++; continue; }
      if (/^```/.test(l)) {
        const code = [];
        for (i++; i < lines.length && !/^```/.test(lines[i]); i++) code.push(lines[i]);
        i++;
        out.push(`<pre><code>${esc(code.join('\n'))}</code></pre>`);
      } else if ((m = l.match(/^(#{1,6})\s+(.*?)\s*#*$/))) {
        out.push(`<h${m[1].length}>${inline(m[2])}</h${m[1].length}>`); i++;
      } else if (/^\s*([-*_])(\s*\1){2,}\s*$/.test(l)) {
        out.push('<hr>'); i++;
      } else if (/^>/.test(l)) {
        const q = [];
        for (; i < lines.length && /^>/.test(lines[i]); i++) q.push(lines[i].replace(/^>\s?/, ''));
        out.push(`<blockquote>${blocks(q)}</blockquote>`);
      } else if (/^\s*\|/.test(l) && /^\s*\|[\s:|-]+$/.test(lines[i + 1] ?? '')) {
        const row = (cell, line) => `<tr>${line.trim().replace(/^\||\|$/g, '').split(/(?<!\\)\|/).map(c => `<${cell}>${inline(c.trim().replace(/\\\|/g, '|'))}</${cell}>`).join('')}</tr>`;
        const rows = [row('th', l)];
        for (i += 2; i < lines.length && /^\s*\|/.test(lines[i]); i++) rows.push(row('td', lines[i]));
        out.push(`<table>${rows.join('')}</table>`);
      } else if (isList(l)) {
        const base = indent(l), tag = /^\s*\d/.test(l) ? 'ol' : 'ul', lis = [];
        while (i < lines.length && isList(lines[i]) && indent(lines[i]) === base) {
          const first = lines[i].replace(/^\s*([-*+]|\d+[.)])\s+/, ''), rest = [];
          for (i++; i < lines.length && lines[i].trim() && indent(lines[i]) > base; i++) rest.push(lines[i]);
          const t = first.match(/^\[([ xX])\]\s+(.*)/);
          const head = t ? `<input type="checkbox" data-task="${task++}"${t[1] === ' ' ? '' : ' checked'}> ${inline(t[2])}` : inline(first);
          lis.push(`<li${t ? ' class="task"' : ''}>${head}${rest.length ? blocks(dedent(rest)) : ''}</li>`);
        }
        out.push(`<${tag}>${lis.join('')}</${tag}>`);
      } else {
        const p = [];
        for (; i < lines.length && lines[i].trim() && (!p.length || !isBlock(lines[i])); i++) p.push(lines[i].trim());
        out.push(`<p>${inline(p.join(' '))}</p>`);
      }
    }
    return out.join('');
  }
  const dedent = ls => { const n = Math.min(...ls.map(indent)); return ls.map(l => l.slice(n)); };
  return blocks(String(src ?? '').replace(/\r/g, '').split('\n'));
}
