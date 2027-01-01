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
  const TABLE_NUM_RE = /[¥$€£+-]?\d+(?:[.,:/\-–—]\d+)*%?/g;

  const DEFAULT_SANS_STACK = '"Noto Sans SC", "Source Han Sans SC", "PingFang SC", "Microsoft YaHei", -apple-system, BlinkMacSystemFont, sans-serif';
  const DEFAULT_SERIF_STACK = '"Noto Serif SC", "Source Han Serif SC", "Songti SC", Georgia, serif';

  // Strictly monotonic 4-level contrast opacity curves (matches desktop app)
  const CONTRAST_OPACITY = [
    { body: 0.90, minor: 0.96 }, // 1/4 柔和
    { body: 0.78, minor: 0.91 }, // 2/4 标准
    { body: 0.65, minor: 0.85 }, // 3/4 清晰
    { body: 0.52, minor: 0.78 }  // 4/4 锐利
  ];

  // Low-saturation, paper-harmonious highlight color schemes (calibrated for light & dark pages)
  const HIGHLIGHT_SCHEMES = {
    ink: {
      lightColor: 'currentColor', darkColor: 'currentColor',
      light: [{ m: '4.2%', l: '8.8%' }, { m: '6.0%', l: '12.5%' }, { m: '8.2%', l: '16.5%' }, { m: '10.5%', l: '21.0%' }],
      dark:  [{ m: '4.8%', l: '9.6%' }, { m: '6.8%', l: '13.6%' }, { m: '9.2%', l: '18.2%' }, { m: '11.8%', l: '23.0%' }]
    },
    slate: {
      lightColor: 'rgb(62, 96, 134)', darkColor: 'rgb(142, 178, 214)',
      light: [{ m: '5.0%', l: '10.2%' }, { m: '7.2%', l: '14.5%' }, { m: '9.6%', l: '19.2%' }, { m: '12.4%', l: '24.2%' }],
      dark:  [{ m: '6.0%', l: '12.0%' }, { m: '8.5%', l: '17.0%' }, { m: '11.2%', l: '22.2%' }, { m: '14.2%', l: '27.8%' }]
    },
    sage: {
      lightColor: 'rgb(66, 108, 88)', darkColor: 'rgb(144, 188, 162)',
      light: [{ m: '5.0%', l: '10.2%' }, { m: '7.2%', l: '14.5%' }, { m: '9.6%', l: '19.2%' }, { m: '12.4%', l: '24.2%' }],
      dark:  [{ m: '6.0%', l: '12.0%' }, { m: '8.5%', l: '17.0%' }, { m: '11.2%', l: '22.2%' }, { m: '14.2%', l: '27.8%' }]
    },
    sand: {
      lightColor: 'rgb(154, 114, 56)', darkColor: 'rgb(214, 180, 122)',
      light: [{ m: '6.0%', l: '11.8%' }, { m: '8.5%', l: '16.8%' }, { m: '11.4%', l: '22.0%' }, { m: '14.6%', l: '27.6%' }],
      dark:  [{ m: '5.6%', l: '11.2%' }, { m: '8.0%', l: '16.0%' }, { m: '10.6%', l: '21.0%' }, { m: '13.5%', l: '26.5%' }]
    },
    mauve: {
      lightColor: 'rgb(122, 88, 118)', darkColor: 'rgb(190, 156, 188)',
      light: [{ m: '5.2%', l: '10.5%' }, { m: '7.5%', l: '15.0%' }, { m: '10.0%', l: '19.6%' }, { m: '12.8%', l: '24.8%' }],
      dark:  [{ m: '6.0%', l: '12.0%' }, { m: '8.5%', l: '17.0%' }, { m: '11.2%', l: '22.2%' }, { m: '14.2%', l: '27.8%' }]
    }
  };

  function detectDarkPage() {
    try {
      const sampleEl = document.querySelector('article p, main p, [data-rr-block], p') || document.body || document.documentElement;
      const col = sampleEl ? getComputedStyle(sampleEl).color : '';
      const m = col && col.match(/rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)/i);
      if (m) {
        const lum = 0.299 * Number(m[1]) + 0.587 * Number(m[2]) + 0.114 * Number(m[3]);
        return lum > 140;
      }
    } catch {}
    return window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
  }

  const weightProfileCache = new Map();

  const state = {
    active: false,
    settings: {
      density: 2,
      contrast: 1,
      emphasisMode: 'weight',
      highlightColor: 'ink',
      highlightEnglish: false,
      weightBody: 300,
      weightMinor: 500,
      weightLead: 700,
      fontMode: 'page',
      sansFont: '',
      serifFont: '',
      tableRapid: true,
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

  function quoteFontName(raw) {
    const cleaned = String(raw || '').replace(/["'\\;{}<>]/g, '').trim();
    if (!cleaned) return '';
    if (s.emphasisMode === 'highlight') {
      const hlEn = Boolean(s.highlightEnglish);
      const targets = hlEn ? '.rr-cjk, .rr-lat' : '.rr-cjk';
      const minorTargets = hlEn ? '.rr-cjk.rr-minor, .rr-lat.rr-minor' : '.rr-cjk.rr-minor';
      const leadTargets = hlEn ? '.rr-cjk.rr-lead, .rr-lat.rr-lead' : '.rr-cjk.rr-lead';
      const scaleExpr = hlEn ? '1' : 'var(--rr-hl-scale, 1)';
      extra += `
        ${targets} {
          font-weight: inherit !important;
          font-variation-settings: normal !important;
          -webkit-text-stroke-width: 0 !important;
          opacity: 1 !important;
        }
        ${minorTargets} {
          background-color: color-mix(in srgb, var(--rr-hl-color, currentColor) calc(var(--rr-hl-minor, 6%) * ${scaleExpr}), transparent) !important;
          border-radius: 3px;
          padding: 0.04em 0;
          box-decoration-break: clone;
          -webkit-box-decoration-break: clone;
        }
        ${leadTargets} {
          background-color: color-mix(in srgb, var(--rr-hl-color, currentColor) calc(var(--rr-hl-lead, 12.5%) * ${scaleExpr}), transparent) !important;
          border-radius: 3px;
          padding: 0.04em 0;
          box-decoration-break: clone;
          -webkit-box-decoration-break: clone;
        }`;
    }
    return `"${cleaned}"`;
  }

  function resolveCustomFontStack(s) {
    if (s.fontMode === 'sans') {
      const custom = quoteFontName(s.sansFont);
      return custom ? `${custom}, ${DEFAULT_SANS_STACK}` : DEFAULT_SANS_STACK;
    }
    if (s.fontMode === 'serif') {
      const custom = quoteFontName(s.serifFont);
      return custom ? `${custom}, ${DEFAULT_SERIF_STACK}` : DEFAULT_SERIF_STACK;
    }
    return '';
  }

  function detectActiveFontFamily(s) {
    const customStack = resolveCustomFontStack(s);
    if (customStack) return customStack;
    try {
      const sampleEl = document.querySelector('article p, main p, [data-rr-block], p') || document.body || document.documentElement;
      const ff = sampleEl ? getComputedStyle(sampleEl).fontFamily : '';
      return ff || DEFAULT_SANS_STACK;
    } catch {
      return DEFAULT_SANS_STACK;
    }
  }

  // Probe the active font's actual rendered ink density across weights 100..900 on a tiny
  // offscreen canvas (<0.5ms, cached per font-family). This lets us detect variable fonts vs
  // discrete static fonts (like Microsoft YaHei which only ships 400 & 700) so every 25-unit
  // slider notch produces a strictly monotonic, perceptually linear visual change.
  function probeFontWeightProfile(fontFamily) {
    const key = String(fontFamily || '').trim();
    if (weightProfileCache.has(key)) return weightProfileCache.get(key);

    const fallback = { isVariable: false, natives: [400, 700], minAxis: 400, maxAxis: 700 };
    try {
      const canvas = document.createElement('canvas');
      canvas.width = 76;
      canvas.height = 32;
      const ctx = canvas.getContext('2d', { willReadFrequently: true });
      if (!ctx) {
        weightProfileCache.set(key, fallback);
        return fallback;
      }

      const measureInk = (w) => {
        ctx.clearRect(0, 0, canvas.width, canvas.height);
        ctx.fillStyle = '#000';
        ctx.font = `${w} 22px ${key}`;
        ctx.fillText('永Aa', 4, 24);
        const data = ctx.getImageData(0, 0, canvas.width, canvas.height).data;
        let sum = 0;
        for (let i = 3; i < data.length; i += 4) sum += data[i];
        return sum;
      };

      const steps = [100, 200, 300, 400, 500, 600, 700, 800, 900];
      const inks = {};
      for (const w of steps) inks[w] = measureInk(w);
      const ink450 = measureInk(450);

      if (!inks[400] || inks[400] < 100) {
        weightProfileCache.set(key, fallback);
        return fallback;
      }

      const span400to700 = Math.max(1, Math.abs(inks[700] - inks[400]));
      const isVariable =
        inks[500] > inks[400] * 1.025 &&
        ink450 > inks[400] + Math.max(span400to700 * 0.04, inks[400] * 0.01) &&
        ink450 < inks[500] - Math.max(span400to700 * 0.04, inks[400] * 0.01);

      if (isVariable) {
        let minAxis = 100;
        for (let i = 0; i < steps.length - 1; i++) {
          if (Math.abs(inks[steps[i + 1]] - inks[steps[i]]) / Math.max(1, inks[steps[i]]) > 0.015) {
            minAxis = steps[i];
            break;
          }
        }
        let maxAxis = 900;
        for (let i = steps.length - 1; i > 0; i--) {
          if (Math.abs(inks[steps[i]] - inks[steps[i - 1]]) / Math.max(1, inks[steps[i - 1]]) > 0.015) {
            maxAxis = steps[i];
            break;
          }
        }
        const prof = { isVariable: true, natives: steps, minAxis, maxAxis };
        weightProfileCache.set(key, prof);
        return prof;
      }

      // Group discrete plateaus (weights whose ink differs by < 2%)
      const groups = [[steps[0]]];
      for (let i = 1; i < steps.length; i++) {
        const prevGroup = groups[groups.length - 1];
        const refInk = inks[prevGroup[0]];
        const curInk = inks[steps[i]];
        if (Math.abs(curInk - refInk) / Math.max(1, refInk) < 0.02) {
          prevGroup.push(steps[i]);
        } else {
          groups.push([steps[i]]);
        }
      }

      const natives = groups.map((g) => {
        if (g.includes(400)) return 400;
        if (g.includes(700)) return 700;
        return g[Math.floor(g.length / 2)];
      });

      const prof = {
        isVariable: false,
        natives: natives.length ? natives : [400, 700],
        minAxis: natives[0] || 400,
        maxAxis: natives[natives.length - 1] || 700
      };
      weightProfileCache.set(key, prof);
      return prof;
    } catch {
      weightProfileCache.set(key, fallback);
      return fallback;
    }
  }

  // Maps a user-chosen weight (100..900) into continuous, jump-free rendering parameters:
  // { cssWeight, vfWeight, strokeEm, fade }.
  function resolveWeightRender(profile, targetW) {
    if (profile.isVariable) {
      let fade = 1;
      let stroke = 0;
      if (targetW < profile.minAxis) {
        const deficit = profile.minAxis - targetW;
        fade = Math.max(0.68, 1 - (deficit / 300) * 0.30);
      } else if (targetW > profile.maxAxis) {
        const excess = targetW - profile.maxAxis;
        stroke = Math.min(0.024, (excess / 300) * 0.024);
      }
      return { cssWeight: targetW, vfWeight: targetW, strokeEm: stroke, fade };
    }

    const natives = profile.natives;
    const minN = natives[0];
    const maxN = natives[natives.length - 1];

    if (targetW < minN) {
      const deficit = minN - targetW;
      return {
        cssWeight: minN,
        vfWeight: targetW,
        strokeEm: 0,
        fade: Math.max(0.64, 1 - (deficit / 300) * 0.34)
      };
    }
    if (targetW >= maxN) {
      const excess = targetW - maxN;
      return {
        cssWeight: maxN,
        vfWeight: targetW,
        strokeEm: Math.min(0.042, (excess / 300) * 0.036),
        fade: 1
      };
    }

    // Between two discrete native weights: stay on `low` and add smooth sub-pixel stroke
    // across [low, high) so there is NO flat zone and NO abrupt cliff jump at 550->600.
    let low = minN;
    for (let i = 0; i < natives.length; i++) {
      if (natives[i] <= targetW) low = natives[i];
      else break;
    }
    const delta = targetW - low;
    return {
      cssWeight: low,
      vfWeight: targetW,
      strokeEm: Math.min(0.044, (delta / 300) * 0.044),
      fade: 1
    };
  }

  function buildShadowCSS() {
    const s = state.settings;
    const customStack = resolveCustomFontStack(s);
    let extra = '';
    if (customStack) {
      extra += `
        [data-rr-block] {
          font-family: ${customStack} !important;
        }`;
    }
    if (s.monoLinks !== false) {
      extra += `
        [data-rr-block] a,
        [data-rr-block] a:visited,
        [data-rr-block] a:hover {
          color: inherit !important;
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
          font-variation-settings: "wght" var(--rr-vf-body, 300) !important;
          -webkit-text-stroke: 0 transparent !important;
          color: inherit !important;
          text-decoration: none !important;
        }
        li::marker {
          opacity: 0.44;
          font-weight: 400;
        }`;
    }
    if (s.emphasisMode === 'highlight') {
      const hlEn = Boolean(s.highlightEnglish);
      const targets = hlEn ? '.rr-cjk, .rr-lat' : '.rr-cjk';
      const minorTargets = hlEn ? '.rr-cjk.rr-minor, .rr-lat.rr-minor' : '.rr-cjk.rr-minor';
      const leadTargets = hlEn ? '.rr-cjk.rr-lead, .rr-lat.rr-lead' : '.rr-cjk.rr-lead';
      const scaleExpr = hlEn ? '1' : 'var(--rr-hl-scale, 1)';
      extra += `
        ${targets} {
          font-weight: inherit !important;
          font-variation-settings: normal !important;
          -webkit-text-stroke-width: 0 !important;
          opacity: 1 !important;
        }
        ${minorTargets} {
          background-color: color-mix(in srgb, var(--rr-hl-color, currentColor) calc(var(--rr-hl-minor, 6%) * ${scaleExpr}), transparent) !important;
          border-radius: 3px;
          padding: 0.04em 0;
          box-decoration-break: clone;
          -webkit-box-decoration-break: clone;
        }
        ${leadTargets} {
          background-color: color-mix(in srgb, var(--rr-hl-color, currentColor) calc(var(--rr-hl-lead, 12.5%) * ${scaleExpr}), transparent) !important;
          border-radius: 3px;
          padding: 0.04em 0;
          box-decoration-break: clone;
          -webkit-box-decoration-break: clone;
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
        font-variation-settings: "wght" var(--rr-vf-body, 300);
        -webkit-text-stroke-width: var(--rr-stroke-body, 0em);
        -webkit-text-stroke-color: currentColor;
        opacity: calc(var(--rr-op-body, 0.78) * var(--rr-fade-body, 1));
      }
      .rr-minor {
        font-weight: var(--rr-w-minor, 500) !important;
        font-variation-settings: "wght" var(--rr-vf-minor, 500);
        -webkit-text-stroke-width: var(--rr-stroke-minor, 0em);
        -webkit-text-stroke-color: currentColor;
        opacity: calc(var(--rr-op-minor, 0.91) * var(--rr-fade-minor, 1));
      }
      .rr-lead {
        font-weight: var(--rr-w-lead, 700) !important;
        font-variation-settings: "wght" var(--rr-vf-lead, 700);
        -webkit-text-stroke-width: var(--rr-stroke-lead, 0em);
        -webkit-text-stroke-color: currentColor;
        opacity: var(--rr-fade-lead, 1) !important;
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
          font-variation-settings: "wght" var(--rr-vf-body, 300);
          -webkit-text-stroke-width: var(--rr-stroke-body, 0em);
          -webkit-text-stroke-color: currentColor;
          opacity: calc(var(--rr-op-body, 0.78) * var(--rr-fade-body, 1));
        }
        html.rr-active .rr-minor {
          font-weight: var(--rr-w-minor, 500) !important;
          font-variation-settings: "wght" var(--rr-vf-minor, 500);
          -webkit-text-stroke-width: var(--rr-stroke-minor, 0em);
          -webkit-text-stroke-color: currentColor;
          opacity: calc(var(--rr-op-minor, 0.91) * var(--rr-fade-minor, 1));
        }
        html.rr-active .rr-lead {
          font-weight: var(--rr-w-lead, 700) !important;
          font-variation-settings: "wght" var(--rr-vf-lead, 700);
          -webkit-text-stroke-width: var(--rr-stroke-lead, 0em);
          -webkit-text-stroke-color: currentColor;
          opacity: var(--rr-fade-lead, 1) !important;
        }
        html.rr-active.rr-mode-highlight .rr-cjk,
        html.rr-active.rr-mode-highlight.rr-hl-en .rr-lat {
          font-weight: inherit !important;
          font-variation-settings: normal !important;
          -webkit-text-stroke-width: 0 !important;
          opacity: 1 !important;
        }
        html.rr-active.rr-mode-highlight .rr-cjk.rr-minor {
          background-color: color-mix(in srgb, var(--rr-hl-color, currentColor) calc(var(--rr-hl-minor, 6%) * var(--rr-hl-scale, 1)), transparent) !important;
          border-radius: 3px;
          padding: 0.04em 0;
          box-decoration-break: clone;
          -webkit-box-decoration-break: clone;
        }
        html.rr-active.rr-mode-highlight .rr-cjk.rr-lead {
          background-color: color-mix(in srgb, var(--rr-hl-color, currentColor) calc(var(--rr-hl-lead, 12.5%) * var(--rr-hl-scale, 1)), transparent) !important;
          border-radius: 3px;
          padding: 0.04em 0;
          box-decoration-break: clone;
          -webkit-box-decoration-break: clone;
        }
        html.rr-active.rr-mode-highlight.rr-hl-en .rr-cjk.rr-minor,
        html.rr-active.rr-mode-highlight.rr-hl-en .rr-lat.rr-minor {
          background-color: color-mix(in srgb, var(--rr-hl-color, currentColor) var(--rr-hl-minor, 6%), transparent) !important;
          border-radius: 3px;
          padding: 0.04em 0;
          box-decoration-break: clone;
          -webkit-box-decoration-break: clone;
        }
        html.rr-active.rr-mode-highlight.rr-hl-en .rr-cjk.rr-lead,
        html.rr-active.rr-mode-highlight.rr-hl-en .rr-lat.rr-lead {
          background-color: color-mix(in srgb, var(--rr-hl-color, currentColor) var(--rr-hl-lead, 12.5%), transparent) !important;
          border-radius: 3px;
          padding: 0.04em 0;
          box-decoration-break: clone;
          -webkit-box-decoration-break: clone;
        }
        html.rr-active.rr-font-override [data-rr-block] {
          font-family: var(--rr-font-stack) !important;
        }
        html.rr-active.rr-mono-links [data-rr-block] a,
        html.rr-active.rr-mono-links [data-rr-block] a:visited,
        html.rr-active.rr-mono-links [data-rr-block] a:hover {
          color: inherit !important;
          text-decoration-color: color-mix(in srgb, currentColor 34%, transparent) !important;
          text-underline-offset: 0.18em !important;
          text-decoration-thickness: 1px !important;
        }
        html.rr-active.rr-mute-meta .rr-cit,
        html.rr-active.rr-mute-meta sup.reference,
        html.rr-active.rr-mute-meta sup.reference a {
          opacity: 0.42 !important;
          font-weight: var(--rr-w-body, 300) !important;
          font-variation-settings: "wght" var(--rr-vf-body, 300) !important;
          -webkit-text-stroke: 0 transparent !important;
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
    const scheme = HIGHLIGHT_SCHEMES[s.highlightColor] || HIGHLIGHT_SCHEMES.ink;
    const isDarkPage = detectDarkPage();
    const hlColor = isDarkPage ? scheme.darkColor : scheme.lightColor;
    const hlPair = (isDarkPage ? scheme.dark : scheme.light)[cIdx];
    const wBody = clampWeight(s.weightBody, 300);
    const wMinor = Math.max(wBody, clampWeight(s.weightMinor, 500));
    const wLead = Math.max(wMinor, clampWeight(s.weightLead, 700));

    const customStack = resolveCustomFontStack(s);
    if (customStack) {
      root.style.setProperty('--rr-font-stack', customStack);
      root.classList.add('rr-font-override');
    } else {
      root.style.removeProperty('--rr-font-stack');
      root.classList.remove('rr-font-override');
    }

    const activeFont = detectActiveFontFamily(s);
    const profile = probeFontWeightProfile(activeFont);
    const rb = resolveWeightRender(profile, wBody);
    const rm = resolveWeightRender(profile, wMinor);
    const rl = resolveWeightRender(profile, wLead);

    root.style.setProperty('--rr-w-body', String(rb.cssWeight));
    root.style.setProperty('--rr-vf-body', String(rb.vfWeight));
    root.style.setProperty('--rr-stroke-body', rb.strokeEm > 0.0005 ? `${rb.strokeEm.toFixed(4)}em` : '0em');
    root.style.setProperty('--rr-fade-body', rb.fade.toFixed(3));

    root.style.setProperty('--rr-w-minor', String(rm.cssWeight));
    root.style.setProperty('--rr-vf-minor', String(rm.vfWeight));
    root.style.setProperty('--rr-stroke-minor', rm.strokeEm > 0.0005 ? `${rm.strokeEm.toFixed(4)}em` : '0em');
    root.style.setProperty('--rr-fade-minor', rm.fade.toFixed(3));

    root.style.setProperty('--rr-w-lead', String(rl.cssWeight));
    root.style.setProperty('--rr-vf-lead', String(rl.vfWeight));
    root.style.setProperty('--rr-stroke-lead', rl.strokeEm > 0.0005 ? `${rl.strokeEm.toFixed(4)}em` : '0em');
    root.style.setProperty('--rr-fade-lead', rl.fade.toFixed(3));

    root.style.setProperty('--rr-op-body', String(curve.body));
    root.style.setProperty('--rr-op-minor', String(curve.minor));
    root.style.setProperty('--rr-hl-color', hlColor);
    root.style.setProperty('--rr-hl-minor', hlPair.m);
    root.style.setProperty('--rr-hl-lead', hlPair.l);

    root.classList.toggle('rr-mode-highlight', s.emphasisMode === 'highlight');
    root.classList.toggle('rr-hl-en', Boolean(s.highlightEnglish));
    root.classList.toggle('rr-mono-links', s.monoLinks !== false);
    root.classList.toggle('rr-mute-meta', s.muteCitations !== false);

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

      if (el.shadowRoot) {
        walk(el.shadowRoot);
      } else if (el.tagName.includes('-')) {
        scheduleShadowProbe(el);
      }

      if (isBlockCandidate(el)) {
        if (!hasBlockChild(el)) {
          blocks.push(el);
          for (let ch = el.firstElementChild; ch; ch = ch.nextElementSibling) {
            if (ch.shadowRoot || ch.tagName.includes('-')) walk(ch);
          }
          return;
        }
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
    for (const b of blocks) {
      b.removeAttribute('data-rr-block');
      b.style.removeProperty('--rr-hl-scale');
    }
    if (container.nodeType === 1 && container.hasAttribute('data-rr-block')) {
      container.removeAttribute('data-rr-block');
      container.style.removeProperty('--rr-hl-scale');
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

  function findTableNumberRanges(text) {
    const out = [];
    TABLE_NUM_RE.lastIndex = 0;
    let m;
    while ((m = TABLE_NUM_RE.exec(text)) !== null) {
      out.push({ start: m.index, end: m.index + m[0].length });
    }
    return out;
  }

  // Matches desktop app's smart table rules:
  // - If tableRapid is OFF -> skip all table cells.
  // - Always skip header cells (<th>, inside <thead>, or first row of a headerless table)
  //   and the first column of multi-column tables.
  function tableCellPolicy(blockEl) {
    const cell = blockEl.closest ? blockEl.closest('td, th') : null;
    if (!cell) return { inTable: false, skip: false };
    if (state.settings.tableRapid === false) return { inTable: true, skip: true };
    if (cell.tagName === 'TH') return { inTable: true, skip: true };
    if (cell.closest('thead')) return { inTable: true, skip: true };
    const tr = cell.closest('tr');
    if (tr) {
      const tbl = tr.closest('table');
      if (tbl && !tbl.querySelector('thead') && tbl.rows && tbl.rows.length > 1 && tr === tbl.rows[0]) {
        return { inTable: true, skip: true };
      }
      if (tr.cells && tr.cells.length > 1 && cell.cellIndex === 0) {
        return { inTable: true, skip: true };
      }
    }
    return { inTable: true, skip: false };
  }

  function processBlock(blockEl) {
    if (!blockEl || !blockEl.isConnected || isSkippedElement(blockEl)) return;
    if (blockEl.getAttribute('data-rr-block') === '1') return;

    const tblPol = tableCellPolicy(blockEl);
    if (tblPol.skip) return;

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
    if (trimmed.length < 4) return;
    if (!/[\p{Script=Han}\p{Script=Latin}]/u.test(trimmed)) return;

    const density = Math.max(0, Math.min(4, Number(state.settings.density) || 0));
    const citations = findCitationRanges(combined);
    const protectedRanges = citations.map(([start, end]) => ({ start, end }));
    if (tblPol.inTable) {
      // Protect numeric tokens inside table body cells (matches desktop app)
      for (const nr of findTableNumberRanges(combined)) {
        protectedRanges.push(nr);
      }
    }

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

    // Classify script per UTF-16 code unit (1=latin, 2=cjk/non-latin, 3=isolated space)
    // and compute mixed-script wash attenuation so Chinese washes never overpower Bionic English.
    const scriptClass = new Uint8Array(combined.length);
    let cjkCount = 0;
    let latinCount = 0;
    for (let i = 0; i < combined.length; ) {
      const cp = combined.codePointAt(i);
      const step = cp > 0xFFFF ? 2 : 1;
      const ch = step === 2 ? combined.slice(i, i + 2) : combined[i];
      let sc = 0;
      if (charClass[i] >= 1 && charClass[i] <= 2 && (ch === ' ' || ch === '\t' || ch === '\u00A0')) {
        sc = 3;
      } else if (/\p{Script=Latin}/u.test(ch)) {
        sc = 1;
        latinCount++;
      } else if (
        /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]/u.test(ch) ||
        (cp >= 0x3000 && cp <= 0x303F) ||
        (cp >= 0xFF00 && cp <= 0xFFEF)
      ) {
        sc = 2;
        if (/[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]/u.test(ch)) {
          cjkCount++;
        }
      }
      scriptClass[i] = sc;
      if (step === 2) scriptClass[i + 1] = sc;
      i += step;
    }
    let lastExp = 0;
    for (let i = 0; i < scriptClass.length; i++) {
      if (scriptClass[i] === 1 || scriptClass[i] === 2) lastExp = scriptClass[i];
      else if (scriptClass[i] === 0 && lastExp) scriptClass[i] = lastExp;
    }
    let nextExp = 0;
    for (let i = scriptClass.length - 1; i >= 0; i--) {
      if (scriptClass[i] === 1 || scriptClass[i] === 2) nextExp = scriptClass[i];
      else if (scriptClass[i] === 0) scriptClass[i] = nextExp || 2;
    }

    if (cjkCount > 0 && latinCount >= 4) {
      const ratio = latinCount / (cjkCount + latinCount);
      if (ratio > 0.05) {
        const t = Math.min(1, (ratio - 0.05) / 0.40);
        const scale = 1 - 0.42 * t;
        blockEl.style.setProperty('--rr-hl-scale', scale.toFixed(3));
      }
    }

    for (const seg of segments) {
      const { node, start, end, text } = seg;
      if (!text.trim()) continue;
      if (!node.parentNode) continue;

      const wrap = document.createElement('span');
      wrap.className = 'rr-wrap';
      wrap.dataset.rrOrig = text;

      const spanKey = (idx) => (charClass[idx] === 3 ? 30 : charClass[idx] * 10 + scriptClass[idx]);
      let runStart = start;
      let runKey = spanKey(start);
      for (let i = start + 1; i <= end; i++) {
        const k = i < end ? spanKey(i) : -1;
        if (k !== runKey) {
          const piece = combined.slice(runStart, i);
          if (piece) {
            const code = charClass[runStart];
            const sc = scriptClass[runStart];
            const sp = document.createElement('span');
            if (code === 3) {
              sp.className = 'rr-cit';
            } else if (sc === 3) {
              sp.className = 'rr-cjk rr-body';
            } else {
              sp.className = `${classNames[code] || 'rr-body'} ${sc === 1 ? 'rr-lat' : 'rr-cjk'}`;
            }
            sp.textContent = piece;
            wrap.appendChild(sp);
          }
          runStart = i;
          runKey = k;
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
      for (const sr of [...state.shadowRoots]) {
        if (sr.host && sr.host.isConnected) {
          unwrapContainer(sr);
          const st = sr.getElementById ? sr.getElementById(STYLE_ID) : sr.querySelector('#' + STYLE_ID);
          if (st) st.remove();
        }
        detachShadowRoot(sr);
      }
      unwrapContainer(document);
      const root = document.documentElement;
      root.classList.remove('rr-active', 'rr-mode-highlight', 'rr-hl-en', 'rr-mono-links', 'rr-mute-meta', 'rr-font-override');
      for (const prop of [
        '--rr-font-stack', '--rr-op-body', '--rr-op-minor',
        '--rr-hl-color', '--rr-hl-minor', '--rr-hl-lead',
        '--rr-w-body', '--rr-vf-body', '--rr-stroke-body', '--rr-fade-body',
        '--rr-w-minor', '--rr-vf-minor', '--rr-stroke-minor', '--rr-fade-minor',
        '--rr-w-lead', '--rr-vf-lead', '--rr-stroke-lead', '--rr-fade-lead'
      ]) {
        root.style.removeProperty(prop);
      }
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
    const prevTableRapid = state.settings.tableRapid !== false;
    const wasActive = state.active;
    if (newSettings) state.settings = { ...state.settings, ...newSettings };
    const nextTableRapid = state.settings.tableRapid !== false;

    ensureStyle();
    document.documentElement.classList.add('rr-active');
    state.active = true;

    if (wasActive && (prevDensity !== state.settings.density || prevTableRapid !== nextTableRapid)) {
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
