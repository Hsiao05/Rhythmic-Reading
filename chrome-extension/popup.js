'use strict';

const DEFAULTS = {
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
  muteCitations: true,
  autoHosts: {}
};

const PRESET_FONTS = [
  'Noto Sans SC',
  'Source Han Sans SC',
  'PingFang SC',
  'HarmonyOS Sans SC',
  'MiSans',
  'Microsoft YaHei',
  'Noto Serif SC',
  'Source Han Serif SC',
  'Songti SC',
  'LXGW WenKai',
  'Inter',
  'SF Pro Text',
  'Georgia'
];

let currentTab = null;
let currentHost = '';
let pageActive = false;
let settings = { ...DEFAULTS };
let localFontsLoaded = false;
let fontInputTimer = null;

const $ = (id) => document.getElementById(id);

function isScriptable(url) {
  return typeof url === 'string' && /^https?:\/\//i.test(url);
}

function showToast(text) {
  const el = $('toast');
  el.textContent = text;
  el.hidden = false;
  clearTimeout(showToast._t);
  showToast._t = setTimeout(() => { el.hidden = true; }, 2200);
}

function populateFontDatalist(names) {
  const list = $('localFontList');
  list.innerHTML = '';
  for (const name of names) {
    const opt = document.createElement('option');
    opt.value = name;
    list.appendChild(opt);
  }
}

function activeCustomFontKey() {
  return settings.fontMode === 'serif' ? 'serifFont' : 'sansFont';
}

function render() {
  $('togglePage').checked = pageActive;
  $('hostName').textContent = currentHost || '不可用页面';
  const remembered = Boolean(currentHost && settings.autoHosts && settings.autoHosts[currentHost]);
  $('autoHostBtn').classList.toggle('active', remembered);
  $('autoHostBtn').textContent = remembered ? '已记住此网站' : '记住此网站';
  $('autoHostBtn').disabled = !currentHost;
  $('togglePage').disabled = !currentHost;

  $('densityVal').textContent = `${settings.density + 1}/5`;
  $('contrastVal').textContent = `${settings.contrast + 1}/4`;
  $('weightBodyVal').textContent = String(settings.weightBody);
  $('weightMinorVal').textContent = String(settings.weightMinor);
  $('weightLeadVal').textContent = String(settings.weightLead);
  $('weightBodyRange').value = String(settings.weightBody);
  $('weightMinorRange').value = String(settings.weightMinor);
  $('weightLeadRange').value = String(settings.weightLead);

  // Table Rhythmic toggle grays out & disables when master Rhythmic toggle is off
  const tableRow = $('tableRapidRow');
  const tableCb = $('tableRapid');
  tableRow.classList.toggle('disabled-row', !pageActive);
  tableCb.disabled = !pageActive;
  tableCb.checked = pageActive && settings.tableRapid !== false;

  $('monoLinks').checked = settings.monoLinks !== false;
  $('muteCitations').checked = settings.muteCitations !== false;

  const activeMode = settings.emphasisMode === 'highlight' ? 'highlight' : 'weight';
  for (const btn of document.querySelectorAll('#modeSegmented .seg-btn')) {
    btn.classList.toggle('active', btn.dataset.mode === activeMode);
  }

  const activeHl = settings.highlightColor || 'ink';
  for (const btn of document.querySelectorAll('#hlColorGroup .swatch-btn')) {
    btn.classList.toggle('active', btn.dataset.hl === activeHl);
  }
  $('highlightEnglish').checked = Boolean(settings.highlightEnglish);

  for (const btn of document.querySelectorAll('#fontSegmented .seg-btn')) {
    btn.classList.toggle('active', btn.dataset.font === settings.fontMode);
  }

  // Custom font input row (shown for 等线 / 衬线, hidden for 网页)
  const cfRow = $('customFontRow');
  const cfInput = $('customFontInput');
  const clearBtn = $('clearFontBtn');
  if (settings.fontMode === 'sans' || settings.fontMode === 'serif') {
    cfRow.hidden = false;
    const key = activeCustomFontKey();
    const curVal = (settings[key] || '').trim();
    cfInput.placeholder = settings.fontMode === 'serif' ? '默认（Noto Serif）' : '默认（Noto Sans）';
    if (document.activeElement !== cfInput) {
      cfInput.value = curVal;
    }
    clearBtn.hidden = curVal.length === 0;
  } else {
    cfRow.hidden = true;
  }
}

async function ensureInjected(tabId) {
  try {
    const resp = await chrome.tabs.sendMessage(tabId, { type: 'RR_PING' });
    if (resp && resp.ok) return true;
  } catch {}
  await chrome.scripting.executeScript({
    target: { tabId, allFrames: true },
    files: ['engine.js', 'content.js']
  });
  return true;
}

async function syncPage(forceEnable) {
  await chrome.storage.sync.set(settings);
  if (!currentTab || !isScriptable(currentTab.url)) return;
  if (forceEnable === false) {
    try {
      await ensureInjected(currentTab.id);
      await chrome.tabs.sendMessage(currentTab.id, { type: 'RR_DISABLE' });
    } catch {}
    pageActive = false;
    chrome.runtime.sendMessage({ type: 'RR_UPDATE_BADGE', tabId: currentTab.id, active: false }).catch(() => {});
    render();
    return;
  }
  if (forceEnable === true || pageActive) {
    try {
      await ensureInjected(currentTab.id);
      const res = await chrome.tabs.sendMessage(currentTab.id, { type: 'RR_APPLY', settings });
      pageActive = Boolean(res && res.active);
      chrome.runtime.sendMessage({ type: 'RR_UPDATE_BADGE', tabId: currentTab.id, active: pageActive }).catch(() => {});
    } catch {
      showToast('当前页面不支持注入');
    }
  }
  render();
}

async function init() {
  populateFontDatalist(PRESET_FONTS);

  const saved = await chrome.storage.sync.get(DEFAULTS);
  settings = {
    ...DEFAULTS,
    ...saved,
    autoHosts: saved.autoHosts && typeof saved.autoHosts === 'object' ? { ...saved.autoHosts } : {}
  };

  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  currentTab = tab || null;
  if (currentTab && isScriptable(currentTab.url)) {
    try {
      currentHost = new URL(currentTab.url).hostname;
    } catch {}
    try {
      const resp = await chrome.tabs.sendMessage(currentTab.id, { type: 'RR_GET_STATE' });
      if (resp && resp.ok) pageActive = Boolean(resp.active);
    } catch {
      pageActive = false;
    }
  }
  render();
}

$('togglePage').addEventListener('change', (e) => {
  syncPage(e.target.checked);
});

$('autoHostBtn').addEventListener('click', async () => {
  if (!currentHost) return;
  const next = !settings.autoHosts[currentHost];
  if (next) settings.autoHosts[currentHost] = true;
  else delete settings.autoHosts[currentHost];
  await syncPage(next ? true : undefined);
});

$('densityMinus').addEventListener('click', () => {
  settings.density = Math.max(0, settings.density - 1);
  syncPage(true);
});
$('densityPlus').addEventListener('click', () => {
  settings.density = Math.min(4, settings.density + 1);
  syncPage(true);
});
$('densityReset').addEventListener('click', () => {
  settings.density = DEFAULTS.density;
  syncPage(true);
});

$('contrastMinus').addEventListener('click', () => {
  settings.contrast = Math.max(0, settings.contrast - 1);
  syncPage(true);
});
$('contrastPlus').addEventListener('click', () => {
  settings.contrast = Math.min(3, settings.contrast + 1);
  syncPage(true);
});
$('contrastReset').addEventListener('click', () => {
  settings.contrast = DEFAULTS.contrast;
  syncPage(true);
});

$('weightReset').addEventListener('click', () => {
  settings.weightBody = DEFAULTS.weightBody;
  settings.weightMinor = DEFAULTS.weightMinor;
  settings.weightLead = DEFAULTS.weightLead;
  syncPage(true);
});

function setWeight(key, rawValue) {
  const snapped = Math.max(100, Math.min(900, Math.round(Number(rawValue) / 25) * 25));
  settings[key] = snapped;
  // Keep weights monotonic: body <= minor <= lead
  if (key === 'weightBody') {
    if (settings.weightMinor < settings.weightBody) settings.weightMinor = settings.weightBody;
    if (settings.weightLead < settings.weightMinor) settings.weightLead = settings.weightMinor;
  } else if (key === 'weightMinor') {
    if (settings.weightBody > settings.weightMinor) settings.weightBody = settings.weightMinor;
    if (settings.weightLead < settings.weightMinor) settings.weightLead = settings.weightMinor;
  } else if (key === 'weightLead') {
    if (settings.weightMinor > settings.weightLead) settings.weightMinor = settings.weightLead;
    if (settings.weightBody > settings.weightMinor) settings.weightBody = settings.weightMinor;
  }
  syncPage(true);
}

for (const btn of document.querySelectorAll('.mini-btn')) {
  btn.addEventListener('click', () => {
    const key = btn.dataset.w;
    const delta = Number(btn.dataset.d);
    setWeight(key, (Number(settings[key]) || 400) + delta);
  });
}

for (const slider of document.querySelectorAll('.w-slider')) {
  slider.addEventListener('input', () => {
    setWeight(slider.dataset.w, slider.value);
  });
}

for (const btn of document.querySelectorAll('#modeSegmented .seg-btn')) {
  btn.addEventListener('click', () => {
    settings.emphasisMode = btn.dataset.mode === 'highlight' ? 'highlight' : 'weight';
    render();
    syncPage(true);
  });
}

for (const btn of document.querySelectorAll('#hlColorGroup .swatch-btn')) {
  btn.addEventListener('click', () => {
    settings.highlightColor = btn.dataset.hl || 'ink';
    render();
    syncPage(true);
  });
}

$('highlightEnglish').addEventListener('change', (e) => {
  settings.highlightEnglish = e.target.checked;
  syncPage(true);
});

for (const btn of document.querySelectorAll('#fontSegmented .seg-btn')) {
  btn.addEventListener('click', () => {
    settings.fontMode = btn.dataset.font;
    render();
    syncPage(true);
  });
}

function applyCustomFontValue(val, immediate) {
  const key = activeCustomFontKey();
  settings[key] = (val || '').trim();
  $('clearFontBtn').hidden = settings[key].length === 0;
  clearTimeout(fontInputTimer);
  if (immediate) {
    syncPage(true);
  } else {
    fontInputTimer = setTimeout(() => syncPage(true), 200);
  }
}

$('customFontInput').addEventListener('input', (e) => {
  applyCustomFontValue(e.target.value, false);
});

$('customFontInput').addEventListener('change', (e) => {
  applyCustomFontValue(e.target.value, true);
});

$('clearFontBtn').addEventListener('click', () => {
  $('customFontInput').value = '';
  applyCustomFontValue('', true);
});

$('scanFontsBtn').addEventListener('click', async () => {
  if (typeof window.queryLocalFonts !== 'function') {
    showToast('可直接输入已安装的字体名');
    $('customFontInput').focus();
    return;
  }
  try {
    const fonts = await window.queryLocalFonts();
    const seen = new Set();
    const names = [];
    for (const f of fonts) {
      if (f && f.family && !seen.has(f.family)) {
        seen.add(f.family);
        names.push(f.family);
      }
    }
    names.sort((a, b) => a.localeCompare(b, 'zh-CN'));
    if (names.length > 0) {
      populateFontDatalist(names);
      localFontsLoaded = true;
      showToast(`已读取 ${names.length} 个本机字体`);
    } else {
      showToast('未读取到本机字体，可手动输入');
    }
    $('customFontInput').focus();
  } catch {
    if (!localFontsLoaded) populateFontDatalist(PRESET_FONTS);
    showToast('已加载常用字体，也可直接输入字体名');
    $('customFontInput').focus();
  }
});

$('tableRapid').addEventListener('change', (e) => {
  if (!pageActive) return;
  settings.tableRapid = e.target.checked;
  syncPage(true);
});

$('monoLinks').addEventListener('change', (e) => {
  settings.monoLinks = e.target.checked;
  syncPage(true);
});

$('muteCitations').addEventListener('change', (e) => {
  settings.muteCitations = e.target.checked;
  syncPage(true);
});

$('openAppBtn').addEventListener('click', async () => {
  const btn = $('openAppBtn');
  btn.disabled = true;
  try {
    const res = await chrome.runtime.sendMessage({ type: 'RR_OPEN_IN_APP' });
    if (res && res.ok) {
      showToast('已在 Rhythmic Reading 中打开');
    } else {
      showToast('未检测到桌面端运行');
    }
  } catch {
    showToast('未检测到桌面端运行');
  } finally {
    btn.disabled = false;
  }
});

init();
