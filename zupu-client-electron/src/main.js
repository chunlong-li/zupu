// 族谱客户端 · Electron 外壳
//
// 设计目标（对应「方案 3」）：
//   - 界面直接用服务器上的网页应用，不重写侧栏/顶栏
//   - 外壳只负责：窗口、服务器连接、开机自启、托盘、更新检查
//   - Windows / Linux 同一套代码
//
// 命令行：
//   --autostart-launch  开机自启时由系统调用（会等服务器就绪再显示窗口）
//   --server <url>      临时指定服务器地址

const { app, BrowserWindow, Tray, Menu, ipcMain, shell, dialog, nativeImage, session, safeStorage } = require('electron');
const path = require('path');
const fs = require('fs');
const http = require('http');
const https = require('https');
const { execFile, spawn } = require('child_process');
const { RemoteHost } = require('./remote-host');

// Electron 版有独立的更新通道：旧的 Client/latest.json 属于 WinForms 版，包结构不同，不能混用
const DEFAULT_CLIENT_FEED = 'https://zupu-update.lijiacore.com:4440/Client/electron/latest.json';
const DEFAULT_SERVER_FEED = 'https://zupu-update.lijiacore.com:4440/packages.json';
/** 测试版清单（点版本号 5 次后才会用到） */
function clientBetaFeed() {
  try {
    const u = new URL(clientFeed());
    u.pathname = u.pathname.replace(/[^/]*$/, 'beta.json');
    return u.toString();
  } catch (e) {
    return clientFeed();
  }
}

/** 当前更新通道：stable（默认）/ beta */
function updateFeed() {
  return cfg.updateChannel === 'beta' ? clientBetaFeed() : clientFeed();
}

function clientFeed() {
  if (cfg.clientFeed) return cfg.clientFeed;
  if (process.platform === 'linux') {
    // Linux 单独一条通道：.../Client/electron/linux/latest.json
    return DEFAULT_CLIENT_FEED.replace(/\/latest\.json$/, '/linux/latest.json');
  }
  return DEFAULT_CLIENT_FEED;
}
function serverFeedUrl() { return cfg.serverFeed || DEFAULT_SERVER_FEED; }

/** 服务端（familytree）在线更新用的清单：latest.json（与客户端用的 packages.json 不同） */
function serverUpdateFeedUrl() {
  const feed = serverFeedUrl();
  try {
    const u = new URL(feed);
    u.pathname = u.pathname.replace(/[^/]*$/, 'latest.json');
    return u.toString();
  } catch (e) { return feed; }
}
const DEFAULT_SERVER = 'http://127.0.0.1:8080';

const BUILD_VERSION = require('../package.json').zupuBuild || app.getVersion();
const isDev = process.argv.includes('--dev');
const isAutostart = process.argv.includes('--autostart-launch');
// 开机自启时服务端可能还在启动，等久一点；手动打开则很快给出设置页
const BOOT_WAIT_MS = isAutostart ? 90000 : 15000;

// 便携模式：把配置/缓存放到指定目录（绿色版、测试、受限环境都用得上）
if (process.env.ZUPU_USER_DATA) {
  try {
    const dir = path.resolve(process.env.ZUPU_USER_DATA);
    fs.mkdirSync(dir, { recursive: true });
    app.setPath('userData', dir);
    app.setPath('sessionData', dir);
  } catch (e) {
    console.warn('设置便携目录失败，用默认值', e.message);
  }
}

let win = null;
let tray = null;
let loginWin = null;
let settingsWin = null;
let updateWin = null;
const remote = new RemoteHost();
let cfg = {};
let quitting = false;

// ───────────────────────── 配置 ─────────────────────────

function configFile() {
  return path.join(app.getPath('userData'), 'config.json');
}

function loadConfig() {
  try {
    // 去掉可能的 BOM（Windows 记事本/PowerShell 写出的文件常带）
    const raw = fs.readFileSync(configFile(), 'utf8').replace(/^\uFEFF/, '');
    return JSON.parse(raw);
  } catch (e) {
    try { console.error('读取配置失败:', e.message); } catch { }
    return {};
  }
}

function saveConfig(next) {
  cfg = { ...cfg, ...next };
  try {
    fs.mkdirSync(path.dirname(configFile()), { recursive: true });
    fs.writeFileSync(configFile(), JSON.stringify(cfg, null, 2), 'utf8');
  } catch (e) {
    console.error('保存配置失败', e);
  }
  return cfg;
}

function serverUrl() {
  const argIdx = process.argv.indexOf('--server');
  if (argIdx > 0 && process.argv[argIdx + 1]) return normalizeUrl(process.argv[argIdx + 1]);
  return normalizeUrl(cfg.serverUrl || DEFAULT_SERVER);
}

function normalizeUrl(u) {
  let s = String(u || '').trim();
  if (!s) s = DEFAULT_SERVER;
  if (!/^https?:\/\//i.test(s)) s = 'http://' + s;
  return s.replace(/\/+$/, '');
}

// ───────────────────── 开机自启 ─────────────────────

function autostartFile() {
  return path.join(app.getPath('home'), '.config', 'autostart', 'zupu-client.desktop');
}

function isAutostartOn() {
  try {
    if (process.platform === 'linux') return fs.existsSync(autostartFile());
    if (process.platform === 'win32') {
      const { execSync } = require('child_process');
      const out = execSync(
        'reg query "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run" /v ZupuClient',
        { stdio: 'pipe' }
      ).toString();
      return out.includes('ZupuClient');
    }
  } catch { /* 没查到就是没开 */ }
  return false;
}

function setAutostart(on) {
  const exe = process.execPath;
  if (process.platform === 'linux') {
    const file = autostartFile();
    try {
      if (!on) {
        fs.unlinkSync(file);
        return true;
      }
      fs.mkdirSync(path.dirname(file), { recursive: true });
      // 用 %k 表示 desktop 文件所在位置；这里直接写绝对路径更稳
      fs.writeFileSync(file, [
        '[Desktop Entry]',
        'Type=Application',
        'Name=族谱客户端',
        'Comment=族谱系统桌面客户端',
        `Exec=${exe} --autostart-launch`,
        'Terminal=false',
        'X-GNOME-Autostart-enabled=true',
        ''
      ].join('\n'), 'utf8');
      return true;
    } catch (e) {
      console.error('设置自启失败', e);
      return false;
    }
  }

  if (process.platform === 'win32') {
    const args = on
      ? ['add', 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run', '/v', 'ZupuClient',
         '/t', 'REG_SZ', '/d', `"${exe}" --autostart-launch`, '/f']
      : ['delete', 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run', '/v', 'ZupuClient', '/f'];
    execFile('reg', args, () => {});
    return true;
  }
  return false;
}

// ───────────────────── 服务器探测 ─────────────────────

function probeHttp(url, timeoutMs = 3000) {
  return new Promise((resolve) => {
    const client = url.startsWith('https') ? https : http;
    const req = client.get(url, { timeout: timeoutMs, rejectUnauthorized: false }, (res) => {
      res.resume();
      resolve(res.statusCode < 500);
    });
    req.on('timeout', () => { req.destroy(); resolve(false); });
    req.on('error', () => resolve(false));
  });
}

async function waitForServer(base, onProgress) {
  const started = Date.now();
  let attempt = 0;
  while (Date.now() - started < BOOT_WAIT_MS) {
    attempt++;
    if (await probeHttp(base + '/health')) return true;
    if (await probeHttp(base + '/')) return true;
    if (onProgress) onProgress(attempt, Math.round((Date.now() - started) / 1000));
    await new Promise((r) => setTimeout(r, 1500));
  }
  return false;
}

// ───────────────────── 更新检查 ─────────────────────

function fetchJson(url) {
  return new Promise((resolve, reject) => {
    const client = url.startsWith('https') ? https : http;
    const req = client.get(url, { timeout: 15000, rejectUnauthorized: false }, (res) => {
      if (res.statusCode !== 200) { res.resume(); return reject(new Error('HTTP ' + res.statusCode)); }
      let body = '';
      res.setEncoding('utf8');
      res.on('data', (c) => (body += c));
      res.on('end', () => {
        try { resolve(JSON.parse(body)); } catch (e) { reject(e); }
      });
    });
    req.on('timeout', () => { req.destroy(); reject(new Error('超时')); });
    req.on('error', reject);
  });
}

/** 版本号比较：1.2.0.1113.6 这类点分数字，逐段比较 */
function compareVersion(a, b) {
  const pa = String(a || '').split('.').map((n) => parseInt(n, 10) || 0);
  const pb = String(b || '').split('.').map((n) => parseInt(n, 10) || 0);
  const len = Math.max(pa.length, pb.length);
  for (let i = 0; i < len; i++) {
    const x = pa[i] || 0;
    const y = pb[i] || 0;
    if (x !== y) return x > y ? 1 : -1;
  }
  return 0;
}

async function checkUpdate() {
  try {
    const feed = updateFeed();
    const m = await fetchJson(feed);
    const zip = m.zip || null;
    const latest = m.version || '';
    const url = m.url ? new URL(m.url, feed).toString() : '';
    return {
      ok: true,
      current: BUILD_VERSION,
      latest,
      hasUpdate: compareVersion(latest, BUILD_VERSION) > 0,
      url,
      size: m.size || 0,
      releaseAt: m.releaseAt || '',
      zipUrl: zip && zip.url ? new URL(zip.url, feed).toString() : '',
      zipSha: (zip && zip.sha256) || '',
      zipSize: (zip && zip.size) || 0
    };
  } catch (e) {
    return { ok: false, error: String(e.message || e) };
  }
}

// ───────────────────── 窗口 ─────────────────────

function createWindow(htmlFile) {
  const iconPath = path.join(__dirname, '..', 'assets', 'icon.png');
  win = new BrowserWindow({
    width: cfg.winW || 1280,
    height: cfg.winH || 820,
    minWidth: 900,
    minHeight: 600,
    show: false,
    backgroundColor: '#F4F5F7',
    autoHideMenuBar: true,   // 不要菜单栏那一行（Alt 可临时唤出，快捷键仍可用）
    icon: fs.existsSync(iconPath) ? nativeImage.createFromPath(iconPath) : undefined,
    title: '族谱客户端',
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      sandbox: false,
      nodeIntegration: false,
      spellcheck: false,
      additionalArguments: [`--zupu-client-version=${BUILD_VERSION}`]
    }
  });

  if (htmlFile) {
    win.loadFile(path.join(__dirname, htmlFile));
  }

  // 明确隐藏菜单栏（Alt 仍可临时唤出，F5 / Ctrl+, 等快捷键保留）
  win.setMenuBarVisibility(false);
  win.setAutoHideMenuBar(true);

  win.once('ready-to-show', () => { if (!isAutostart) win.show(); });

  // 桌面客户端固定显示应用名，不跟随网页 <title> 变化
  win.on('page-title-updated', (e) => e.preventDefault());

  // 外链走系统浏览器，别在客户端里开新窗口
  win.webContents.setWindowOpenHandler(({ url }) => {
    shell.openExternal(url);
    return { action: 'deny' };
  });
  // 允许窗口内跳转（控制端会从自己的服务器切到被控端的服务器）；
  // 只有非 http(s) 协议（mailto: 等）才交给系统处理，避免误拦页面导航
  win.webContents.on('will-navigate', (e, url) => {
    if (!/^https?:/i.test(url) && !url.startsWith('file://')) {
      e.preventDefault();
      shell.openExternal(url);
    }
  });

  // 记住窗口大小
  win.on('resize', () => {
    if (!win || win.isDestroyed()) return;
    const [w, h] = win.getSize();
    saveConfig({ winW: w, winH: h });
  });

  // 关闭 → 按设置决定最小化到托盘还是退出
  win.on('close', (e) => {
    if (quitting) return;
    const action = cfg.closeAction || (cfg.closeToTray === false ? 'quit' : 'tray');
    if (action === 'quit') return;   // 直接退出
    e.preventDefault();
    win.hide();
  });

  win.on('maximize', () => { if (win && !win.isDestroyed()) win.webContents.send('win:state', { maximized: true }); });
  win.on('unmaximize', () => { if (win && !win.isDestroyed()) win.webContents.send('win:state', { maximized: false }); });

  win.on('closed', () => { win = null; });
}

async function openApp() {
  const base = serverUrl();
  createWindow('loading.html');
  win.once('ready-to-show', () => win.show());
  if (!isAutostart) win.show();

  win.webContents.once('did-finish-load', () => {
    win.webContents.send('boot:status', { text: `正在连接 ${base} …` });
  });

  const ok = await waitForServer(base, (n, sec) => {
    if (win && !win.isDestroyed()) {
      win.webContents.send('boot:status', { text: `正在连接 ${base} …（${sec}s）`, attempt: n });
    }
  });

  if (!ok) {
    // 连不上 → 显示连接设置页
    win.loadFile(path.join(__dirname, 'setup.html'));
    win.once('ready-to-show', () => win.show());
    return;
  }

  win.loadURL(base);
}

// ───────────────────── 托盘 ─────────────────────

function createTray() {
  const iconPath = path.join(__dirname, '..', 'assets', 'icon.png');
  if (!fs.existsSync(iconPath)) return;
  try {
    tray = new Tray(nativeImage.createFromPath(iconPath).resize({ width: 22, height: 22 }));
  } catch (e) {
    console.warn('托盘创建失败（无桌面环境时正常）', e.message);
    return;
  }
  const menu = Menu.buildFromTemplate([
    { label: '打开族谱客户端', click: showWindow },
    { label: '客户端设置…', click: () => openSettings() },
    { label: '连接设置…', click: () => { if (win) { win.show(); win.loadFile(path.join(__dirname, 'setup.html')); } } },
    { type: 'separator' },
    {
      label: '允许被控（局域网同步）',
      type: 'checkbox',
      checked: remote.running,
      click: async (item) => {
        const r = await setRemoteEnabled(item.checked);
        item.checked = r.enabled;
        if (!r.ok) {
          dialog.showMessageBox(win || undefined, {
            type: 'error', title: '局域网同步', message: '开启失败', detail: r.error, buttons: ['好']
          });
        }
      }
    },
    { label: `版本 ${BUILD_VERSION}`, enabled: false },
    { label: '切换账号…', click: () => openLogin() },
    { label: '检查更新…', click: showUpdateDialog },
    { type: 'separator' },
    { label: '退出', click: () => { quitting = true; app.quit(); } }
  ]);
  tray.setToolTip('族谱客户端');
  tray.setContextMenu(menu);
  tray.on('click', showWindow);
}

function showWindow() {
  if (!win || win.isDestroyed()) {
    openApp();
    return;
  }
  win.show();
  win.focus();
}

async function showUpdateDialog() {
  const r = await checkUpdate();
  const parent = win && !win.isDestroyed() ? win : undefined;
  if (!r.ok) {
    dialog.showMessageBox(parent, {
      type: 'error', title: '检查更新', message: '检查更新失败', detail: r.error, buttons: ['好']
    });
    return;
  }
  if (!r.hasUpdate) {
    dialog.showMessageBox(parent, {
      type: 'info', title: '检查更新',
      message: '已经是最新版本',
      detail: `当前 ${r.current}\n最新 ${r.latest}`, buttons: ['好']
    });
    return;
  }
  const sizeMb = r.size ? `（${(r.size / 1048576).toFixed(1)} MB）` : '';
  const { response } = await dialog.showMessageBox(parent, {
    type: 'info', title: '发现新版本',
    message: `发现新版本 ${r.latest}`,
    detail: `当前版本 ${r.current}${sizeMb}\n\n点「下载并安装」，完成后会自动打开安装程序。`,
    buttons: ['下载并安装', '以后再说'], defaultId: 0, cancelId: 1
  });
  if (response === 0) startUpdate(r.url, r.zipUrl, r.zipSha);
}

// ───────────────────── 登录 ─────────────────────

function postJson(url, body) {
  return new Promise((resolve, reject) => {
    const isHttps = url.startsWith('https');
    const client = isHttps ? https : http;
    const data = Buffer.from(JSON.stringify(body || {}));
    const u = new URL(url);
    const req = client.request({
      hostname: u.hostname,
      port: u.port || (isHttps ? 443 : 80),
      path: u.pathname + u.search,
      method: 'POST',
      timeout: 15000,
      rejectUnauthorized: false,
      headers: { 'Content-Type': 'application/json', 'Content-Length': data.length }
    }, (res) => {
      let text = '';
      res.setEncoding('utf8');
      res.on('data', (c) => (text += c));
      res.on('end', () => {
        let json = null;
        try { json = JSON.parse(text); } catch { /* 非 JSON */ }
        resolve({ status: res.statusCode, body: json, text });
      });
    });
    req.on('timeout', () => { req.destroy(); reject(new Error('请求超时')); });
    req.on('error', reject);
    req.write(data);
    req.end();
  });
}

/** 用 token 问服务器"我是谁"，判断登录态是否还有效 */
/** 返回 /api/auth/check 的 HTTP 状态码；网络错误返回 0（不要当成掉线） */
function tokenStatus(base, token) {
  return new Promise((resolve) => {
    try {
      const isHttps = base.startsWith('https');
      const client = isHttps ? https : http;
      const u = new URL(base + '/api/auth/check');
      const req = client.request({
        hostname: u.hostname,
        port: u.port || (isHttps ? 443 : 80),
        path: u.pathname + u.search,
        method: 'GET',
        timeout: 8000,
        rejectUnauthorized: false,
        headers: { Authorization: 'Bearer ' + token }
      }, (res) => { res.resume(); resolve(res.statusCode || 0); });
      req.on('timeout', () => { req.destroy(); resolve(0); });
      req.on('error', () => resolve(0));
      req.end();
    } catch (e) { resolve(0); }
  });
}

function validateToken(base, token) {
  return new Promise((resolve) => {
    try {
      const isHttps = base.startsWith('https');
      const client = isHttps ? https : http;
      const u = new URL(base + '/api/auth/check');
      const req = client.request({
        hostname: u.hostname,
        port: u.port || (isHttps ? 443 : 80),
        path: u.pathname + u.search,
        method: 'GET',
        timeout: 8000,
        rejectUnauthorized: false,
        headers: { Authorization: 'Bearer ' + token }
      }, (res) => {
        res.resume();
        resolve(res.statusCode === 200);
      });
      req.on('timeout', () => { req.destroy(); resolve(false); });
      req.on('error', () => resolve(false));
      req.end();
    } catch { resolve(false); }
  });
}

function openLogin() {
  if (loginWin && !loginWin.isDestroyed()) {
    loginWin.show();
    loginWin.focus();
    return;
  }
  const iconPath = path.join(__dirname, '..', 'assets', 'icon.png');
  loginWin = new BrowserWindow({
    width: 460,
    height: 560,
    resizable: false,
    maximizable: false,
    fullscreenable: false,
    show: false,
    backgroundColor: '#F4F5F7',
    title: '登录 · 族谱客户端',
    parent: undefined,
    icon: fs.existsSync(iconPath) ? nativeImage.createFromPath(iconPath) : undefined,
    webPreferences: {
      preload: path.join(__dirname, 'preload-login.js'),
      contextIsolation: true,
      sandbox: false,
      nodeIntegration: false,
      spellcheck: false,
      additionalArguments: ['--zupu-client-version=' + BUILD_VERSION]
    }
  });
  loginWin.setMenuBarVisibility(false);
  loginWin.loadFile(path.join(__dirname, 'login.html'));
  loginWin.once('ready-to-show', () => loginWin.show());
  loginWin.on('closed', () => { loginWin = null; });
}

/**
 * 登录状态变化后，把最新 token/user 同步给被控服务。
 * 之前只在启动时读一次 cfg.token，用户之后登录的 token 永远进不来 →
 * 手机拿不到电脑身份、只能自己登录，一登录就把电脑的会话挤下线。
 */
if (typeof theDiscovery === 'undefined') var theDiscovery = null;   // 占位，避免重复声明
const { Discovery } = require('./discovery');
const discovery = new Discovery();
let pcServer = null;

/** 电脑作为服务器：监听端口，把手机请求代理到电脑所连的服务端，并注入电脑的 token */
/** 找出占用 TCP 端口的进程（只认我们自己：ZupuClient / electron） */
function portOwnerPid(port) {
  return new Promise((resolve) => {
    try {
      if (process.platform === 'win32') {
        const { execFile } = require('child_process');
        execFile('netstat', ['-ano', '-p', 'tcp'], { windowsHide: true }, (err, stdout) => {
          if (err || !stdout) return resolve(0);
          for (const line of stdout.split(/\r?\n/)) {
            if (!new RegExp(':' + port + '\\s').test(line)) continue;
            if (!/LISTENING/i.test(line)) continue;
            const m = line.trim().match(/(\d+)\s*$/);
            if (m && m[1] !== '0') return resolve(Number(m[1]));
          }
          resolve(0);
        });
        return;
      }
      const { execFile } = require('child_process');
      execFile('sh', ['-c', 'lsof -ti:' + port + ' 2>/dev/null || fuser ' + port + ' 2>/dev/null'], { windowsHide: true }, (err, stdout) => {
        const pid = String(stdout || '').trim().split(/\s+/).find((x) => /^\d+$/.test(x));
        resolve(pid ? Number(pid) : 0);
      });
    } catch (e) {
      resolve(0);
    }
  });
}

function processName(pid) {
  return new Promise((resolve) => {
    try {
      const { execFile } = require('child_process');
      if (process.platform === 'win32') {
        execFile('tasklist', ['/FI', 'PID eq ' + pid, '/FO', 'CSV', '/NH'], { windowsHide: true }, (err, stdout) => {
          const line = String(stdout || '').trim().split(/\r?\n/)[0] || '';
          const m = line.match(/^"([^"]+)"/);
          resolve(m ? m[1].toLowerCase() : '');
        });
        return;
      }
      execFile('sh', ['-c', 'ps -p ' + pid + ' -o comm= 2>/dev/null'], { windowsHide: true }, (err, stdout) => {
        resolve(String(stdout || '').trim().toLowerCase());
      });
    } catch (e) {
      resolve('');
    }
  });
}

/** 清掉占用端口的旧客户端（只清理 ZupuClient / electron，别的进程不碰） */
async function freePort(port) {
  const pid = await portOwnerPid(port);
  if (!pid || pid === process.pid) return { freed: false, reason: 'no-owner' };
  const name = await processName(pid);
  const mine = /^zupuclient/.test(name) || /^electron/.test(name);
  if (!mine) return { freed: false, reason: 'other-process:' + (name || pid) };
  try {
    if (process.platform === 'win32') {
      require('child_process').execFileSync('taskkill', ['/PID', String(pid), '/T', '/F'], { stdio: 'ignore' });
    } else {
      process.kill(pid, 'SIGKILL');
    }
    console.log('[pc-server] 已结束占用 ' + port + ' 的旧进程 ' + name + '(' + pid + ')');
    await new Promise((r) => setTimeout(r, 800));
    return { freed: true, pid, name };
  } catch (e) {
    return { freed: false, reason: e.message };
  }
}

function startPcServer(preferredPort) {
  const { createPcProxy } = require('./pc-proxy');

  function listenOne(port) {
    return new Promise((resolve, reject) => {
      const s = createPcProxy({
        getTarget: () => cfg.serverUrl || serverUrl(),
        getToken: () => cfg.token || '',
        getUser: () => cfg.user || null,
        onWrite: () => {
          // 手机改了数据 → 让电脑页面跟着刷新
          if (win && !win.isDestroyed()) {
            try { win.webContents.send('remote:apply', { type: 'refresh', path: '/' }); } catch (e) {}
          }
        },
        log: (m) => console.log('[pc-server] ' + m)
      });
      const onErr = (e) => { s.removeListener('listening', onOk); reject(e); };
      const onOk = () => { s.removeListener('error', onErr); resolve(s); };
      s.once('error', onErr);
      s.once('listening', onOk);
      s.listen(port, '0.0.0.0');
    });
  }

  return new Promise(async (resolve, reject) => {
    if (pcServer) { resolve({ server: pcServer, port: listeningPort }); return; }
    // 先清掉占用端口的旧客户端，再重新绑定；实在清不掉才顺延
    let cleaned = false;
    for (let p = preferredPort; p < preferredPort + 12; p++) {
      try {
        const s = await listenOne(p);
        pcServer = s;
        listeningPort = p;
        console.log('[pc-server] 0.0.0.0:' + p + ' → ' + (cfg.serverUrl || serverUrl()) +
          (p !== preferredPort ? '（' + preferredPort + ' 被占用，已顺延）' : ''));
        resolve({ server: s, port: p });
        return;
      } catch (e) {
        if (e && e.code === 'EADDRINUSE') {
          if (!cleaned) {
            cleaned = true;
            const r = await freePort(p);
            if (r.freed) { p--; continue; }           // 腾出端口了，原端口重试
            if (r.reason && r.reason.startsWith('other-process')) {
              console.warn('[pc-server] 端口 ' + p + ' 被其他程序占用（' + r.reason + '），改用下一个端口');
            }
          }
          continue;
        }
        console.warn('[pc-server] 监听失败', e.message);
        reject(e);
        return;
      }
    }
    reject(new Error('端口 ' + preferredPort + ' 起的 12 个端口都被占用'));
  });
}

let listeningPort = 0;

function stopPcServer() {
  if (!pcServer) return;
  try { pcServer.close(); } catch (e) {}
  pcServer = null;
}

/** 手机应该打开的地址（电脑自己） */
function selfServerUrl(port) {
  return 'http://' + (localAddresses()[0] || '127.0.0.1') + ':' + port;
}

function refreshRemoteAuth() {
  try {
    remote.token = cfg.token || '';
    remote.user = cfg.user || null;
    remote.serverUrl = publicServerUrl();
    if (!remote.running || !remote.token) return;
    for (const ws of (remote.clients || [])) {
      try {
        if (!ws.hasOwnAuth) {
          ws.send(JSON.stringify({ type: 'auth-host', token: remote.token, user: remote.user }));
        }
      } catch (e) {}
    }
  } catch (e) {}
}

function finishLogin() {
  refreshRemoteAuth();
  rebuildMenuFromServer();
  if (loginWin && !loginWin.isDestroyed()) loginWin.close();
  if (win && !win.isDestroyed()) {
    win.loadURL(serverUrl());
    win.show();
  } else {
    openApp();
  }
}

// ───────────────────── 原生菜单 ─────────────────────

// ── 左侧菜单文件契约：GET /api/menu，menu==null 时用下面这份内置默认 ──
const DEFAULT_MENU = require('./default-menu.json');   // 与 frontend/public/menu.json 同源

/** 拉取服务端的菜单文件；失败返回 null（调用方回落默认） */
async function fetchServerMenu() {
  try {
    const base = serverUrl();
    if (!base) return null;
    const r = await fetchJson(base + '/api/menu');
    const body = r && r.body ? r.body : r;
    const menu = body && body.menu;
    if (!menu || !Array.isArray(menu.sections)) {
      console.log('[menu] 服务端未提供菜单文件（from=' + ((body && body.from) || '?') + '），使用内置默认');
      return null;
    }
    console.log('[menu] 来自文件 ' + (body.path || '') + '（' + menu.sections.length + ' 个分组）');
    return menu;
  } catch (e) {
    console.log('[menu] 读取失败，使用内置默认：' + e.message);
    return null;
  }
}

/** 权限过滤：any / login / chief；accounts、knowledge 登录后可见（越权由后端接口拦） */
function menuAllowed(perm) {
  const p = String(perm || 'any').toLowerCase();
  if (p === 'any') return true;
  const logged = !!(cfg.token && cfg.user);
  if (p === 'login') return logged;
  if (p === 'chief') {
    const role = String((cfg.user && (cfg.user.role || cfg.user.role_display)) || '');
    return logged && /管理员|理事长|族长|超级/.test(role);
  }
  if (p === 'accounts' || p === 'knowledge') return logged;
  return true;   // 未知 perm 按 any 处理
}

/** 跳到某个路由 */
function goRoute(route) {
  if (!route || !win || win.isDestroyed()) return;
  try {
    win.loadURL(new URL(String(route), serverUrl()).toString());
  } catch (e) {}
}

/** 菜单对象 → Electron 菜单模板 */
function menuTemplateFrom(sections) {
  const out = [];
  for (const sec of sections || []) {
    if (!sec || !sec.title) continue;
    if (Array.isArray(sec.items) && sec.items.length) {
      const items = sec.items.filter((it) => it && it.route && menuAllowed(it.perm || sec.perm));
      if (!items.length) continue;                     // 子项全被过滤 → 整组不显示
      out.push({
        label: sec.title,
        submenu: items.map((it) => ({ label: it.title || it.route, click: () => goRoute(it.route) }))
      });
    } else if (sec.route && menuAllowed(sec.perm)) {
      out.push({ label: sec.title, click: () => goRoute(sec.route) });
    }
    // 单条菜单缺 route → 忽略
  }
  return out;
}

/** 用菜单文件重建应用菜单（失败回落默认） */
async function rebuildMenuFromServer() {
  let menu = await fetchServerMenu();
  if (!menu) menu = DEFAULT_MENU;
  try { buildAppMenu(menu); } catch (e) { console.warn('[menu] 构建失败', e.message); }
}

function buildAppMenu(menu) {
  const menuItems = menuTemplateFrom((menu && menu.sections) || DEFAULT_MENU.sections);
  const template = [
    ...(menuItems.length ? [{ label: '菜单', submenu: menuItems }, { type: 'separator' }] : []),
    {
      label: '文件',
      submenu: [
        { label: '切换账号…', accelerator: 'CmdOrCtrl+Shift+A', click: () => openLogin() },
        { type: 'separator' },
        { label: '客户端设置…', accelerator: 'CmdOrCtrl+,', click: () => openSettings() },
        {
          label: '连接设置…',
          click: () => {
            if (!win || win.isDestroyed()) return;
            win.show();
            win.loadFile(path.join(__dirname, 'setup.html'));
          }
        },
        { type: 'separator' },
        { label: '退出', accelerator: 'Alt+F4', click: () => { quitting = true; app.quit(); } }
      ]
    },
    {
      label: '编辑',
      submenu: [
        { role: 'undo', label: '撤销' },
        { role: 'redo', label: '重做' },
        { type: 'separator' },
        { role: 'cut', label: '剪切' },
        { role: 'copy', label: '复制' },
        { role: 'paste', label: '粘贴' },
        { role: 'selectAll', label: '全选' }
      ]
    },
    {
      label: '视图',
      submenu: [
        {
          label: '刷新',
          accelerator: 'F5',
          click: () => { if (win && !win.isDestroyed()) win.reload(); }
        },
        {
          label: '后退',
          accelerator: 'Alt+Left',
          click: () => { if (win && !win.isDestroyed() && win.webContents.canGoBack()) win.webContents.goBack(); }
        },
        {
          label: '前进',
          accelerator: 'Alt+Right',
          click: () => { if (win && !win.isDestroyed() && win.webContents.canGoForward()) win.webContents.goForward(); }
        },
        { type: 'separator' },
        { role: 'resetZoom', label: '实际大小' },
        { role: 'zoomIn', label: '放大' },
        { role: 'zoomOut', label: '缩小' },
        { type: 'separator' },
        { role: 'togglefullscreen', label: '全屏' },
        { role: 'toggleDevTools', label: '开发者工具', visible: isDev }
      ]
    },
    {
      label: '帮助',
      submenu: [
        { label: '检查更新…', click: () => showUpdateDialog() },
        {
          label: '打开网页版说明',
          click: () => { if (win && !win.isDestroyed()) win.loadURL(serverUrl() + '/usage-guide'); }
        },
        {
          label: '客户端设置…',
          click: () => openSettings()
        }
      ]
    }
  ];
  Menu.setApplicationMenu(Menu.buildFromTemplate(template));
}

// ───────────────────── 服务端开机自启 ─────────────────────

function serverAutostartOn() {
  try {
    if (process.platform === 'linux') {
      return fs.existsSync(path.join(app.getPath('home'), '.config', 'autostart', 'zupu-server.desktop'));
    }
    const { execSync } = require('child_process');
    const out = execSync('reg query "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run" /v ZupuServer', { stdio: 'pipe' }).toString();
    return out.includes('ZupuServer');
  } catch { return false; }
}

function setServerAutostart(on) {
  const dir = SERVER_ROOT();
  const bat = path.join(dir, 'start.bat');
  const sh = path.join(dir, 'start.sh');
  try {
    if (process.platform === 'linux') {
      const file = path.join(app.getPath('home'), '.config', 'autostart', 'zupu-server.desktop');
      if (!on) { try { fs.unlinkSync(file); } catch { } return { ok: true }; }
      fs.mkdirSync(path.dirname(file), { recursive: true });
      fs.writeFileSync(file, ['[Desktop Entry]', 'Type=Application', 'Name=族谱服务端',
        'Exec=' + sh, 'Terminal=false', 'X-GNOME-Autostart-enabled=true', ''].join('\n'), 'utf8');
      return { ok: true };
    }
    const { execFileSync } = require('child_process');
    if (!on) {
      execFileSync('reg', ['delete', 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run', '/v', 'ZupuServer', '/f'], { stdio: 'ignore' });
      return { ok: true };
    }
    if (!fs.existsSync(bat)) return { ok: false, error: '服务端还没安装，先安装一次' };
    execFileSync('reg', ['add', 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run', '/v', 'ZupuServer',
      '/t', 'REG_SZ', '/d', 'cmd /c start "" "' + bat + '"', '/f'], { stdio: 'ignore' });
    return { ok: true };
  } catch (err) {
    return { ok: false, error: err.message };
  }
}

// ───────────────────── 防火墙 ─────────────────────

const FW_RULE = 'ZupuClient 被控端口';

function runPowerShell(args, timeoutMs) {
  return new Promise((resolve) => {
    let out = '';
    try {
      const p = spawn('powershell.exe', ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-Command', args], {
        windowsHide: true
      });
      p.stdout.on('data', (c) => (out += c.toString()));
      p.stderr.on('data', (c) => (out += c.toString()));
      const t = setTimeout(() => { try { p.kill(); } catch { } resolve({ ok: false, out: 'timeout' }); }, timeoutMs || 8000);
      p.on('exit', (code) => { clearTimeout(t); resolve({ ok: code === 0, out }); });
      p.on('error', (e) => { clearTimeout(t); resolve({ ok: false, out: e.message }); });
    } catch (e) { resolve({ ok: false, out: e.message }); }
  });
}

async function firewallStatus() {
  const port = cfg.remotePort || 47810;
  if (process.platform !== 'win32') return { ok: true, supported: false };
  const r = await runPowerShell('netsh advfirewall firewall show rule name="' + FW_RULE + '"');
  const exists = /规则名称|Rule Name/i.test(r.out || '');
  return { ok: exists, supported: true, port, rule: FW_RULE, raw: exists ? '' : (r.out || '').slice(0, 200) };
}

async function firewallAllow() {
  const port = cfg.remotePort || 47810;
  if (process.platform !== 'win32') return { ok: false, error: '仅 Windows 需要' };
  // 需要管理员：用 RunAs 弹一次 UAC
  const cmd =
    'Start-Process netsh -Verb RunAs -WindowStyle Hidden -ArgumentList ' +
    "'advfirewall firewall add rule name=\"" + FW_RULE + "\" dir=in action=allow protocol=TCP localport=" + port + "'";
  const r = await runPowerShell(cmd, 15000);
  await new Promise((res) => setTimeout(res, 2500));
  const st = await firewallStatus();
  return { ok: st.ok, rule: FW_RULE, port, error: st.ok ? '' : (r.out || '可能被取消了授权') };
}

// ───────────────────── 客户端设置 ─────────────────────

const SERVER_ROOT = () => cfg.serverDir || path.join(app.getPath('userData'), 'server');
const LOCAL_SERVER = 'http://127.0.0.1:8080';

// 被控（局域网同步）功能开关：暂时关闭，不再启动任何代理/广播/WS
const REMOTE_FEATURE = false;

function openSettings() {
  if (settingsWin && !settingsWin.isDestroyed()) {
    settingsWin.show();
    settingsWin.focus();
    return;
  }
  const iconPath = path.join(__dirname, '..', 'assets', 'icon.png');
  settingsWin = new BrowserWindow({
    width: 780,
    height: 580,
    minWidth: 680,
    minHeight: 480,
    show: false,
    backgroundColor: '#F4F5F7',
    title: '客户端设置',
    icon: fs.existsSync(iconPath) ? nativeImage.createFromPath(iconPath) : undefined,
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      sandbox: false,
      nodeIntegration: false,
      spellcheck: false,
      additionalArguments: ['--zupu-client-version=' + BUILD_VERSION]
    }
  });
  settingsWin.setMenuBarVisibility(true);
  settingsWin.loadFile(path.join(__dirname, 'settings.html'));
  settingsWin.once('ready-to-show', () => settingsWin.show());
  settingsWin.on('closed', () => { settingsWin = null; });
}

function probeTimed(base) {
  return new Promise((resolve) => {
    const started = Date.now();
    try {
      const isHttps = base.startsWith('https');
      const client = isHttps ? https : http;
      const u = new URL(base + '/api/auth/check');
      const req = client.request({
        hostname: u.hostname, port: u.port || (isHttps ? 443 : 80), path: u.pathname,
        method: 'GET', timeout: 5000, rejectUnauthorized: false,
        headers: cfg.token ? { Authorization: 'Bearer ' + cfg.token } : {}
      }, (res) => {
        res.resume();
        resolve({ ok: res.statusCode < 500, status: res.statusCode, ms: Date.now() - started });
      });
      req.on('timeout', () => { req.destroy(); resolve({ ok: false, error: '超时' }); });
      req.on('error', (e) => resolve({ ok: false, error: e.message }));
      req.end();
    } catch (e) { resolve({ ok: false, error: e.message }); }
  });
}

async function probeOk(base) {
  const r = await probeTimed(base);
  return !!r.ok;
}

function autostartPathInfo() {
  if (process.platform === 'linux') return path.join(app.getPath('home'), '.config', 'autostart', 'zupu-client.desktop');
  return 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run\\ZupuClient';
}

/** 本地服务端状态：装没装、跑没跑 */
const SERVER_BIN = process.platform === 'win32' ? 'familytree.exe' : 'familytree';

/** 包可能多套一层目录：找到含 familytree 的目录 */
function findServerRoot(dir) {
  if (fs.existsSync(path.join(dir, SERVER_BIN))) return dir;
  try {
    for (const sub of fs.readdirSync(dir)) {
      const p = path.join(dir, sub);
      try {
        if (fs.statSync(p).isDirectory() && fs.existsSync(path.join(p, SERVER_BIN))) return p;
      } catch { }
    }
  } catch { }
  return null;
}

/** 复制文件树，跳过用户的 data / knowledge */
function copyTreeSkipData(src, dst) {
  const skip = new Set(['data', 'knowledge']);
  let copied = 0;
  const walk = (rel) => {
    for (const name of fs.readdirSync(path.join(src, rel))) {
      if (!rel && skip.has(name.toLowerCase())) continue;
      const from = path.join(src, rel, name);
      const to = path.join(dst, rel, name);
      const st = fs.statSync(from);
      if (st.isDirectory()) {
        fs.mkdirSync(to, { recursive: true });
        walk(path.join(rel, name));
      } else {
        fs.mkdirSync(path.dirname(to), { recursive: true });
        fs.copyFileSync(from, to);
        copied++;
      }
    }
  };
  walk('');
  return copied;
}

/** 生成启动脚本（与旧版客户端一致） */
function writeStartScript(dir) {
  const feed = serverFeedUrl();
  // 知识库联动：族谱系统通过 FAMILY_TREE_KB_URL 找传承服务器（Windows 本地默认 8090）
  const kbUrl = (cfg.kbUrl || 'http://127.0.0.1:8090').trim();
  if (process.platform === 'win32') {
    const bat = [
      '@echo off',
      'chcp 65001 >nul',
      'cd /d "%~dp0"',
      'set FAMILY_TREE_UPDATE_URL=' + serverUpdateFeedUrl(),
      'set FAMILY_TREE_UPDATE_INSECURE=true',
      'set FAMILY_TREE_ENABLE_UPDATE=true',
      'set FAMILY_TREE_KB_URL=' + kbUrl,
      'set FAMILY_TREE_KB_LOGIN_MODE=auto',
      'echo ==========================================',
      'echo   Family Tree System starting...',
      'echo   Local access:  http://127.0.0.1:8080',
      'echo   Close this window to stop the service',
      'echo ==========================================',
      'familytree.exe',
      'pause'
    ].join('\r\n') + '\r\n';
    fs.writeFileSync(path.join(dir, 'start.bat'), bat, 'latin1');
  } else {
    const sh = [
      '#!/bin/sh',
      'cd "$(dirname "$0")"',
      'export FAMILY_TREE_UPDATE_URL="' + serverUpdateFeedUrl() + '"',
      'export FAMILY_TREE_UPDATE_INSECURE=true',
      'export FAMILY_TREE_ENABLE_UPDATE=true',
      'export FAMILY_TREE_KB_URL="' + kbUrl + '"',
      'export FAMILY_TREE_KB_LOGIN_MODE=auto',
      'exec ./familytree'
    ].join('\n') + '\n';
    fs.writeFileSync(path.join(dir, 'start.sh'), sh, { mode: 0o755 });
  }
}

async function serverStatus() {
  const dir = SERVER_ROOT();
  const hasBin = !!findServerRoot(dir);
  const startBat = path.join(dir, 'start.bat');
  const startSh = path.join(dir, 'start.sh');
  const running = await probeOk(LOCAL_SERVER);
  return {
    installed: hasBin,
    version: cfg.serverVersion || '',
    dir,
    hasBin,
    startScript: fs.existsSync(startBat) ? startBat : (fs.existsSync(startSh) ? startSh : ''),
    running,
    url: LOCAL_SERVER
  };
}

/** 从 packages.json 里挑当前平台最新稳定包 */
async function pickServerPackage() {
  const feed = serverFeedUrl();
  const text = await new Promise((resolve, reject) => {
    const isHttps = feed.startsWith('https');
    const client = isHttps ? https : http;
    const u = new URL(feed);
    client.get({ hostname: u.hostname, port: u.port || (isHttps ? 443 : 80), path: u.pathname,
      rejectUnauthorized: false, timeout: 15000 }, (res) => {
      let b = '';
      res.setEncoding('utf8');
      res.on('data', (c) => (b += c));
      res.on('end', () => resolve(b));
    }).on('error', reject);
  });
  const data = JSON.parse(text);
  const list = Array.isArray(data) ? data : (data.packages || []);
  const platform = process.platform === 'win32' ? 'windows-amd64'
    : (process.arch === 'arm64' ? 'linux-arm64' : 'linux-amd64');
  const stable = list.filter((p) => p.platform === platform && p.channel === 'stable');
  if (!stable.length) throw new Error('没有适合当前系统的服务端包（' + platform + '）');
  const cmp = (a, b) => {
    const pa = String(a).split('.').map(Number);
    const pb = String(b).split('.').map(Number);
    for (let k = 0; k < Math.max(pa.length, pb.length); k++) {
      const x = pa[k] || 0, y = pb[k] || 0;
      if (x !== y) return x - y;
    }
    return 0;
  };
  stable.sort((a, b) => cmp(b.version, a.version));
  return stable[0];
}

function downloadTo(url, dest, onProgress) {
  return new Promise((resolve, reject) => {
    const isHttps = url.startsWith('https');
    const client = isHttps ? https : http;
    const u = new URL(url);
    const req = client.get({
      hostname: u.hostname, port: u.port || (isHttps ? 443 : 80),
      path: u.pathname + u.search, rejectUnauthorized: false, timeout: 60000
    }, (res) => {
      if (res.statusCode !== 200) { res.resume(); return reject(new Error('HTTP ' + res.statusCode)); }
      const total = Number(res.headers['content-length'] || 0);
      let got = 0;
      fs.mkdirSync(path.dirname(dest), { recursive: true });
      const out = fs.createWriteStream(dest);
      res.on('data', (c) => { got += c.length; if (onProgress) onProgress(got, total); });
      res.pipe(out);
      out.on('finish', () => out.close(() => resolve(dest)));
      out.on('error', reject);
    });
    req.on('timeout', () => { req.destroy(); reject(new Error('下载超时')); });
    req.on('error', reject);
  });
}

/** 安装/升级：下载 tar.gz → 解压到临时目录 → 找 familytree 目录 → 跳过 data/knowledge 复制 → 生成启动脚本 */
async function installServer(onProgress) {
  const pkg = await pickServerPackage();
  const baseUrl = new URL(serverFeedUrl());
  const url = /^https?:/i.test(pkg.url) ? pkg.url
    : new URL(pkg.url.startsWith('/') ? pkg.url : '/' + pkg.url, baseUrl).toString();
  const tmp = path.join(app.getPath('temp'), 'zupu-server-' + pkg.version + '.tar.gz');

  if (onProgress) onProgress('正在下载服务端 ' + pkg.version + ' …', 2);
  await downloadTo(url, tmp, (got, total) => {
    if (onProgress && total > 0) onProgress('正在下载… ' + Math.round(got / 1048576) + ' / ' + Math.round(total / 1048576) + ' MB',
      2 + Math.round(74 * got / total));
  });

  const dir = SERVER_ROOT();
  fs.mkdirSync(dir, { recursive: true });
  const stage = path.join(dir, '_pkg');
  try { fs.rmSync(stage, { recursive: true, force: true }); } catch { }
  fs.mkdirSync(stage, { recursive: true });

  if (onProgress) onProgress('正在解压…', 80);
  const tar = require('tar');
  await tar.x({ file: tmp, cwd: stage });
  try { fs.unlinkSync(tmp); } catch { }

  const root = findServerRoot(stage);
  if (!root) {
    throw new Error('包里没找到 familytree 程序（解压目录：' + stage + '）');
  }
  const copied = copyTreeSkipData(root, dir);
  try { fs.rmSync(stage, { recursive: true, force: true }); } catch { }
  writeStartScript(dir);

  saveConfig({ serverVersion: pkg.version });
  if (onProgress) onProgress('服务端 ' + pkg.version + ' 已就绪（' + copied + ' 个文件）', 100);
  return { ok: true, version: pkg.version, dir, files: copied };
}

/** 启动本地服务端（最小化窗口，和旧版一致） */
async function startServer() {
  const dir = SERVER_ROOT();
  if (await probeOk(LOCAL_SERVER)) {
    return { ok: false, error: '服务端已经在运行（' + LOCAL_SERVER + '）' };
  }
  const bat = path.join(dir, 'start.bat');
  const sh = path.join(dir, 'start.sh');
  try {
    if (!findServerRoot(dir)) return { ok: false, error: '服务端还没安装，先点「安装 / 更新」' };
    // 每次启动都重写启动脚本：保证知识库联动等环境变量是最新的
    writeStartScript(dir);
    if (process.platform === 'win32') {
      const p1 = spawn('cmd.exe', ['/c', 'start', '/min', '""', bat], { cwd: dir, detached: true, stdio: 'ignore' });
      p1.unref();
      saveConfig({ serverPid: p1.pid });
      return { ok: true, script: bat };
    }
    const p2 = spawn('sh', [sh], { cwd: dir, detached: true, stdio: 'ignore' });
    p2.unref();
    saveConfig({ serverPid: p2.pid });
    return { ok: true, script: sh };
  } catch (e) {
    return { ok: false, error: e.message };
  }
}

/** 停止：按进程名杀，再按端口兜底 */
/** 异步执行外部命令（带超时，避免卡住主进程） */
function runAsync(cmd, args, timeoutMs) {
  return new Promise((resolve) => {
    let done = false;
    const finish = (ok) => { if (!done) { done = true; resolve(ok); } };
    try {
      const p = spawn(cmd, args, { stdio: 'ignore', windowsHide: true });
      const timer = setTimeout(() => { try { p.kill(); } catch { } finish(false); }, timeoutMs || 8000);
      // taskkill 失败时会返回非 0（128 = 权限不足 / 找不到），必须按退出码判断
      p.on('exit', (code) => { clearTimeout(timer); finish(code === 0); });
      p.on('error', () => { clearTimeout(timer); finish(false); });
    } catch {
      finish(false);
    }
  });
}

/** 停止本地服务端：按进程名杀，再按端口兜底（全异步） */
async function stopServer() {
  const killed = [];
  try {
    if (process.platform === 'win32') {
      if (await runAsync('taskkill', ['/IM', 'familytree.exe', '/T', '/F'], 8000)) killed.push('familytree.exe');
      const pids = await new Promise((resolve) => {
        const p = spawn('netstat', ['-ano', '-p', 'tcp'], { windowsHide: true });
        let out = '';
        p.stdout.on('data', (c) => (out += c.toString()));
        p.on('exit', () => {
          const set = new Set();
          out.split(/\r?\n/).forEach((line) => {
            if (!/:8080\b/.test(line)) return;
            const m = line.trim().match(/(\d+)\s*$/);
            if (m && m[1] !== '0') set.add(m[1]);
          });
          resolve([...set]);
        });
        p.on('error', () => resolve([]));
        setTimeout(() => { try { p.kill(); } catch { } resolve([]); }, 8000);
      });
      for (const pid of pids) {
        if (await runAsync('taskkill', ['/PID', pid, '/T', '/F'], 8000)) killed.push(pid);
      }
    } else {
      if (await runAsync('pkill', ['-f', 'familytree'], 8000)) killed.push('familytree');
    }
  } catch { }
  saveConfig({ serverPid: 0 });
  if (killed.length > 0) return { ok: true, killed };
  const running = await probeOk(LOCAL_SERVER);
  return {
    ok: false,
    killed,
    error: running
      ? '服务端还在运行：当前权限不足（如果服务端是以管理员身份启动的，需要以管理员身份运行客户端才能停止）'
      : '服务端没有在运行'
  };
}

// ───────────────────── 客户端更新（应用内） ─────────────────────

function openUpdateWindow() {
  if (updateWin && !updateWin.isDestroyed()) {
    updateWin.show();
    updateWin.focus();
    return updateWin;
  }
  const iconPath = path.join(__dirname, '..', 'assets', 'icon.png');
  updateWin = new BrowserWindow({
    width: 460,
    height: 240,
    resizable: false,
    maximizable: false,
    minimizable: false,
    show: false,
    backgroundColor: '#F4F5F7',
    title: '正在更新',
    icon: fs.existsSync(iconPath) ? nativeImage.createFromPath(iconPath) : undefined,
    webPreferences: {
      preload: path.join(__dirname, 'preload-update.js'),
      contextIsolation: true,
      sandbox: false,
      nodeIntegration: false
    }
  });
  updateWin.setMenuBarVisibility(false);
  updateWin.loadFile(path.join(__dirname, 'update.html'));
  updateWin.once('ready-to-show', () => updateWin.show());
  updateWin.on('closed', () => { updateWin = null; });
  return updateWin;
}

function updateProgress(payload) {
  if (updateWin && !updateWin.isDestroyed()) {
    updateWin.webContents.send('update:progress', payload);
  }
}

/** 下载安装包并在完成后自动运行（不再跳浏览器） */
async function startUpdate(url, zipUrl, zipSha) {
  openUpdateWindow();
  try {
    const useZip = !!zipUrl;
    const isLinux = process.platform === 'linux';
    const file = path.join(app.getPath('temp'),
      'ZupuClient-update-' + Date.now() + (isLinux ? '.tar.gz' : (useZip ? '.zip' : '.exe')));

    updateProgress({ text: '正在下载新版本…', percent: 0 });
    await downloadTo(useZip ? zipUrl : url, file, (got, total) => {
      const pct = total > 0 ? got * 100 / total : 0;
      updateProgress({
        text: '正在下载… ' + Math.round(got / 1048576) + ' / ' + Math.round(total / 1048576) + ' MB',
        percent: pct
      });
    });

    if (useZip && zipSha) {
      updateProgress({ text: '正在校验…', percent: 99 });
      const actual = await sha256File(file);
      if (actual && actual.toLowerCase() !== String(zipSha).toLowerCase()) {
        throw new Error('下载的文件校验失败，请重试');
      }
    }

    updateProgress({ text: '准备静默更新…', percent: 100 });

    const exe = process.execPath;
    const dir = path.dirname(exe);
    // ── Linux：shell 脚本解压覆盖 + 重启（不能用 .cmd / Expand-Archive）──
    if (isLinux) {
      const sh = path.join(app.getPath('temp'), 'zupu-update-' + Date.now() + '.sh');
      const script = [
        '#!/bin/sh',
        'echo "[zupu-update] start"',
        'sleep 2',
        'pkill -f "' + path.basename(exe) + '" 2>/dev/null || true',
        'sleep 1',
        'TMPD=$(mktemp -d)',
        'tar -xzf "' + file + '" -C "$TMPD" || exit 1',
        // tar.gz 顶层是「族谱客户端安装包vX/」目录，取它里面的内容合并到安装目录
        'INNER=$(find "$TMPD" -maxdepth 1 -mindepth 1 -type d | head -n 1)',
        'if [ -n "$INNER" ]; then cp -a "$INNER"/. "' + dir + '"/; else cp -a "$TMPD"/. "' + dir + '"/; fi',
        'rm -rf "$TMPD"',
        'chmod +x "' + exe + '" 2>/dev/null || true',
        'nohup "' + exe + '" >/dev/null 2>&1 &',
        'sleep 1',
        'rm -f "' + file + '"',
        'rm -f "$0"'
      ].join('\n') + '\n';
      fs.writeFileSync(sh, script, { mode: 0o755 });
      const lp = spawn('sh', [sh], { detached: true, stdio: 'ignore' });
      lp.unref();
      updateProgress({ text: '即将退出并静默更新，完成后会自动重新打开客户端…', percent: 100, done: true, ok: true });
      setTimeout(() => { quitting = true; app.quit(); }, 1500);
      return { ok: true, file, silent: true, linux: true };
    }

    const bat = path.join(app.getPath('temp'), 'zupu-update-' + Date.now() + '.cmd');
    const lines = useZip
      ? [
          '@echo off',
          'ping -n 4 127.0.0.1 >nul',
          'taskkill /IM "' + path.basename(exe) + '" /F >nul 2>&1',
          'ping -n 2 127.0.0.1 >nul',
          'powershell -NoProfile -ExecutionPolicy Bypass -Command "Expand-Archive -LiteralPath \'' + file + '\' -DestinationPath \'' + dir + '\' -Force"',
          'ping -n 2 127.0.0.1 >nul',
          'start "" "' + exe + '"',
          'del "' + file + '" >nul 2>&1',
          'del "%~f0"'
        ]
      : [
          '@echo off',
          'ping -n 4 127.0.0.1 >nul',
          'start "" /wait "' + file + '"',
          'ping -n 3 127.0.0.1 >nul',
          'if exist "' + exe + '" start "" "' + exe + '"',
          'del "%~f0"'
        ];

    fs.writeFileSync(bat, lines.join('\r\n') + '\r\n', 'latin1');
    const proc = spawn('cmd.exe', ['/c', 'start', '/min', '""', bat], { detached: true, stdio: 'ignore' });
    proc.unref();

    updateProgress({ text: '即将退出并静默更新，完成后会自动重新打开客户端…', percent: 100, done: true, ok: true });
    setTimeout(() => { quitting = true; app.quit(); }, 1500);
    return { ok: true, file, silent: true, zip: useZip };
  } catch (e) {
    updateProgress({ text: '更新失败：' + e.message, percent: 0, done: true, ok: false });
    return { ok: false, error: e.message };
  }
}

/** 文件 sha256（zip 校验用） */
function sha256File(f) {
  return new Promise((resolve) => {
    try {
      const crypto = require('crypto');
      const h = crypto.createHash('sha256');
      const s = fs.createReadStream(f);
      s.on('data', (d) => h.update(d));
      s.on('end', () => resolve(h.digest('hex')));
      s.on('error', () => resolve(''));
    } catch { resolve(''); }
  });
}

// ───────────────────── 局域网同步 ─────────────────────

function localAddresses() {
  const list = [];
  try {
    for (const [name, addrs] of Object.entries(require('os').networkInterfaces())) {
      for (const a of addrs || []) {
        if (a.family === 'IPv4' && !a.internal) list.push(a.address);
      }
    }
  } catch { /* 忽略 */ }
  return list;
}

/** 对外公布的服务器地址：本机回环地址要换成局域网 IP，手机才连得上 */
function publicServerUrl() {
  let url = serverUrl();
  try {
    const u = new URL(url);
    if (u.hostname === '127.0.0.1' || u.hostname === 'localhost') {
      const ips = localAddresses();
      if (ips.length) { u.hostname = ips[0]; url = u.toString().replace(/\/$/, ''); }
    }
  } catch { }
  return url;
}

function newPin() {
  return String(Math.floor(100000 + Math.random() * 900000));
}

function remoteInfo() {
  const port = cfg.remotePort || 47810;
  const ips = localAddresses();
  return {
    enabled: remote.running,
    port,
    pin: remote.running ? remote.pin : '',
    host: ips[0] || '127.0.0.1',
    addresses: ips,
    clients: remote.clientCount,
    lastAttempt: remote.lastAttempt || null,
    lastError: remote.lastError || '',
    proxy: (pcServer && pcServer.zupuStats) ? pcServer.zupuStats : null,
    // 手机端要连 ws://，页面必须是 http://（HTTPS 页面会被浏览器拦成混合内容）
    // 手机端要连 ws://，页面必须是 http://（HTTPS 页面会被浏览器拦成混合内容）
    phoneUrl: (() => {
      // 手机必须用 http:// 打开网页，否则浏览器禁止连 ws://（混合内容）
      try {
        const u = new URL(cfg.serverUrl || 'http://127.0.0.1:8080');
        const port = u.port || '8080';
        // 服务器在本机（127.0.0.1）时换成局域网 IP；服务器在别处（如 NAS）就照原样
        const loopback = /^(127\.|localhost$)/i.test(u.hostname);
        const host = loopback ? (ips[0] || u.hostname) : u.hostname;
        return 'http://' + host + ':' + port;
      } catch (e) { return ''; }
    })(),
    readonly: cfg.remoteReadonly !== false,
    refresh: cfg.remoteRefresh || 'reload',
    // 控制端（Android 浏览器/WebView）直接打开这个地址：
    // 页面来自服务器（serverUrl），同步目标指向本机（LAN IP + 同步端口）
    urls: ips.map((ip) =>
      `${serverUrl()}/?zupu-remote=${ip}:${port}&pin=${remote.running ? remote.pin : 'PIN'}`)
  };
}

async function setRemoteEnabled(enabled) {
  if (!REMOTE_FEATURE) {
    return { ok: false, enabled: false, error: '「被控」功能已暂时关闭' };
  }
  if (!enabled) {
    remote.stop();
    stopPcServer();
    discovery.stop();
    saveConfig({ allowRemote: false });
    notifyRemoteConfig();
    return { ok: true, enabled: false, ...remoteInfo() };
  }

  const port = cfg.remotePort || 47810;
  const pin = cfg.remotePin || newPin();
  try {
    const started = await startPcServer(port);
    const actualPort = started.port;
    await remote.start({ port: actualPort, pin, serverUrl: selfServerUrl(actualPort), token: cfg.token, user: cfg.user, httpServer: started.server });
    discovery.start({ port: actualPort, name: require('os').hostname() });
    saveConfig({ allowRemote: true, remotePort: actualPort, remotePin: pin });
    notifyRemoteConfig();
    return { ok: true, enabled: true, ...remoteInfo() };
  } catch (e) {
    return { ok: false, enabled: false, error: `端口 ${port} 被占用：${e.message}` };
  }
}

function notifyRemoteConfig() {
  if (win && !win.isDestroyed()) {
    win.webContents.send('remote:config', {
      enabled: remote.running,
      refresh: cfg.remoteRefresh || 'reload',
      controllers: remote.clientCount,
      // 被控端只读：控制端连上后本机只刷新、不改数据
      readonly: cfg.remoteReadonly !== false
    });
  }
}

// 控制端发来的操作 → 转发给本机页面
remote.on('action', (action) => {
  if (win && !win.isDestroyed()) win.webContents.send('remote:apply', action);
});
// 控制端推过来的身份 → 转给本机页面
remote.on('auth', (msg) => {
  if (win && !win.isDestroyed()) win.webContents.send('remote:auth', msg);
});

remote.on('presence', (n) => {
  if (tray) tray.setToolTip(`族谱客户端${remote.running ? ` · 已连 ${n} 台` : ''}`);
  // 连接数变化要通知页面，决定是否切到只读
  notifyRemoteConfig();
});
remote.on('log', (msg) => console.log('[remote] ' + msg));

// ───────────────────── 生命周期 ─────────────────────

if (process.env.ZUPU_ALLOW_MULTI !== '1' && !app.requestSingleInstanceLock()) {
  app.quit();
} else {
  app.on('second-instance', () => showWindow());

  // 更新源是自签证书，只对自家域名放行
  app.on('certificate-error', (event, webContents, url, error, cert, callback) => {
    if (/^https:\/\/([a-z0-9-]+\.)*lijiacore\.com(:|$)/i.test(url)) {
      event.preventDefault();
      callback(true);
      return;
    }
    callback(false);
  });

  app.whenReady().then(async () => {
    cfg = loadConfig();
    try { fs.appendFileSync(path.join(app.getPath('userData'), 'main.log'), new Date().toISOString() + ' cfg=' + JSON.stringify(cfg) + '\n'); } catch { }
    createTray();
    buildAppMenu();                 // 先用内置默认，保证窗口一开就有菜单
  rebuildMenuFromServer();        // 再按服务端 menu.json 重建（拿不到就用默认）

    ipcMain.handle('config:get', () => ({
      serverUrl: serverUrl(),
      closeToTray: cfg.closeToTray !== false,
      autostart: isAutostartOn(),
      version: BUILD_VERSION,
      updateChannel: cfg.updateChannel === 'beta' ? 'beta' : 'stable',
      platform: process.platform
    }));

    ipcMain.handle('config:save', (e, next) => {
      if (next && next.serverUrl) next.serverUrl = normalizeUrl(next.serverUrl);
      if (next && next.autostart !== undefined) {
        const ok = setAutostart(!!next.autostart);
        delete next.autostart;
        if (!ok) return { ok: false, error: '设置开机自启失败' };
      }
      saveConfig(next || {});
      return { ok: true, config: { serverUrl: serverUrl(), closeToTray: cfg.closeToTray !== false } };
    });

    ipcMain.handle('app:connect', async (e, url) => {
      const base = normalizeUrl(url);
      const ok = await probeHttp(base + '/health') || await probeHttp(base + '/');
      if (!ok) return { ok: false, error: `连不上 ${base}` };
      saveConfig({ serverUrl: base });
      if (win && !win.isDestroyed()) win.loadURL(base);
      return { ok: true, serverUrl: base };
    });

    ipcMain.handle('app:test', async (e, url) => {
      const base = normalizeUrl(url);
      const ok = await probeHttp(base + '/health') || await probeHttp(base + '/');
      return { ok, serverUrl: base };
    });

    ipcMain.handle('about:open-home', () => {
      shell.openExternal('https://zupu-update.lijiacore.com:4440/');
      return { ok: true };
    });
    ipcMain.handle('about:info', () => ({
      channel: cfg.updateChannel === 'beta' ? 'beta' : 'stable',
      version: BUILD_VERSION,
      electron: process.versions.electron,
      platform: process.platform,
      serverUrl: serverUrl(),
      dataDir: app.getPath('userData'),
      proto: 1
    }));

    // 防火墙：检测 / 放行被控端口
    ipcMain.handle('net:firewall-status', () => firewallStatus());
    ipcMain.handle('net:firewall-allow', () => firewallAllow());

    // 无边框窗口的按钮（由页面里的原生顶栏调用）
    ipcMain.on('win:control', (e, action) => {
      if (!win || win.isDestroyed()) return;
      if (action === 'min') win.minimize();
      else if (action === 'max') { win.isMaximized() ? win.unmaximize() : win.maximize(); }
      else if (action === 'close') win.close();
    });
    ipcMain.on('win:popup-menu', () => {
      const menu = Menu.getApplicationMenu();
      if (menu && win && !win.isDestroyed()) menu.popup({ window: win });
    });

    // 客户端设置
    ipcMain.handle('settings:info', () => ({
      version: BUILD_VERSION,
      clientFeed: cfg.clientFeed || '',
      serverFeed: cfg.serverFeed || '',
      serverAutostart: serverAutostartOn(),
      autostartMechanism: process.platform === 'linux'
        ? '~/.config/autostart/*.desktop'
        : 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run',
      closeAction: cfg.closeAction || (cfg.closeToTray === false ? 'quit' : 'tray'),
      closeAsk: cfg.closeAsk !== false,
      appDir: path.dirname(app.getPath('exe')),
      electron: process.versions.electron,
      platform: process.platform,
      serverUrl: serverUrl(),
      kbUrl: cfg.kbUrl || '',
      channel: 'Client/electron',
      user: cfg.user || null,
      token: !!cfg.token,
      autostart: isAutostartOn(),
      autostartPath: autostartPathInfo(),
      closeToTray: cfg.closeToTray !== false,
      dataDir: app.getPath('userData'),
      logsDir: app.getPath('logs')
    }));
    ipcMain.handle('settings:serverStatus', () => probeTimed(serverUrl()));
    ipcMain.handle('settings:copyText', (e, text) => {
      try { require('electron').clipboard.writeText(String(text || '')); return { ok: true }; }
      catch (err) { return { ok: false, error: err.message }; }
    });
    ipcMain.handle('server:setKbUrl', (e, url) => {
      saveConfig({ kbUrl: String(url || '').trim() });
      return { ok: true };
    });
    ipcMain.handle('settings:setFeeds', (e, feeds) => {
      const next = {};
      if (feeds && typeof feeds.clientFeed === 'string') next.clientFeed = feeds.clientFeed.trim();
      if (feeds && typeof feeds.serverFeed === 'string') next.serverFeed = feeds.serverFeed.trim();
      saveConfig(next);
      return { ok: true };
    });
    ipcMain.handle('settings:pickServerDir', async () => {
      const r = await dialog.showOpenDialog(settingsWin || win || undefined, {
        title: '选择服务端安装目录',
        properties: ['openDirectory', 'createDirectory']
      });
      if (r.canceled || !r.filePaths || !r.filePaths[0]) return { ok: false };
      saveConfig({ serverDir: r.filePaths[0] });
      return { ok: true, dir: r.filePaths[0] };
    });
    ipcMain.handle('settings:cacheSize', async () => {
      try {
        const dir = path.join(app.getPath('userData'), 'Cache');
        let total = 0;
        const walk = (p) => {
          let st;
          try { st = fs.statSync(p); } catch { return; }
          if (st.isDirectory()) {
            for (const f of fs.readdirSync(p)) walk(path.join(p, f));
          } else total += st.size;
        };
        walk(dir);
        return { ok: true, text: total > 1048576 ? (total / 1048576).toFixed(1) + ' MB' : Math.round(total / 1024) + ' KB' };
      } catch (err) { return { ok: false, error: err.message }; }
    });
    ipcMain.handle('settings:setCloseAction', (e, action) => {
      saveConfig({ closeAction: action === 'quit' ? 'quit' : 'tray', closeToTray: action !== 'quit' });
      return { ok: true };
    });
    ipcMain.handle('settings:setCloseAsk', (e, on) => {
      saveConfig({ closeAsk: !!on });
      return { ok: true };
    });
    ipcMain.handle('update:start', (e, url, zipUrl, zipSha) => startUpdate(url, zipUrl, zipSha));
    ipcMain.on('update:close', () => { if (updateWin && !updateWin.isDestroyed()) updateWin.close(); });
    ipcMain.handle('settings:downloadUpdate', async (e, url) => {
      try {
        const file = path.join(app.getPath('temp'), 'ZupuClient-update.exe');
        await downloadTo(url, file);
        setTimeout(() => { shell.openPath(file); }, 300);
        return { ok: true, file };
      } catch (err) { return { ok: false, error: err.message }; }
    });
    ipcMain.handle('settings:setServerAutostart', (e, on) => {
      const r = setServerAutostart(!!on);
      saveConfig({ serverAutostart: !!on });
      return r;
    });
    ipcMain.handle('server:stop', () => stopServer());
    ipcMain.handle('settings:openPath', async (e, kind) => {
      const target = kind === 'logs' ? app.getPath('logs')
        : kind === 'server' ? SERVER_ROOT()
        : kind === 'app' ? path.dirname(app.getPath('exe'))
        : app.getPath('userData');
      try { fs.mkdirSync(target, { recursive: true }); } catch { }
      const err = await shell.openPath(target);
      return { ok: !err, error: err };
    });
    ipcMain.handle('settings:clearCache', async () => {
      try {
        await session.defaultSession.clearCache();
        return { ok: true };
      } catch (err) { return { ok: false, error: err.message }; }
    });
    ipcMain.handle('settings:setAutostart', (e, on) => {
      const ok = setAutostart(!!on);
      saveConfig({ autostart: !!on });
      return { ok, error: ok ? '' : '写系统自启项失败' };
    });
    ipcMain.handle('settings:setCloseToTray', (e, on) => {
      saveConfig({ closeToTray: !!on });
      return { ok: true };
    });
    ipcMain.handle('settings:showLogin', () => { openLogin(); return { ok: true }; });
    ipcMain.on('settings:open', () => openSettings());

    // 服务端（登录前也能用）
    ipcMain.handle('server:status', () => serverStatus());
    ipcMain.handle('server:install', async (e) => {
      try {
        const r = await installServer((text) => {
          if (settingsWin && !settingsWin.isDestroyed())
            settingsWin.webContents.send('server:progress', { text });
        });
        return r;
      } catch (err) {
        return { ok: false, error: err.message };
      }
    });
    ipcMain.handle('server:start', () => startServer());
    ipcMain.handle('server:open', async () => {
      const err = await shell.openPath(SERVER_ROOT());
      return { ok: !err, error: err };
    });

    // 登录
    ipcMain.on('auth:token', (e) => {
      e.returnValue = { token: cfg.token || '', user: cfg.user || null };
    });
    ipcMain.handle('auth:info', () => {
      let savedPassword = '';
      if (cfg.remember !== false && cfg.passwordEnc) {
        try { savedPassword = safeStorage.decryptString(Buffer.from(cfg.passwordEnc, 'base64')); } catch (e) {}
      }
      return {
        serverUrl: serverUrl(),
        lastUser: cfg.lastUser || '',
        hasToken: !!cfg.token && cfg.remember !== false,
        remember: cfg.remember !== false,
        savedPassword: savedPassword,
        version: BUILD_VERSION
      };
    });
    ipcMain.handle('auth:login', async (e, form) => {
      const base = normalizeUrl(form && form.server);
      const user = String((form && form.user) || '').trim();
      const pass = String((form && form.pass) || '');
      if (!base) return { ok: false, error: '请填写服务器地址' };
      if (!user) return { ok: false, error: '请填写姓名' };
      if (!pass) return { ok: false, error: '请输入密码' };
      try {
        const r = await postJson(base + '/api/auth/login', { username: user, password: pass });
        if (r.status !== 200 || !r.body || !r.body.token) {
          const msg = (r.body && (r.body.error || r.body.message)) || ('服务器返回 ' + r.status);
          return { ok: false, error: msg };
        }
        const remember = !(form && form.remember === false);
        let passwordEnc = '';
        if (remember) {
          try {
            if (safeStorage.isEncryptionAvailable()) {
              passwordEnc = safeStorage.encryptString(pass).toString('base64');
            }
          } catch (e) {}
        }
        saveConfig({
          serverUrl: base,
          token: r.body.token,
          user: r.body.user || { username: user },
          lastUser: user,
          remember: remember,
          passwordEnc: passwordEnc
        });
          refreshRemoteAuth();
        setTimeout(finishLogin, 250);
        return { ok: true };
      } catch (err) {
        return { ok: false, error: '连不上服务器：' + err.message };
      }
    });
    ipcMain.handle('auth:useSaved', async (e, server) => {
      const base = normalizeUrl(server);
      if (!cfg.token) return { ok: false, error: '没有保存的登录状态' };
      const ok = await validateToken(base, cfg.token);
      if (!ok) return { ok: false, error: '保存的登录状态已失效' };
      saveConfig({ serverUrl: base });
      setTimeout(finishLogin, 250);
      return { ok: true };
    });
    ipcMain.handle('auth:logout', () => {
      saveConfig({ token: '', user: null });
        refreshRemoteAuth();
      if (win && !win.isDestroyed()) { win.hide(); }
      openLogin();
      return { ok: true };
    });
    ipcMain.on('auth:quit', () => { quitting = true; app.quit(); });

    // 局域网同步
    ipcMain.handle('remote:get', () => remoteInfo());
    ipcMain.handle('remote:set', (e, enabled) => setRemoteEnabled(!!enabled));
    ipcMain.on('remote:action', (e, action) => remote.applyLocal(action));
    ipcMain.on('remote:ready', (e, p) => {
      if (p) remote.state = { path: String(p) };
      notifyRemoteConfig();
    });
    ipcMain.handle('update:check', () => checkUpdate());
    ipcMain.handle('update:set-channel', (e, ch) => {
      const channel = ch === 'beta' ? 'beta' : 'stable';
      saveConfig({ updateChannel: channel });
      return { ok: true, channel };
    });
    ipcMain.handle('shell:open', (e, url) => shell.openExternal(url));
    ipcMain.handle('app:quit', () => { quitting = true; app.quit(); });
    ipcMain.handle('app:reload', () => { if (win && !win.isDestroyed()) win.reload(); });

    if (cfg.allowRemote && !REMOTE_FEATURE) {
      // 功能已关闭：清掉遗留的开启状态，避免下次又尝试
      saveConfig({ allowRemote: false });
    }
    if (cfg.allowRemote && REMOTE_FEATURE) {
      try {
        const bootPort = cfg.remotePort || 47810;
        const started = await startPcServer(bootPort);
        const actualPort = started.port;
        await remote.start({ port: actualPort, pin: cfg.remotePin || newPin(), serverUrl: selfServerUrl(actualPort), token: cfg.token, user: cfg.user, httpServer: started.server });
        discovery.start({ port: actualPort, name: require('os').hostname() });
        remote.lastError = '';
      } catch (e) {
        remote.lastError = e.message || String(e);
        console.warn('同步服务启动失败', remote.lastError);
      }
    }

    const ok = (cfg.token && cfg.remember !== false) ? await validateToken(serverUrl(), cfg.token) : false;
    if (ok) await openApp();
    else openLogin();

    app.on('activate', () => showWindow());
  });

  app.on('window-all-closed', () => {
    // 有托盘就常驻后台（关窗 = 最小化）
    if (!tray) app.quit();
  });

  // 登录态丢失（401）：别的设备登录会顶掉本机，这里立刻回到登录界面
  /** 登录态是否真的失效（401 才算；网络不通不算） */
  async function doAuthLost(reason) {
    if (!cfg.token || quitting) return false;
    const status = await tokenStatus(serverUrl(), cfg.token).catch(() => 0);
    if (status !== 401) return false;
    console.log('[auth] 登录态已失效（' + reason + '），回到登录界面');
    saveConfig({ token: '', user: null });
    if (win && !win.isDestroyed()) win.hide();
    openLogin();
    return true;
  }

  ipcMain.on('auth:lost', () => { doAuthLost('页面收到 401'); });

  // 网页自身的登录/退出 → 同步到外壳配置，避免两边 token 不一致导致"莫名退出"
  ipcMain.on('auth:web-changed', async (e, p) => {
    try {
      const token = String((p && p.token) || '');
      let user = null;
      try { user = p && p.user ? JSON.parse(p.user) : null; } catch (err) {}
      if (token && token !== cfg.token) {
        saveConfig({ token: token, user: user || cfg.user || null });
        refreshRemoteAuth();
        rebuildMenuFromServer();
        console.log('[auth] 网页登录态已同步到客户端');
        return;
      }
      if (!token && cfg.token) {
        // 网页把 token 清了：先确认是不是真的失效
        const status = await tokenStatus(serverUrl(), cfg.token).catch(() => 0);
        if (status === 401) { doAuthLost('网页已清除登录态'); return; }
        if (status === 200) {
          // 外壳的 token 还有效（网页侧可能只是瞬时错误）→ 把 token 补回页面
          if (win && !win.isDestroyed()) {
            try {
              win.webContents.executeJavaScript(
                'try{localStorage.setItem("token",' + JSON.stringify(cfg.token) + ');' +
                'localStorage.setItem("user",' + JSON.stringify(JSON.stringify(cfg.user || null)) + ');}catch(e){}'
              );
              win.webContents.reload();
            } catch (err) {}
          }
        }
      }
    } catch (err) {}
  });

  // 兜底：页面长时间没请求时也定期确认一次（只认 401）
  let authWatch = null;
  function startAuthWatch() {
    if (authWatch) return;
    authWatch = setInterval(() => { doAuthLost('定时检测'); }, 60000);
  }
  startAuthWatch();

  app.on('before-quit', () => { quitting = true; remote.stop(); stopPcServer(); discovery.stop(); });
}
