'use strict';

const DEFAULT_SETTINGS = {
  density: 2,         // 0..4 (display 1/5..5/5, default 3/5)
  contrast: 1,        // 0..3 (display 1/4..4/4, default 2/4)
  emphasisMode: 'weight', // 'weight' (default) | 'highlight'
  highlightColor: 'ink',  // 'ink' | 'slate' | 'sage' | 'sand' | 'mauve'
  highlightEnglish: false, // apply highlight blocks to English too (default false)
  weightBody: 300,    // 100..900
  weightMinor: 500,   // 100..900
  weightLead: 700,    // 100..900
  fontMode: 'page',   // 'page' | 'sans' | 'serif'
  sansFont: '',       // custom sans font family (empty = Noto Sans SC)
  serifFont: '',      // custom serif font family (empty = Noto Serif SC)
  tableRapid: true,   // 表格 Rhythmic (default on)
  monoLinks: true,
  muteCitations: true,
  autoHosts: {}       // hostname -> true
};

async function getSettings() {
  const data = await chrome.storage.sync.get(DEFAULT_SETTINGS);
  return {
    ...DEFAULT_SETTINGS,
    ...data,
    autoHosts: data.autoHosts && typeof data.autoHosts === 'object' ? data.autoHosts : {}
  };
}

function isScriptableURL(url) {
  return typeof url === 'string' && /^https?:\/\//i.test(url);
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

async function setBadge(tabId, active) {
  try {
    await chrome.action.setBadgeText({ tabId, text: active ? 'ON' : '' });
    if (active) {
      await chrome.action.setBadgeBackgroundColor({ tabId, color: '#1A1A1A' });
      await chrome.action.setBadgeTextColor({ tabId, color: '#FFFFFF' });
    }
  } catch {}
}

async function toggleTab(tab) {
  if (!tab || !tab.id || !isScriptableURL(tab.url)) return { ok: false };
  await ensureInjected(tab.id);
  const settings = await getSettings();
  const res = await chrome.tabs.sendMessage(tab.id, { type: 'RR_TOGGLE', settings });
  await setBadge(tab.id, Boolean(res && res.active));
  return res || { ok: false };
}

async function applyTab(tabId, settings) {
  await ensureInjected(tabId);
  const res = await chrome.tabs.sendMessage(tabId, { type: 'RR_APPLY', settings });
  await setBadge(tabId, Boolean(res && res.active));
  return res;
}

async function sendTabToDesktop(tab, selectionText) {
  if (!tab || !tab.id) return { ok: false, error: 'no-tab' };
  let payload = {
    title: tab.title || '网页',
    url: tab.url || '',
    text: selectionText || '',
    html: ''
  };
  if (isScriptableURL(tab.url)) {
    try {
      await ensureInjected(tab.id);
      const extracted = await chrome.tabs.sendMessage(tab.id, {
        type: 'RR_EXTRACT_FOR_APP',
        fallbackSelection: selectionText || ''
      });
      if (extracted && extracted.ok) {
        payload = {
          title: extracted.title || payload.title,
          url: extracted.url || payload.url,
          html: extracted.html || '',
          text: extracted.plainText || payload.text
        };
      }
    } catch {
      try {
        const results = await chrome.scripting.executeScript({
          target: { tabId: tab.id },
          files: ['extractor.js']
        });
        if (results && results[0] && results[0].result) {
          const res = results[0].result;
          payload = {
            title: res.title || payload.title,
            url: res.url || payload.url,
            html: res.html || '',
            text: res.plainText || payload.text
          };
        }
      } catch {}
    }
  }
  try {
    const resp = await fetch('http://127.0.0.1:47832/api/open', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    return { ok: resp.ok };
  } catch {
    return { ok: false, error: 'desktop-offline' };
  }
}

chrome.runtime.onInstalled.addListener(() => {
  chrome.contextMenus.removeAll(() => {
    chrome.contextMenus.create({
      id: 'rr-toggle-page',
      title: '开启 / 关闭 Rhythmic Reading',
      contexts: ['page', 'selection']
    });
    chrome.contextMenus.create({
      id: 'rr-desktop',
      title: '在 Rhythmic Reading 中打开',
      contexts: ['page', 'selection']
    });
  });
});

chrome.contextMenus.onClicked.addListener(async (info, tab) => {
  if (!tab || !tab.id) return;
  if (info.menuItemId === 'rr-toggle-page') {
    toggleTab(tab).catch(() => {});
  } else if (info.menuItemId === 'rr-desktop') {
    sendTabToDesktop(tab, info.selectionText || '').catch(() => {});
  }
});

chrome.commands.onCommand.addListener(async (command) => {
  if (command !== 'toggle-page') return;
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  if (tab) toggleTab(tab).catch(() => {});
});

chrome.tabs.onUpdated.addListener(async (tabId, changeInfo, tab) => {
  if (changeInfo.status !== 'complete' || !tab || !isScriptableURL(tab.url)) return;
  try {
    const host = new URL(tab.url).hostname;
    const settings = await getSettings();
    if (settings.autoHosts && settings.autoHosts[host]) {
      await applyTab(tabId, settings);
    }
  } catch {}
});

chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  if (!msg || !msg.type) return;
  if (msg.type === 'RR_OPEN_IN_APP') {
    chrome.tabs.query({ active: true, currentWindow: true }).then(async ([tab]) => {
      const res = await sendTabToDesktop(tab, '');
      sendResponse(res);
    }).catch(() => sendResponse({ ok: false }));
    return true;
  }
  if (msg.type === 'RR_UPDATE_BADGE' && typeof msg.tabId === 'number') {
    setBadge(msg.tabId, Boolean(msg.active)).then(() => sendResponse({ ok: true }));
    return true;
  }
});
