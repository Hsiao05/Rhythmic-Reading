(() => {
  'use strict';
  if (window.__RR_CONTENT_LOADED__) return;
  window.__RR_CONTENT_LOADED__ = true;

  const IS_TOP = window === window.top;
  const STYLE_ID = 'rr-inpage-style';
  const SKIP_TAGS = new Set([
    'SCRIPT', 'STYLE', 'NOSCRIPT', 'TEXTAREA', 'INPUT', 'SELECT', 'OPTION',
    'BUTTON', 'CODE', 'PRE', 'KBD', 'SAMP', 'VAR', 'SVG', 'CANVAS', 'MATH',
    'IFRAME', 'OBJECT', 'EMBED', 'AUDIO', 'VIDEO', 'HEAD', 'TITLE', 'META',
    'LINK', 'TEMPLATE', 'DIALOG', 'TIME'
  ]);
  const BLOCK_TAGS = new Set([
    'P', 'LI', 'BLOCKQUOTE', 'DD', 'DT', 'TD', 'TH', 'FIGCAPTION', 'CAPTION',
    'H1', 'H2', 'H3', 'H4', 'H5', 'H6', 'DIV', 'ARTICLE', 'SECTION', 'MAIN',
    'SUMMARY', 'ASIDE', 'DETAILS', 'HEADER', 'FOOTER'
  ]);
  const CITATION_RE = /(?:\[(?:\d{1,4}|注\s*\d+|ref\s*\d+)\]|【\d{1,4}】|\(\d{1,3}\)|\[\d{1,3}[-–—]\d{1,3}\])/gi;

  // Strictly monotonic 4-level contrast opacity curves (matches desktop app)
  const CONTRAST_OPACITY = [
    { body: 0.90, minor: 0.96 }, // 1/4 柔和
    { body: 0.78, minor: 0.91 }, // 2/4 标准
    { body: 0.65, minor: 0.85 }, // 3/4 清晰
    { body: 0.52, minor: 0.78 }  // 4/4 锐利
  ];

  const state = {
    active: false,
    settings: {
      density: 2,
      contrast: 1,
      weightBody: 300,
      weightMinor: 500,
      weightLead: 700,
      fontMode: 'page',
      monoLinks: true,
      muteCitations: true
    },
    observer: null,
    shadowRoots: new Set(),
    shadowObservers: new Map(), // ShadowRoot -> MutationObserver
    probedHosts: new WeakSet(),
    shadowProbeTimer: null,
    shadowProbeQueue: new Set(),
    mutating: false,
    pendingRoots: new Set(),
    dirtyBlocks: new Set(),
    debounceTimer: null
  };

  function clampWeight(v, fallback) {
    const n = Number(v);
    if (!Number.isFinite(n) || n < 100 || n > 900) return fallback;
    return Math.round(n);
  }

  function buildShadowCSS() {
    const s = state.settings;
    let extra = '';
    if (s.fontMode === 'sans') {
      extra += `
        [data-rr-block] {
          font-family: "Noto Sans SC", "Source Han Sans SC", "PingFang SC", "Microsoft YaHei", -apple-system, BlinkMacSystemFont, sans-serif !important;
        }`;
    } else if (s.fontMode === 'serif') {
      extra += `
        [data-rr-block] {
          font-family: "Noto Serif SC", "Source Han Serif SC", "Songti SC", Georgia, serif !important;
        }`;
    }
    if (s.monoLinks !== false) {
      extra += `
        [data-rr-block] a,
        [data-rr-block] a:visited,
        [data-rr-block] a:hover {
          color: inherit !important;
          text-decoration: underline !important;
          text-decoration-color: color-mix(in srgb, currentColor 34%, transparent) !important;
          text-underline-offset: 0.18em !important;
          text-decoration-thickness: 1px !important;
        }`;
    }
    if (s.muteCitations !== false) {
      extra += `
        .rr-cit,
        sup.reference,
        sup.reference a {
          opacity: 0.42 !important;
          font-weight: var(--rr-w-body, 300) !important;
          color: inherit !important;
          text-decoration: none !important;
        }
        li::marker {
          opacity: 0.44;
          font-weight: 400;
        }`;
    }
    return `
      [data-rr-block] strong,
      [data-rr-block] b {
        font-weight: inherit !important;
      }
      .rr-wrap {
        font-synthesis-weight: auto;
      }
      .rr-body {
        font-weight: var(--rr-w-body, 300) !important;
        opacity: var(--rr-op-body, 0.78);
      }
      .rr-minor {
        font-weight: var(--rr-w-minor, 500) !important;
        opacity: var(--rr-op-minor, 0.91);
      }
      .rr-lead {
        font-weight: var(--rr-w-lead, 700) !important;
        opacity: 1 !important;
      }
      ${extra}
    `;
  }

  function ensureShadowStyle(sr) {
    if (!sr) return;
    let st = sr.getElementById ? sr.getElementById(STYLE_ID) : sr.querySelector('#' + STYLE_ID);
    const css = buildShadowCSS();
    if (!st) {
      st = document.createElement('style');
      st.id = STYLE_ID;
      st.textContent = css;
      sr.appendChild(st);
    } else if (st.textContent !== css) {
      st.textContent = css;
    }
  }

  function ensureStyle() {
    let style = document.getElementById(STYLE_ID);
    if (!style) {
      style = document.createElement('style');
      style.id = STYLE_ID;
      style.textContent = `
        html.rr-active [data-rr-block] strong,
        html.rr-active [data-rr-block] b {
          font-weight: inherit !important;
        }
        html.rr-active .rr-wrap {
          font-synthesis-weight: auto;
        }
        html.rr-active .rr-body {
          font-weight: var(--rr-w-body, 300) !important;
          opacity: var(--rr-op-body, 0.78);
        }
        html.rr-active .rr-minor {
          font-weight: var(--rr-w-minor, 500) !important;
          opacity: var(--rr-op-minor, 0.91);
        }
        html.rr-active .rr-lead {
          font-weight: var(--rr-w-lead, 700) !important;
          opacity: 1 !important;
        }
        html.rr-active.rr-font-sans [data-rr-block] {
          font-family: "Noto Sans SC", "Source Han Sans SC", "PingFang SC", "Microsoft YaHei", -apple-system, BlinkMacSystemFont, sans-serif !important;
        }
        html.rr-active.rr-font-serif [data-rr-block] {
          font-family: "Noto Serif SC", "Source Han Serif SC", "Songti SC", Georgia, serif !important;
        }
        html.rr-active.rr-mono-links [data-rr-block] a,
        html.rr-active.rr-mono-links [data-rr-block] a:visited,
        html.rr-active.rr-mono-links [data-rr-block] a:hover {
          color: inherit !important;
          text-decoration: underline !important;
          text-decoration-color: color-mix(in srgb, currentColor 34%, transparent) !important;
          text-underline-offset: 0.18em !important;
          text-decoration-thickness: 1px !important;
        }
        html.rr-active.rr-mute-meta .rr-cit,
        html.rr-active.rr-mute-meta sup.reference,
        html.rr-active.rr-mute-meta sup.reference a {
          opacity: 0.42 !important;
          font-weight: var(--rr-w-body, 300) !important;
          color: inherit !important;
          text-decoration: none !important;
        }
        html.rr-active.rr-mute-meta li::marker {
          opacity: 0.44;
          font-weight: 400;
        }
      `;
      (document.head || document.documentElement).appendChild(style);
    }
    applyStyleVars();
  }

  function applyStyleVars() {
    const root = document.documentElement;
    const s = state.settings;
    const cIdx = Math.max(0, Math.min(CONTRAST_OPACITY.length - 1, Number(s.contrast) || 0));
    const curve = CONTRAST_OPACITY[cIdx];
    const wBody = clampWeight(s.weightBody, 300);
    const wMinor = Math.max(wBody, clampWeight(s.weightMinor, 500));
    const wLead = Math.max(wMinor, clampWeight(s.weightLead, 700));

    root.style.setProperty('--rr-w-body', String(wBody));
    root.style.setProperty('--rr-w-minor', String(wMinor));
    root.style.setProperty('--rr-w-lead', String(wLead));
    root.style.setProperty('--rr-op-body', String(curve.body));
    root.style.setProperty('--rr-op-minor', String(curve.minor));

    root.classList.toggle('rr-mono-links', s.monoLinks !== false);
    root.classList.toggle('rr-mute-meta', s.muteCitations !== false);
    root.classList.toggle('rr-font-sans', s.fontMode === 'sans');
    root.classList.toggle('rr-font-serif', s.fontMode === 'serif');

    // Sync style sheets in all tracked open ShadowRoots (e.g. Bilibili comments)
    for (const sr of [...state.shadowRoots]) {
      if (!sr.host || !sr.host.isConnected) {
        detachShadowRoot(sr);
        continue;
      }
      ensureShadowStyle(sr);
    }
  }

  function isSkippedElement(el) {
    if (!el || el.nodeType !== 1) return true;
    if (SKIP_TAGS.has(el.tagName)) return true;
    if (el.isContentEditable) return true;
    if (el.hasAttribute('data-rr-ignore')) return true;
    if (el.classList && (
      el.classList.contains('rr-wrap') ||
      el.classList.contains('katex') ||
      el.classList.contains('MathJax') ||
      el.classList.contains('mjx-container') ||
      el.classList.contains('ace_editor') ||
      el.classList.contains('CodeMirror') ||
      el.classList.contains('monaco-editor')
    )) return true;
    const role = el.getAttribute && el.getAttribute('role');
    if (role === 'textbox' || role === 'combobox') return true;
    if (role === 'button') {
      // Only skip compact UI buttons, NOT expandable multi-sentence post/comment cards
      const txt = (el.textContent || '').trim();
      if (txt.length < 28 && !hasBlockChild(el)) return true;
    }
    return false;
  }

  function isInsideSkipped(node) {
    let cur = node && node.nodeType === 1 ? node : node && node.parentElement;
    while (cur && cur !== document.body && cur !== document.documentElement) {
      if (isSkippedElement(cur)) return true;
      cur = cur.parentElement;
    }
    return false;
  }

  function isBlockCandidate(el) {
    if (!el || el.nodeType !== 1) return false;
    if (BLOCK_TAGS.has(el.tagName)) return true;
    // Custom elements (e.g. <yt-formatted-string>, <bili-rich-text>) without shadowRoot
    if (el.tagName.includes('-') && !el.shadowRoot) return true;
    return false;
  }

  function hasBlockChild(el) {
    for (let ch = el.firstElementChild; ch; ch = ch.nextElementSibling) {
      if ((BLOCK_TAGS.has(ch.tagName) || ch.shadowRoot) && !isSkippedElement(ch)) return true;
    }
    return false;
  }

  function scheduleShadowProbe(hostEl) {
    if (!hostEl || hostEl.shadowRoot || state.probedHosts.has(hostEl)) return;
    state.probedHosts.add(hostEl);
    state.shadowProbeQueue.add(hostEl);
    if (!state.shadowProbeTimer) {
      state.shadowProbeTimer = setTimeout(() => {
        state.shadowProbeTimer = null;
        if (!state.active) {
          state.shadowProbeQueue.clear();
          return;
        }
        const hosts = [...state.shadowProbeQueue];
        state.shadowProbeQueue.clear();
        for (const h of hosts) {
          if (h.isConnected && h.shadowRoot) {
            processTree(h.shadowRoot);
          }
        }
      }, 360);
    }
  }

  function detachShadowRoot(sr) {
    const obs = state.shadowObservers.get(sr);
    if (obs) {
      obs.disconnect();
      state.shadowObservers.delete(sr);
    }
    state.shadowRoots.delete(sr);
  }

  function attachShadowRoot(sr) {
    if (!sr || state.shadowRoots.has(sr)) return;
    state.shadowRoots.add(sr);
    ensureShadowStyle(sr);

    const obs = new MutationObserver(handleMutations);
    obs.observe(sr, { childList: true, subtree: true, characterData: true });
    state.shadowObservers.set(sr, obs);
  }

  // Collect leaf text containers across both light DOM and nested open Shadow DOM.
  function collectBlocks(root) {
    const blocks = [];
    if (!root) return blocks;

    const walk = (node) => {
      if (!node) return;
      if (node.nodeType === 11) {
        // ShadowRoot (DocumentFragment)
        attachShadowRoot(node);
        for (let ch = node.firstElementChild; ch; ch = ch.nextElementSibling) {
          if (!isSkippedElement(ch) && !isBlockCandidate(ch) && !ch.shadowRoot && !hasBlockChild(ch) && (ch.textContent || '').trim().length >= 4) {
            blocks.push(ch);
          } else {
            walk(ch);
          }
        }
        return;
      }
      if (node.nodeType !== 1) return;
      const el = node;
      if (isSkippedElement(el)) return;

      // Dive into open Shadow DOM (Bilibili comments, YouTube, Reddit, Lit/Web Components)
      if (el.shadowRoot) {
        walk(el.shadowRoot);
      } else if (el.tagName.includes('-')) {
        scheduleShadowProbe(el);
      }

      if (isBlockCandidate(el)) {
        if (!hasBlockChild(el)) {
          blocks.push(el);
          // Even leaf block might contain custom-element children with shadowRoots
          for (let ch = el.firstElementChild; ch; ch = ch.nextElementSibling) {
            if (ch.shadowRoot || ch.tagName.includes('-')) walk(ch);
          }
          return;
        }
        // Mixed block (e.g. <li>Text <ul>...</ul></li>): process direct inline text + recurse children.
        let hasDirectText = false;
        for (let n = el.firstChild; n; n = n.nextSibling) {
          if (n.nodeType === 3 && n.nodeValue && n.nodeValue.trim()) {
            hasDirectText = true;
            break;
          }
          if (n.nodeType === 1 && !BLOCK_TAGS.has(n.tagName) && !n.shadowRoot && !isSkippedElement(n) && (n.textContent || '').trim()) {
            hasDirectText = true;
            break;
          }
        }
        if (hasDirectText) blocks.push(el);
      }
      for (let ch = el.firstElementChild; ch; ch = ch.nextElementSibling) {
        walk(ch);
      }
    };

    walk(root);
    return blocks;
  }

  function collectOwnTextNodes(blockEl) {
    const nodes = [];
    const walk = (el) => {
      for (let n = el.firstChild; n; n = n.nextSibling) {
        if (n.nodeType === 3) {
          if (n.nodeValue && n.nodeValue.length > 0) nodes.push(n);
        } else if (n.nodeType === 1) {
          if (isSkippedElement(n)) continue;
          if (n.shadowRoot) continue;
          if (BLOCK_TAGS.has(n.tagName) && n !== blockEl) continue;
          walk(n);
        }
      }
    };
    walk(blockEl);
    return nodes;
  }

  function unwrapContainer(container) {
    if (!container || !container.querySelectorAll) return;
    const wraps = container.querySelectorAll('span.rr-wrap');
    for (const wrap of wraps) {
      const orig = wrap.dataset.rrOrig ?? wrap.textContent ?? '';
      const tn = document.createTextNode(orig);
      if (wrap.parentNode) wrap.parentNode.replaceChild(tn, wrap);
    }
    const blocks = container.querySelectorAll('[data-rr-block]');
    for (const b of blocks) b.removeAttribute('data-rr-block');
    if (container.nodeType === 1 && container.hasAttribute('data-rr-block')) {
      container.removeAttribute('data-rr-block');
    }
  }

  function findCitationRanges(text) {
    const out = [];
    CITATION_RE.lastIndex = 0;
    let m;
    while ((m = CITATION_RE.exec(text)) !== null) {
      out.push([m.index, m.index + m[0].length]);
    }
    return out;
  }

  function processBlock(blockEl) {
    if (!blockEl || !blockEl.isConnected || isSkippedElement(blockEl)) return;
    if (blockEl.getAttribute('data-rr-block') === '1') return;

    const textNodes = collectOwnTextNodes(blockEl);
    if (!textNodes.length) return;

    let combined = '';
    const segments = [];
    for (const tn of textNodes) {
      const val = tn.nodeValue;
      const start = combined.length;
      combined += val;
      segments.push({ node: tn, start, end: combined.length, text: val });
    }

    const trimmed = combined.trim();
    // Skip pure icons / tiny 1-3 char UI badges
    if (trimmed.length < 4) return;
    if (!/[\p{Script=Han}\p{Script=Latin}]/u.test(trimmed)) return;

    const density = Math.max(0, Math.min(4, Number(state.settings.density) || 0));
    const citations = findCitationRanges(combined);
    const protectedRanges = citations.map(([start, end]) => ({ start, end }));
    const Core = window.RhythmicReadingCore || window.ReaderEngine;
    if (!Core) return;

    let charClass;
    try {
      const prepared = Core.prepare(combined, { model: true, protectedRanges });
      const composed = prepared.compose({ rapid: true, density, columns: 32 });
      charClass = new Uint8Array(combined.length); // 0=body, 1=minor, 2=lead, 3=cit
      for (const para of composed) {
        const base = para.offset || 0;
        for (const r of para.runs) {
          const code = r.strength >= 0.9 ? 2 : r.strength >= 0.25 ? 1 : 0;
          if (code === 0) continue;
          const a = Math.max(0, base + r.start);
          const z = Math.min(combined.length, base + r.end);
          for (let i = a; i < z; i++) charClass[i] = code;
        }
      }
      for (const [a, z] of citations) {
        for (let i = a; i < z; i++) charClass[i] = 3;
      }
    } catch {
      return;
    }

    const classNames = ['rr-body', 'rr-minor', 'rr-lead', 'rr-cit'];

    for (const seg of segments) {
      const { node, start, end, text } = seg;
      if (!text.trim()) continue;
      if (!node.parentNode) continue;

      const wrap = document.createElement('span');
      wrap.className = 'rr-wrap';
      wrap.dataset.rrOrig = text;

      let runStart = start;
      let runCode = charClass[start];
      for (let i = start + 1; i <= end; i++) {
        const code = i < end ? charClass[i] : -1;
        if (code !== runCode) {
          const piece = combined.slice(runStart, i);
          if (piece) {
            const sp = document.createElement('span');
            sp.className = classNames[runCode] || 'rr-body';
            sp.textContent = piece;
            wrap.appendChild(sp);
          }
          runStart = i;
          runCode = code;
        }
      }
      node.parentNode.replaceChild(wrap, node);
    }

    blockEl.setAttribute('data-rr-block', '1');
  }

  function processTree(root) {
    if (!root) return;
    state.mutating = true;
    try {
      const blocks = collectBlocks(root);
      for (const b of blocks) processBlock(b);
    } finally {
      state.mutating = false;
    }
  }

  function restoreDOM() {
    state.mutating = true;
    try {
      // 1. Clean all tracked open ShadowRoots first
      for (const sr of [...state.shadowRoots]) {
        if (sr.host && sr.host.isConnected) {
          unwrapContainer(sr);
          const st = sr.getElementById ? sr.getElementById(STYLE_ID) : sr.querySelector('#' + STYLE_ID);
          if (st) st.remove();
        }
        detachShadowRoot(sr);
      }
      // 2. Clean main document
      unwrapContainer(document);
      document.documentElement.classList.remove('rr-active', 'rr-mono-links', 'rr-mute-meta', 'rr-font-sans', 'rr-font-serif');
      const style = document.getElementById(STYLE_ID);
      if (style) style.remove();
    } finally {
      state.mutating = false;
    }
  }

  function closestBlock(el) {
    let cur = el;
    while (cur && cur.nodeType === 1) {
      if (cur.hasAttribute('data-rr-block') || BLOCK_TAGS.has(cur.tagName)) return cur;
      cur = cur.parentElement;
    }
    return null;
  }

  function handleMutations(mutations) {
    if (!state.active || state.mutating) return;
    for (const m of mutations) {
      if (m.type === 'characterData') {
        const parent = m.target && m.target.parentElement;
        if (parent && !isInsideSkipped(parent)) {
          const blk = closestBlock(parent);
          if (blk) state.dirtyBlocks.add(blk);
        }
        continue;
      }
      for (const node of m.addedNodes) {
        if (node.nodeType === 1 && !isSkippedElement(node)) {
          const existingBlk = node.parentElement && node.parentElement.closest && node.parentElement.closest('[data-rr-block="1"]');
          if (existingBlk) {
            state.dirtyBlocks.add(existingBlk);
          }
          state.pendingRoots.add(node);
        } else if (node.nodeType === 3 && node.parentElement && !isInsideSkipped(node)) {
          const blk = closestBlock(node.parentElement);
          if (blk) state.dirtyBlocks.add(blk);
        }
      }
    }
    if (state.pendingRoots.size || state.dirtyBlocks.size) {
      clearTimeout(state.debounceTimer);
      state.debounceTimer = setTimeout(() => {
        const roots = [...state.pendingRoots];
        const dirty = [...state.dirtyBlocks];
        state.pendingRoots.clear();
        state.dirtyBlocks.clear();
        if (!state.active) return;

        state.mutating = true;
        try {
          for (const blk of dirty) {
            if (!blk.isConnected) continue;
            unwrapContainer(blk);
            processBlock(blk);
          }
        } finally {
          state.mutating = false;
        }
        for (const r of roots) {
          if (r.isConnected) processTree(r);
        }
      }, 200);
    }
  }

  function startObserver() {
    if (state.observer) state.observer.disconnect();
    state.observer = new MutationObserver(handleMutations);
    if (document.body) {
      state.observer.observe(document.body, { childList: true, subtree: true, characterData: true });
    }
  }

  function enable(newSettings) {
    const prevDensity = state.settings.density;
    const wasActive = state.active;
    if (newSettings) state.settings = { ...state.settings, ...newSettings };

    ensureStyle();
    document.documentElement.classList.add('rr-active');
    state.active = true;

    if (wasActive && prevDensity !== state.settings.density) {
      // Density changed: unwrap and re-segment cleanly across light & shadow DOM
      state.mutating = true;
      try {
        for (const sr of [...state.shadowRoots]) {
          if (sr.host && sr.host.isConnected) unwrapContainer(sr);
        }
        unwrapContainer(document);
      } finally {
        state.mutating = false;
      }
      processTree(document.body);
    } else if (!wasActive) {
      processTree(document.body);
      startObserver();
    }
    return { ok: true, active: true };
  }

  function disable() {
    state.active = false;
    clearTimeout(state.debounceTimer);
    clearTimeout(state.shadowProbeTimer);
    state.shadowProbeTimer = null;
    state.pendingRoots.clear();
    state.dirtyBlocks.clear();
    state.shadowProbeQueue.clear();
    if (state.observer) {
      state.observer.disconnect();
      state.observer = null;
    }
    restoreDOM();
    return { ok: true, active: false };
  }

  function cloneCleanHTML(node) {
    const clone = node.cloneNode(true);
    if (clone.querySelectorAll) {
      for (const wrap of clone.querySelectorAll('span.rr-wrap')) {
        const orig = wrap.dataset.rrOrig ?? wrap.textContent ?? '';
        wrap.replaceWith(document.createTextNode(orig));
      }
    }
    return clone;
  }

  function extractForApp(fallbackSelection) {
    const sel = window.getSelection();
    const selText = (sel ? sel.toString().trim() : '') || (fallbackSelection || '').trim();
    if (selText.length >= 2) {
      let html = '';
      if (sel && sel.rangeCount > 0) {
        try {
          const box = document.createElement('div');
          for (let i = 0; i < sel.rangeCount; i++) {
            box.appendChild(sel.getRangeAt(i).cloneContents());
          }
          const clean = cloneCleanHTML(box);
          html = clean.innerHTML;
        } catch {}
      }
      return {
        ok: true,
        mode: 'selection',
        title: document.title || '网页',
        url: location.href,
        html,
        plainText: selText
      };
    }

    const candidate = document.querySelector('article') || document.querySelector('main') || document.body;
    const clean = cloneCleanHTML(candidate);
    return {
      ok: true,
      mode: 'article',
      title: document.title || '网页',
      url: location.href,
      html: clean.innerHTML || '',
      plainText: (clean.innerText || clean.textContent || '').trim()
    };
  }

  chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
    if (!msg || !msg.type) return;
    switch (msg.type) {
      case 'RR_PING':
        if (IS_TOP) sendResponse({ ok: true, active: state.active });
        return;
      case 'RR_GET_STATE':
        if (IS_TOP) sendResponse({ ok: true, active: state.active, host: location.hostname });
        return;
      case 'RR_APPLY': {
        const res = enable(msg.settings);
        if (IS_TOP) sendResponse(res);
        return;
      }
      case 'RR_DISABLE': {
        const res = disable();
        if (IS_TOP) sendResponse(res);
        return;
      }
      case 'RR_TOGGLE': {
        const res = state.active ? disable() : enable(msg.settings);
        if (IS_TOP) sendResponse(res);
        return;
      }
      case 'RR_EXTRACT_FOR_APP':
        if (IS_TOP) sendResponse(extractForApp(msg.fallbackSelection));
        return;
    }
  });
})();
