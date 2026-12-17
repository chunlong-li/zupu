// 预加载脚本
//
// 1. 给网页暴露 window.zupuClient（桌面端能力）
// 2. 把同步桥接脚本注入页面主世界（bridge.js），并在页面 ↔ 主进程之间转发消息

const { contextBridge, ipcRenderer, webFrame } = require('electron');
const fs = require('fs');
const path = require('path');

const versionArg = process.argv.find((a) => a.startsWith('--zupu-client-version='));
const version = versionArg ? versionArg.split('=')[1] : '';

// 页面启动前先把登录态写进 localStorage（不覆盖网页自己登录得到的 token）
try {
  const saved = ipcRenderer.sendSync('auth:token');
  if (saved && saved.token && localStorage.getItem('token') !== saved.token) {
    localStorage.setItem('token', saved.token);
    if (saved.user) localStorage.setItem('user', JSON.stringify(saved.user));
  }
} catch (e) { /* 早期 IPC 失败时忽略 */ }

contextBridge.exposeInMainWorld('zupuClient', {
  isDesktop: true,
  platform: process.platform,
  version,

  getConfig: () => ipcRenderer.invoke('config:get'),
  saveConfig: (cfg) => ipcRenderer.invoke('config:save', cfg),
  connect: (url) => ipcRenderer.invoke('app:connect', url),
  testConnection: (url) => ipcRenderer.invoke('app:test', url),
  checkUpdate: () => ipcRenderer.invoke('update:check'),
  openExternal: (url) => ipcRenderer.invoke('shell:open', url),
  reload: () => ipcRenderer.invoke('app:reload'),
  quit: () => ipcRenderer.invoke('app:quit'),

  // 客户端设置
  getSettingsInfo: () => ipcRenderer.invoke('settings:info'),
  copyText: (t) => ipcRenderer.invoke('settings:copyText', t),
  setFeeds: (f) => ipcRenderer.invoke('settings:setFeeds', f),
  setKbUrl: (u) => ipcRenderer.invoke('server:setKbUrl', u),
  pickServerDir: () => ipcRenderer.invoke('settings:pickServerDir'),
  getCacheSize: () => ipcRenderer.invoke('settings:cacheSize'),
  setCloseAction: (a) => ipcRenderer.invoke('settings:setCloseAction', a),
  setCloseAsk: (o) => ipcRenderer.invoke('settings:setCloseAsk', o),
  downloadUpdate: (u) => ipcRenderer.invoke('settings:downloadUpdate', u),
  startUpdate: (u, zip, sha) => ipcRenderer.invoke('update:start', u, zip, sha),
  setUpdateChannel: (ch) => ipcRenderer.invoke('update:set-channel', ch),
  setServerAutostart: (o) => ipcRenderer.invoke('settings:setServerAutostart', o),
  stopServer: () => ipcRenderer.invoke('server:stop'),
  getServerStatus: () => ipcRenderer.invoke('settings:serverStatus'),
  openPath: (kind) => ipcRenderer.invoke('settings:openPath', kind),
  clearCache: () => ipcRenderer.invoke('settings:clearCache'),
  setAutostart: (on) => ipcRenderer.invoke('settings:setAutostart', on),
  setCloseToTray: (on) => ipcRenderer.invoke('settings:setCloseToTray', on),
  showLogin: () => ipcRenderer.invoke('settings:showLogin'),
  logout: () => ipcRenderer.invoke('auth:logout'),

  // 本地服务端（登录前也可用）
  serverStatus: () => ipcRenderer.invoke('server:status'),
  installServer: () => ipcRenderer.invoke('server:install'),
  startServer: () => ipcRenderer.invoke('server:start'),
  openServerDir: () => ipcRenderer.invoke('server:open'),
  onServerProgress: (cb) => {
    if (typeof cb !== 'function') return () => {};
    const handler = (_e, p) => cb(p);
    ipcRenderer.on('server:progress', handler);
    return () => ipcRenderer.removeListener('server:progress', handler);
  },

  // 局域网同步
  openSettings: () => ipcRenderer.send('settings:open'),
  onAuthLost: (cb) => {
    if (typeof cb !== 'function') return () => {};
    const handler = () => cb();
    ipcRenderer.on('auth:lost', handler);
    return () => ipcRenderer.removeListener('auth:lost', handler);
  },
  openHome: () => ipcRenderer.invoke('about:open-home'),
  getAboutInfo: () => ipcRenderer.invoke('about:info'),
  winControl: (action) => ipcRenderer.send('win:control', action),
  popupMenu: () => ipcRenderer.send('win:popup-menu'),
  onWinState: (cb) => {
    if (typeof cb !== 'function') return () => {};
    const handler = (_e, s) => cb(s);
    ipcRenderer.on('win:state', handler);
    return () => ipcRenderer.removeListener('win:state', handler);
  },
  getRemote: () => ipcRenderer.invoke('remote:get'),
  setRemote: (enabled) => ipcRenderer.invoke('remote:set', enabled),

  onBootStatus: (cb) => {
    if (typeof cb !== 'function') return () => {};
    const handler = (_e, payload) => cb(payload);
    ipcRenderer.on('boot:status', handler);
    return () => ipcRenderer.removeListener('boot:status', handler);
  }
});

// ── 注入同步桥接到页面主世界 ──

function injectBridge() {
  try {
    const src = fs.readFileSync(path.join(__dirname, 'bridge.js'), 'utf8');
    // 带 zupu-remote 参数说明这个窗口是'控制端'，不是被控端
    const asHost = !/[?&]zupu-remote=/.test(location.search || '');
    webFrame.executeJavaScript('window.__ZUPU_HOST__ = ' + (asHost ? 'true' : 'false') + ';\n' + src).catch(() => {});

    // 原生顶部栏：只注入到网页（http/https），登录页/设置页这些本地页面不注入
    if (asHost && /^https?:/i.test(location.protocol)) {
      try {
        const barSrc = fs.readFileSync(path.join(__dirname, 'native-bar.js'), 'utf8');
        webFrame.executeJavaScript(barSrc).catch(() => {});
      } catch (e) { console.error('注入 native-bar 失败', e.message); }
    }
  } catch (e) {
    console.error('注入 bridge.js 失败', e.message);
  }
}

if (document.readyState === 'loading') {
  window.addEventListener('DOMContentLoaded', injectBridge);
} else {
  injectBridge();
}

// ── 页面 → 主进程 ──

window.addEventListener('message', (ev) => {
  const d = ev && ev.data;
  if (!d || d.__zupuSync !== 1) return;
  if (d.kind === 'ready') ipcRenderer.send('remote:ready', d.path);
  else if (d.kind === 'action') ipcRenderer.send('remote:action', d.action);
  else if (d.kind === 'auth-lost') ipcRenderer.send('auth:lost');
  else if (d.kind === 'auth-changed') ipcRenderer.send('auth:web-changed', { token: d.token, user: d.user });
});

// ── 主进程 → 页面 ──

ipcRenderer.on('remote:apply', (_e, action) => {
  window.postMessage({ __zupuSync: 1, kind: 'apply', action }, '*');
});

ipcRenderer.on('remote:auth', (_e, auth) => {
  window.postMessage({ __zupuSync: 1, kind: 'auth', auth }, '*');
});

ipcRenderer.on('remote:config', (_e, cfg) => {
  window.postMessage(Object.assign({ __zupuSync: 1, kind: 'config' }, cfg), '*');
});
