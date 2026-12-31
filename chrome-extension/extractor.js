(() => {
  'use strict';

  const NOISE_TAGS = new Set([
    'SCRIPT', 'STYLE', 'NOSCRIPT', 'SVG', 'CANVAS', 'IFRAME',
    'NAV', 'FOOTER', 'ASIDE', 'FORM', 'BUTTON', 'INPUT', 'SELECT',
    'TEXTAREA', 'TEMPLATE', 'DIALOG'
  ]);
  const NOISE_RE = /\b(nav|navbar|sidebar|footer|header|comment|comments|breadcrumb|toc|menu|ad|ads|advert|banner|cookie|popup|modal|share|social|related|recommend|toolbar|pagination)\b/i;
  const GOOD_RE = /\b(article|content|post|entry|main|story|markdown|prose|body|reader|doc|text)\b/i;

  function isHidden(el) {
    if (!el || el.nodeType !== 1) return false;
    if (el.hidden || el.getAttribute('aria-hidden') === 'true') return true;
    try {
      const st = getComputedStyle(el);
      if (st.display === 'none' || st.visibility === 'hidden') return true;
    } catch {}
    return false;
  }

  function isNoise(el) {
    if (!el || el.nodeType !== 1) return false;
    if (NOISE_TAGS.has(el.tagName) || isHidden(el)) return true;
    if (['BODY', 'HTML', 'ARTICLE', 'MAIN'].includes(el.tagName)) return false;
    const ident = (el.className && typeof el.className === 'string' ? el.className : '') + ' ' + (el.id || '');
    return NOISE_RE.test(ident) && !GOOD_RE.test(ident);
  }

  function scoreNode(el) {
    let textLen = 0, linkLen = 0, pCount = 0;
    const walker = document.createTreeWalker(el, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
    let node;
    while ((node = walker.nextNode())) {
      if (node.nodeType === 1) {
        if (isNoise(node)) return 0;
        if (node.tagName === 'P' || node.tagName === 'LI' || node.tagName === 'BLOCKQUOTE') pCount++;
      } else if (node.nodeType === 3) {
        const t = node.nodeValue.trim();
        if (!t) continue;
        textLen += t.length;
        if (node.parentElement && node.parentElement.closest('a')) linkLen += t.length;
      }
    }
    if (textLen < 60) return 0;
    const linkDensity = linkLen / textLen;
    let score = textLen * (1 - linkDensity * 0.85) + pCount * 22;
    if (el.tagName === 'ARTICLE') score *= 1.45;
    else if (el.tagName === 'MAIN') score *= 1.25;
    const ident = (typeof el.className === 'string' ? el.className : '') + ' ' + (el.id || '');
    if (GOOD_RE.test(ident)) score *= 1.2;
    return score;
  }

  function pickMainRoot() {
    const candidates = document.querySelectorAll('article, main, section, div');
    let best = null, bestScore = 0;
    for (const el of candidates) {
      if (isNoise(el)) continue;
      const sc = scoreNode(el);
      if (sc > bestScore) {
        bestScore = sc;
        best = el;
      }
    }
    return bestScore >= 60 ? best : document.body;
  }

  function cleanText(s) {
    return (s || '').replace(/\s+/g, ' ').trim();
  }

  function extractBlocks(root) {
    const blocks = [];
    const seen = new WeakSet();

    function walk(el) {
      if (!el || el.nodeType !== 1 || seen.has(el) || isNoise(el)) return;
      seen.add(el);
      const tag = el.tagName;

      if (/^H[1-6]$/.test(tag)) {
        const text = cleanText(el.innerText || el.textContent);
        if (text) blocks.push({ kind: 'heading', level: Number(tag[1]), text });
        return;
      }
      if (tag === 'P') {
        const text = cleanText(el.innerText || el.textContent);
        if (text) blocks.push({ kind: 'paragraph', text });
        return;
      }
      if (tag === 'BLOCKQUOTE') {
        const text = cleanText(el.innerText || el.textContent);
        if (text) blocks.push({ kind: 'quote', text });
        return;
      }
      if (tag === 'PRE') {
        const text = (el.innerText || el.textContent || '').replace(/\n+$/, '');
        if (text.trim()) blocks.push({ kind: 'code', text });
        return;
      }
      if (tag === 'UL' || tag === 'OL') {
        const ordered = tag === 'OL';
        let idx = 1;
        for (const li of el.children) {
          if (li.tagName !== 'LI') continue;
          const text = cleanText(li.innerText || li.textContent);
          if (text) blocks.push({ kind: 'list', ordered, index: idx++, text });
        }
        return;
      }
      if (tag === 'TABLE') {
        const headers = [];
        const rows = [];
        for (const tr of el.querySelectorAll('tr')) {
          const cells = [...tr.children]
            .filter(c => c.tagName === 'TH' || c.tagName === 'TD')
            .map(c => cleanText(c.innerText || c.textContent));
          if (!cells.length) continue;
          const allTH = [...tr.children].every(c => c.tagName === 'TH');
          if (!headers.length && (tr.closest('thead') || allTH)) headers.push(...cells);
          else rows.push(cells);
        }
        if (!headers.length && rows.length) headers.push(...rows.shift());
        if (headers.length || rows.length) blocks.push({ kind: 'table', headers, rows });
        return;
      }
      if (tag === 'HR') {
        blocks.push({ kind: 'rule' });
        return;
      }

      const hasBlockChild = [...el.children].some(ch =>
        ['DIV', 'SECTION', 'ARTICLE', 'MAIN', 'P', 'H1', 'H2', 'H3', 'H4', 'H5', 'H6', 'UL', 'OL', 'BLOCKQUOTE', 'PRE', 'TABLE', 'HR'].includes(ch.tagName)
      );
      if (hasBlockChild) {
        for (const ch of el.children) walk(ch);
      } else {
        const text = cleanText(el.innerText || el.textContent);
        if (text && text.length >= 2) blocks.push({ kind: 'paragraph', text });
      }
    }

    for (const ch of root.children) walk(ch);
    if (!blocks.length) {
      const fallback = (root.innerText || root.textContent || '').trim();
      for (const line of fallback.split(/\n+/)) {
        const t = cleanText(line);
        if (t) blocks.push({ kind: 'paragraph', text: t });
      }
    }
    return blocks;
  }

  // Prefer user selection if non-trivial
  const sel = window.getSelection();
  const selText = sel ? sel.toString().trim() : '';
  if (selText.length >= 8) {
    let selHTML = '';
    try {
      const div = document.createElement('div');
      for (let i = 0; i < sel.rangeCount; i++) {
        div.appendChild(sel.getRangeAt(i).cloneContents());
      }
      selHTML = div.innerHTML;
    } catch {}
    const blocks = selText.split(/\n+/).map(cleanText).filter(Boolean).map(text => ({ kind: 'paragraph', text }));
    return {
      mode: 'selection',
      title: document.title || '网页选文',
      url: location.href,
      blocks,
      html: selHTML,
      plainText: selText
    };
  }

  const root = pickMainRoot();
  const blocks = extractBlocks(root);
  const h1 = document.querySelector('article h1, main h1, h1');
  const title = cleanText(h1 ? h1.textContent : '') ||
    cleanText(document.querySelector('meta[property="og:title"]')?.content) ||
    cleanText(document.title) || '网页文章';

  const plainText = blocks.map(b => b.text || '').filter(Boolean).join('\n\n');
  return {
    mode: 'article',
    title,
    url: location.href,
    blocks,
    html: root ? root.innerHTML : '',
    plainText
  };
})();
