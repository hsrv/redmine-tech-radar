import type { TextFormatting } from './types';

export function escapeHtml(input: string): string {
  return input
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function renderMarkdownInline(escaped: string): string {
  let out = escaped.replace(/`([^`]+)`/g, '<code>$1</code>');
  out = out.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
  out = out.replace(
    /\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)/g,
    '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>'
  );
  out = out.replace(
    /(^|[\s(])(https?:\/\/[^\s<)]+)/g,
    '$1<a href="$2" target="_blank" rel="noopener noreferrer">$2</a>'
  );
  return out;
}

function renderTextileInline(escaped: string): string {
  // Inline code: @code@
  let out = escaped.replace(/@([^@\n]+)@/g, '<code>$1</code>');
  // Textile links: &quot;label&quot;:https://...
  out = out.replace(
    /&quot;([^&]+?)&quot;:(https?:\/\/[^\s<)]+)/g,
    '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>'
  );
  // Bold: *text* (avoid matching inside URLs or spaces around asterisks)
  out = out.replace(/(^|[\s(、「（])\*([^\s*][^*]*?)\*(?=[\s).,。、）」]|$)/g, '$1<strong>$2</strong>');
  // Underline: +text+
  out = out.replace(/(^|[\s(、「（])\+([^\s+][^+]*?)\+(?=[\s).,。、）」]|$)/g, '$1<u>$2</u>');
  // Strikethrough: -text-
  out = out.replace(/(^|[\s(、「（])-([^\s-][^-]*?)-(?=[\s).,。、）」]|$)/g, '$1<del>$2</del>');
  // Bare http(s) URLs (skip already-linked href="...")
  out = out.replace(
    /(^|[\s(])(https?:\/\/[^\s<)]+)/g,
    '$1<a href="$2" target="_blank" rel="noopener noreferrer">$2</a>'
  );
  return out;
}

function looksLikeTextile(raw: string): boolean {
  if (/^h[1-4]\.\s+/m.test(raw)) return true;
  if (/^bq\.\s+/m.test(raw)) return true;
  if (/^\|_\./m.test(raw)) return true;
  if (/"[^"\n]+":https?:\/\//.test(raw)) return true;
  if (/<pre>|<pre><code/i.test(raw)) return true;
  return false;
}

export function renderSafeMarkdown(raw: string): string {
  if (!raw || !raw.trim()) {
    return '<p class="muted">記載はありません。</p>';
  }

  const lines = raw.replace(/\r\n/g, '\n').split('\n');
  const html: string[] = [];
  let inCodeBlock = false;
  let inList = false;

  const closeList = () => {
    if (inList) {
      html.push('</ul>');
      inList = false;
    }
  };

  for (const line of lines) {
    if (line.trim().startsWith('```')) {
      closeList();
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

    const trimmed = line.trim();
    if (trimmed === '') {
      closeList();
      continue;
    }

    const h3 = trimmed.match(/^###\s+(.+)$/);
    if (h3) {
      closeList();
      html.push(`<h4>${renderMarkdownInline(escapeHtml(h3[1]))}</h4>`);
      continue;
    }
    const h2 = trimmed.match(/^##\s+(.+)$/);
    if (h2) {
      closeList();
      html.push(`<h3>${renderMarkdownInline(escapeHtml(h2[1]))}</h3>`);
      continue;
    }
    const h1 = trimmed.match(/^#\s+(.+)$/);
    if (h1) {
      closeList();
      html.push(`<h2>${renderMarkdownInline(escapeHtml(h1[1]))}</h2>`);
      continue;
    }

    const li = trimmed.match(/^[-*]\s+(.+)$/);
    if (li) {
      if (!inList) {
        html.push('<ul>');
        inList = true;
      }
      html.push(`<li>${renderMarkdownInline(escapeHtml(li[1]))}</li>`);
      continue;
    }

    closeList();
    html.push(`<p>${renderMarkdownInline(escapeHtml(trimmed))}</p>`);
  }

  closeList();
  if (inCodeBlock) {
    html.push('</code></pre>');
  }
  return html.join('\n');
}

export function renderSafeTextile(raw: string): string {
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

    // <pre> or <pre><code> block handling (escaped safely)
    if (!inPre && /^<pre>(?:<code[^>]*>)?/i.test(trimmed)) {
      closeList();
      closeTable();
      inPre = true;
      html.push('<pre><code>');
      const rest = trimmed.replace(/^<pre>(?:<code[^>]*>)?/i, '');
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

    // Textile table row: |_. Header | or | Cell |
    if (trimmed.startsWith('|') && trimmed.endsWith('|') && trimmed.length >= 2) {
      closeList();
      if (!inTable) {
        html.push('<table class="md-table"><tbody>');
        inTable = true;
      }
      const cells = trimmed.slice(1, -1).split('|');
      const rowHtml = cells
        .map((cell) => {
          const c = cell.trim();
          if (c.startsWith('_.')) {
            return `<th>${renderTextileInline(escapeHtml(c.slice(2).trim()))}</th>`;
          }
          return `<td>${renderTextileInline(escapeHtml(c))}</td>`;
        })
        .join('');
      html.push(`<tr>${rowHtml}</tr>`);
      continue;
    } else {
      closeTable();
    }

    // Headings: h1. .. h4.
    const heading = trimmed.match(/^h([1-4])\.\s+(.+)$/);
    if (heading) {
      closeList();
      const level = Math.min(4, Number(heading[1]) + 1);
      html.push(`<h${level}>${renderTextileInline(escapeHtml(heading[2]))}</h${level}>`);
      continue;
    }

    // Blockquote: bq.
    const bq = trimmed.match(/^bq\.\s+(.+)$/);
    if (bq) {
      closeList();
      html.push(`<blockquote>${renderTextileInline(escapeHtml(bq[1]))}</blockquote>`);
      continue;
    }

    // Unordered list: * or **
    const ul = trimmed.match(/^\*+\s+(.+)$/);
    if (ul) {
      if (listType !== 'ul') {
        closeList();
        html.push('<ul>');
        listType = 'ul';
      }
      html.push(`<li>${renderTextileInline(escapeHtml(ul[1]))}</li>`);
      continue;
    }

    // Ordered list: # or ##
    const ol = trimmed.match(/^#+\s+(.+)$/);
    if (ol) {
      if (listType !== 'ol') {
        closeList();
        html.push('<ol>');
        listType = 'ol';
      }
      html.push(`<li>${renderTextileInline(escapeHtml(ol[1]))}</li>`);
      continue;
    }

    closeList();
    html.push(`<p>${renderTextileInline(escapeHtml(trimmed))}</p>`);
  }

  closeList();
  closeTable();
  if (inPre) {
    html.push('</code></pre>');
  }
  return html.join('\n');
}

/**
 * Renders Redmine ticket body/comments safely according to configured formatting ("auto" | "markdown" | "textile").
 */
export function renderSafeMarkup(raw: string, format: TextFormatting = 'auto'): string {
  if (format === 'textile') {
    return renderSafeTextile(raw);
  }
  if (format === 'markdown') {
    return renderSafeMarkdown(raw);
  }
  return looksLikeTextile(raw) ? renderSafeTextile(raw) : renderSafeMarkdown(raw);
}
