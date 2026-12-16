import type { Attachment, TextFormatting } from './types';

export function escapeHtml(input: string): string {
  return input
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function resolveImageSrc(rawTarget: string, attachments?: Attachment[]): string | null {
  const target = rawTarget.trim();
  if (!target) return null;

  // 1. Match attached image filename (exact or case-insensitive basename) -> proxy via /api/attachments/{id}
  if (attachments && attachments.length > 0) {
    const cleanName = target.split('/').pop() ?? target;
    const lowerTarget = cleanName.toLowerCase();
    const matched = attachments.find((a) => a.filename.toLowerCase() === lowerTarget);
    if (matched) {
      return `./api/attachments/${matched.id}`;
    }
  }

  // 2. Allow safe http(s) external image URLs only
  if (/^https?:\/\/[^\s<>"')]+$/i.test(target)) {
    return target;
  }
  return null;
}

function buildImgTag(src: string, alt: string, widthPx?: string): string {
  const safeSrc = escapeHtml(src);
  const safeAlt = escapeHtml(alt || 'image');
  const styleAttr = widthPx ? ` style="max-width:min(100%,${escapeHtml(widthPx)})"` : '';
  return `<img class="md-img" src="${safeSrc}" alt="${safeAlt}" loading="lazy"${styleAttr} />`;
}

// Protect inline code spans so emphasis/links do not corrupt code text.
function withCodePlaceholders(
  escaped: string,
  pattern: RegExp,
  transform: (text: string) => string
): string {
  const slots: string[] = [];
  const masked = escaped.replace(pattern, (_m, inner: string) => {
    const idx = slots.length;
    slots.push(`<code>${inner}</code>`);
    return `\u0000CODE${idx}\u0000`;
  });
  const transformed = transform(masked);
  return transformed.replace(/\u0000CODE(\d+)\u0000/g, (_m, idxStr: string) => slots[Number(idxStr)] ?? '');
}

function renderMarkdownInline(raw: string, attachments?: Attachment[]): string {
  const escaped = escapeHtml(raw);
  return withCodePlaceholders(escaped, /`([^`\n]+)`/g, (text) => {
    // Markdown images: ![alt](target)
    let out = text.replace(/!\[([^\]]*)\]\(([^)\s]+)\)/g, (_m, alt: string, target: string) => {
      const src = resolveImageSrc(target, attachments);
      if (!src) return `<span class="muted">[image: ${alt || target}]</span>`;
      return buildImgTag(src, alt);
    });
    // Markdown links: [label](https://...)
    out = out.replace(
      /\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)/g,
      '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>'
    );
    // Bold: **text** or __text__
    out = out.replace(/\*\*([^*\n]+)\*\*/g, '<strong>$1</strong>');
    out = out.replace(/__([^_\n]+)__/g, '<strong>$1</strong>');
    // Strikethrough: ~~text~~
    out = out.replace(/~~([^~\n]+)~~/g, '<del>$1</del>');
    // Italic: *text* (not inside HTML tags)
    out = out.replace(/(^|[\s(「（])\*([^\s*][^*\n]*?)\*(?=[\s).,。、）」]|$)/g, '$1<em>$2</em>');
    // Bare http(s) URLs (not already inside href="..." or src="...")
    out = out.replace(
      /(^|[\s(])(https?:\/\/[^\s<)]+)/g,
      '$1<a href="$2" target="_blank" rel="noopener noreferrer">$2</a>'
    );
    return out;
  });
}

function renderTextileInline(raw: string, attachments?: Attachment[]): string {
  const escaped = escapeHtml(raw);
  return withCodePlaceholders(escaped, /@([^@\n]+)@/g, (text) => {
    // Textile images: !{width:400px}file.png(alt)! or !>file.png! or !file.png!
    let out = text.replace(
      /!(?:[<>]|=)?(?:\{([^}]+)\})?([^\s!()]+)(?:\(([^)]+)\))?!/g,
      (_m, styleSpec: string | undefined, target: string, alt: string | undefined) => {
        // Only treat as image if it looks like an image file or URL or matches an attachment
        const src = resolveImageSrc(target, attachments);
        if (!src) return _m;
        let widthPx: string | undefined;
        if (styleSpec) {
          const wm = styleSpec.match(/width\s*:\s*(\d+(?:px|%))/i);
          if (wm) widthPx = wm[1];
        }
        return buildImgTag(src, alt || target, widthPx);
      }
    );
    // Textile links: &quot;label&quot;:https://...
    out = out.replace(
      /&quot;([^&]+?)&quot;:(https?:\/\/[^\s<)]+)/g,
      '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>'
    );
    // Bold: *text* (allow CJK adjacency too)
    out = out.replace(/(^|[^\w*])\*([^\s*][^*\n]*?[^\s*]|\S)\*(?=[^\w*]|$)/g, '$1<strong>$2</strong>');
    // Italic: _text_
    out = out.replace(/(^|[\s(「（])_([^\s_][^_\n]*?)_(?=[\s).,。、）」]|$)/g, '$1<em>$2</em>');
    // Underline: +text+
    out = out.replace(/(^|[\s(「（])\+([^\s+][^+\n]*?)\+(?=[\s).,。、）」]|$)/g, '$1<u>$2</u>');
    // Strikethrough: -text-
    out = out.replace(/(^|[\s(「（])-([^\s-][^-\n]*?)-(?=[\s).,。、）」]|$)/g, '$1<del>$2</del>');
    // Bare http(s) URLs
    out = out.replace(
      /(^|[\s(])(https?:\/\/[^\s<)]+)/g,
      '$1<a href="$2" target="_blank" rel="noopener noreferrer">$2</a>'
    );
    return out;
  });
}

function looksLikeTextile(raw: string): boolean {
  if (/^h[1-6]\.\s+/m.test(raw)) return true;
  if (/^bq\.\s+/m.test(raw)) return true;
  if (/^\|_\./m.test(raw)) return true;
  if (/"[^"\n]+":https?:\/\//.test(raw)) return true;
  if (/<pre(?:\s|>)/i.test(raw)) return true;
  if (/!(?:[<>]|=)?(?:\{[^}]+\})?[^\s!()]+\.(?:png|jpe?g|gif|webp)(?:\([^)]+\))?!/i.test(raw)) return true;
  return false;
}

function isMarkdownTableSeparator(line: string): boolean {
  const t = line.trim();
  if (!t.includes('|')) return false;
  const cells = t.replace(/^\|/, '').replace(/\|$/, '').split('|');
  return cells.length > 0 && cells.every((c) => /^\s*:?-{3,}:?\s*$/.test(c));
}

function splitMarkdownTableRow(line: string): string[] {
  return line
    .trim()
    .replace(/^\|/, '')
    .replace(/\|$/, '')
    .split('|')
    .map((c) => c.trim());
}

export function renderSafeMarkdown(raw: string, attachments?: Attachment[]): string {
  if (!raw || !raw.trim()) {
    return '<p class="muted">記載はありません。</p>';
  }

  const lines = raw.replace(/\r\n/g, '\n').split('\n');
  const html: string[] = [];
  let inCodeBlock = false;
  let listType: 'ul' | 'ol' | null = null;
  let inQuote = false;

  const closeList = () => {
    if (listType) {
      html.push(`</${listType}>`);
      listType = null;
    }
  };
  const closeQuote = () => {
    if (inQuote) {
      html.push('</blockquote>');
      inQuote = false;
    }
  };

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const trimmed = line.trim();

    if (trimmed.startsWith('```')) {
      closeList();
      closeQuote();
      if (!inCodeBlock) {
        inCodeBlock = true;
        html.push('<pre><code>');
      } else {
        inCodeBlock = false;
        html.push('</code></pre>');
      }
      continue;
    }

    if (inCodeBlock) {
      html.push(escapeHtml(line) + '\n');
      continue;
    }

    if (trimmed === '') {
      closeList();
      closeQuote();
      continue;
    }

    // Horizontal rule
    if (/^(-{3,}|\*{3,}|_{3,})$/.test(trimmed)) {
      closeList();
      closeQuote();
      html.push('<hr class="md-hr" />');
      continue;
    }

    // Markdown table: header row + separator row
    if (trimmed.includes('|') && i + 1 < lines.length && isMarkdownTableSeparator(lines[i + 1])) {
      closeList();
      closeQuote();
      const headers = splitMarkdownTableRow(trimmed);
      html.push('<table class="md-table"><thead><tr>');
      for (const h of headers) {
        html.push(`<th>${renderMarkdownInline(h, attachments)}</th>`);
      }
      html.push('</tr></thead><tbody>');
      i += 2;
      while (i < lines.length && lines[i].trim().includes('|') && lines[i].trim() !== '') {
        const cols = splitMarkdownTableRow(lines[i]);
        html.push('<tr>');
        for (const c of cols) {
          html.push(`<td>${renderMarkdownInline(c, attachments)}</td>`);
        }
        html.push('</tr>');
        i++;
      }
      html.push('</tbody></table>');
      i--; // compensate loop increment
      continue;
    }

    // Blockquote
    const bq = trimmed.match(/^>\s?(.*)$/);
    if (bq) {
      closeList();
      if (!inQuote) {
        html.push('<blockquote>');
        inQuote = true;
      }
      html.push(`<p>${renderMarkdownInline(bq[1], attachments)}</p>`);
      continue;
    } else {
      closeQuote();
    }

    // Headings # .. ####
    const heading = trimmed.match(/^(#{1,4})\s+(.+)$/);
    if (heading) {
      closeList();
      const level = Math.min(4, heading[1].length + 1);
      html.push(`<h${level}>${renderMarkdownInline(heading[2], attachments)}</h${level}>`);
      continue;
    }

    // Unordered list (including task checkboxes and indentation)
    const ulMatch = line.match(/^(\s*)[-*+]\s+(.+)$/);
    if (ulMatch) {
      if (listType !== 'ul') {
        closeList();
        html.push('<ul>');
        listType = 'ul';
      }
      const indentLevel = Math.min(3, Math.floor(ulMatch[1].length / 2));
      const indentStyle = indentLevel > 0 ? ` style="margin-left:${indentLevel * 16}px"` : '';
      let content = ulMatch[2];
      const chk = content.match(/^\[([ xX])\]\s+(.+)$/);
      if (chk) {
        const checked = chk[1].toLowerCase() === 'x';
        const box = checked ? '<span class="md-chk is-done">☑</span>' : '<span class="md-chk">☐</span>';
        html.push(`<li class="md-task"${indentStyle}>${box} ${renderMarkdownInline(chk[2], attachments)}</li>`);
      } else {
        html.push(`<li${indentStyle}>${renderMarkdownInline(content, attachments)}</li>`);
      }
      continue;
    }

    // Ordered list
    const olMatch = line.match(/^(\s*)\d+\.\s+(.+)$/);
    if (olMatch) {
      if (listType !== 'ol') {
        closeList();
        html.push('<ol>');
        listType = 'ol';
      }
      const indentLevel = Math.min(3, Math.floor(olMatch[1].length / 2));
      const indentStyle = indentLevel > 0 ? ` style="margin-left:${indentLevel * 16}px"` : '';
      html.push(`<li${indentStyle}>${renderMarkdownInline(olMatch[2], attachments)}</li>`);
      continue;
    }

    closeList();
    html.push(`<p>${renderMarkdownInline(trimmed, attachments)}</p>`);
  }

  closeList();
  closeQuote();
  if (inCodeBlock) {
    html.push('</code></pre>');
  }
  return html.join('\n');
}

function parseTextileCell(rawCell: string): { isHeader: boolean; text: string } {
  let c = rawCell.trim();
  let isHeader = false;
  // Strip Redmine Textile cell modifiers like _. , =. , <. , >. , \2. , /2. , {style}.
  const mod = c.match(/^((?:_|[<>=-]|\\\d+|\/\d+|\{[^}]+\})+)\.\s*(.*)$/);
  if (mod) {
    if (mod[1].includes('_')) isHeader = true;
    c = mod[2];
  }
  return { isHeader, text: c };
}

export function renderSafeTextile(raw: string, attachments?: Attachment[]): string {
  if (!raw || !raw.trim()) {
    return '<p class="muted">記載はありません。</p>';
  }

  const lines = raw.replace(/\r\n/g, '\n').split('\n');
  const html: string[] = [];
  let inPre = false;
  let listType: 'ul' | 'ol' | null = null;
  let inTable = false;

  const closeList = () => {
    if (listType) {
      html.push(`</${listType}>`);
      listType = null;
    }
  };
  const closeTable = () => {
    if (inTable) {
      html.push('</tbody></table>');
      inTable = false;
    }
  };

  for (const line of lines) {
    const trimmed = line.trim();

    // <pre> or <pre><code class="..."> block handling (escaped safely)
    if (!inPre && /^<pre(?:\s[^>]*)?>(?:<code[^>]*>)?/i.test(trimmed)) {
      closeList();
      closeTable();
      inPre = true;
      html.push('<pre><code>');
      const rest = trimmed.replace(/^<pre(?:\s[^>]*)?>(?:<code[^>]*>)?/i, '');
      if (/(?:<\/code>)?<\/pre>$/i.test(rest)) {
        const inner = rest.replace(/(?:<\/code>)?<\/pre>$/i, '');
        if (inner) html.push(escapeHtml(inner));
        html.push('</code></pre>');
        inPre = false;
      } else if (rest) {
        html.push(escapeHtml(rest) + '\n');
      }
      continue;
    }

    if (inPre) {
      if (/(?:<\/code>)?<\/pre>$/i.test(trimmed)) {
        const before = line.replace(/(?:<\/code>)?<\/pre>\s*$/i, '');
        if (before) html.push(escapeHtml(before) + '\n');
        html.push('</code></pre>');
        inPre = false;
      } else {
        html.push(escapeHtml(line) + '\n');
      }
      continue;
    }

    if (trimmed === '') {
      closeList();
      closeTable();
      continue;
    }

    if (/^-{3,}$/.test(trimmed)) {
      closeList();
      closeTable();
      html.push('<hr class="md-hr" />');
      continue;
    }

    // Textile table row: |_. Header | or | Cell |
    if (trimmed.startsWith('|') && trimmed.endsWith('|') && trimmed.length >= 2) {
      closeList();
      if (!inTable) {
        html.push('<table class="md-table"><tbody>');
        inTable = true;
      }
      const cells = trimmed.slice(1, -1).split('|');
      const rowHtml = cells
        .map((rawCell) => {
          const parsed = parseTextileCell(rawCell);
          const tag = parsed.isHeader ? 'th' : 'td';
          return `<${tag}>${renderTextileInline(parsed.text, attachments)}</${tag}>`;
        })
        .join('');
      html.push(`<tr>${rowHtml}</tr>`);
      continue;
    } else {
      closeTable();
    }

    // Headings: h1. .. h6.
    const heading = trimmed.match(/^h([1-6])\.\s+(.+)$/);
    if (heading) {
      closeList();
      const level = Math.min(4, Number(heading[1]) + 1);
      html.push(`<h${level}>${renderTextileInline(heading[2], attachments)}</h${level}>`);
      continue;
    }

    // Blockquote: bq.
    const bq = trimmed.match(/^bq\.\s+(.+)$/);
    if (bq) {
      closeList();
      html.push(`<blockquote>${renderTextileInline(bq[1], attachments)}</blockquote>`);
      continue;
    }

    // Unordered list: *, **, ***
    const ul = trimmed.match(/^(\*+)\s+(.+)$/);
    if (ul) {
      if (listType !== 'ul') {
        closeList();
        html.push('<ul>');
        listType = 'ul';
      }
      const depth = Math.min(3, ul[1].length - 1);
      const styleAttr = depth > 0 ? ` style="margin-left:${depth * 16}px"` : '';
      html.push(`<li${styleAttr}>${renderTextileInline(ul[2], attachments)}</li>`);
      continue;
    }

    // Ordered list: #, ##, ###
    const ol = trimmed.match(/^(#+)\s+(.+)$/);
    if (ol) {
      if (listType !== 'ol') {
        closeList();
        html.push('<ol>');
        listType = 'ol';
      }
      const depth = Math.min(3, ol[1].length - 1);
      const styleAttr = depth > 0 ? ` style="margin-left:${depth * 16}px"` : '';
      html.push(`<li${styleAttr}>${renderTextileInline(ol[2], attachments)}</li>`);
      continue;
    }

    closeList();
    html.push(`<p>${renderTextileInline(trimmed, attachments)}</p>`);
  }

  closeList();
  closeTable();
  if (inPre) {
    html.push('</code></pre>');
  }
  return html.join('\n');
}

/**
 * Renders Redmine ticket body/comments safely according to configured formatting ("auto" | "markdown" | "textile"),
 * resolving embedded attachment images via /api/attachments/{id}.
 */
export function renderSafeMarkup(
  raw: string,
  format: TextFormatting = 'auto',
  attachments?: Attachment[]
): string {
  if (format === 'textile') {
    return renderSafeTextile(raw, attachments);
  }
  if (format === 'markdown') {
    return renderSafeMarkdown(raw, attachments);
  }
  return looksLikeTextile(raw) ? renderSafeTextile(raw, attachments) : renderSafeMarkdown(raw, attachments);
}
