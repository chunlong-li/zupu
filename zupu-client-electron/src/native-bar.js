// 原生顶部栏 v3（系统窗口按钮由 Windows 提供，这里只做内容区顶栏）
// 左：家族名 ｜ 中：房支切换 ｜ 右：登录/退出 + 设置 + 账号头像
(function () {
  if (window.__zupuNativeBar) return;
  window.__zupuNativeBar = true;

  var api = window.zupuClient || null;
  var H = 40;

  var style = document.createElement('style');
  style.textContent = [
    '.topbar { display: none !important; }',
    'html, body { --zupu-bar-h: ' + H + 'px; }',
    'body > #app { padding-top: var(--zupu-bar-h) !important; }',
    'body:not(:has(#app)) { padding-top: var(--zupu-bar-h) !important; }',
    '#zupu-native-bar {',
    '  position: fixed; top: 0; left: 0; right: 0; height: var(--zupu-bar-h); z-index: 2147483000;',
    '  display: flex; align-items: center; gap: 12px; padding: 0 14px;',
    '  background: #3A3226; color: #F1E9DA; font-size: 13px;',
    '  font-family: "Microsoft YaHei UI","Noto Sans CJK SC",system-ui,sans-serif; user-select: none;',
    '}',
    '#zupu-native-bar * { box-sizing: border-box; }',
    '#zupu-native-bar .zb-family { font-size: 14px; color: #fff; font-weight: 600; flex: none; }',
    '#zupu-native-bar .zb-center { position: absolute; left: 50%; transform: translateX(-50%); display: flex; align-items: center; gap: 8px; }',
    '#zupu-native-bar .zb-spacer { flex: 1; }',
    '#zupu-native-bar select {',
    '  height: 26px; border-radius: 6px; border: 1px solid rgba(255,255,255,.18);',
    '  background: rgba(255,255,255,.08); color: #F1E9DA; font-family: inherit; font-size: 12.5px;',
    '  padding: 0 6px; min-width: 130px; max-width: 210px; outline: none; cursor: pointer;',
    '}',
    '#zupu-native-bar select option { color: #17181A; background: #fff; }',
    '#zupu-native-bar .zb-inc { display: flex; align-items: center; gap: 4px; font-size: 12px; color: #D9CBB6; cursor: pointer; white-space: nowrap; }',
    '#zupu-native-bar .zb-btn {',
    '  height: 26px; padding: 0 12px; border-radius: 6px; cursor: pointer; font-family: inherit; font-size: 12.5px;',
    '  border: 1px solid rgba(255,255,255,.18); background: rgba(255,255,255,.06); color: #F1E9DA; white-space: nowrap;',
    '}',
    '#zupu-native-bar .zb-btn:hover { background: rgba(255,255,255,.16); }',
    '#zupu-native-bar .zb-avatar {',
    '  width: 26px; height: 26px; border-radius: 50%; background: #C8A96A; color: #3A3226;',
    '  display: flex; align-items: center; justify-content: center; font-weight: 700; font-size: 12px;',
    '  cursor: pointer; border: 1px solid rgba(255,255,255,.25); overflow: hidden; flex: none;',
    '}',
    '#zupu-native-bar .zb-avatar img { width: 100%; height: 100%; object-fit: cover; }',
    '#zupu-native-bar .zb-user-menu {',
    '  position: fixed; z-index: 2147483001; min-width: 176px; background: #fff; color: #17181A;',
    '  border-radius: 8px; box-shadow: 0 8px 24px rgba(0,0,0,.18); padding: 6px; display: none; font-size: 13px;',
    '}',
    '#zupu-native-bar .zb-user-menu.show { display: block; }',
    '#zupu-native-bar .zb-user-menu div { padding: 8px 10px; border-radius: 6px; cursor: pointer; }',
    '#zupu-native-bar .zb-user-menu div:hover { background: #F3F4F6; }',
    '#zupu-native-bar .zb-user-menu .zb-name { font-weight: 600; cursor: default; }',
    '#zupu-native-bar .zb-user-menu .zb-name:hover { background: transparent; }',
    '#zupu-native-bar .zb-role { font-size: 12px; color: #9AA1AC; font-weight: 400; margin-left: 4px; }',
    '#zupu-native-bar .zb-sep2 { height: 1px; background: #EEEFF2; margin: 4px 2px; cursor: default; }',
    '#zupu-native-bar .zb-sep2:hover { background: #EEEFF2; }'
  ].join('\n');
  (document.head || document.documentElement).appendChild(style);

  var bar = document.createElement('div');
  bar.id = 'zupu-native-bar';
  bar.innerHTML = [
    '<span class="zb-family" id="zb-family"></span>',
    '<div class="zb-center" id="zb-center" style="display:none">',
    '  <select id="zb-branch"></select>',
    '  <label class="zb-inc"><input type="checkbox" id="zb-inc"> 含下级</label>',
    '</div>',
    '<span class="zb-spacer"></span>',
    '<div class="zb-avatar" id="zb-avatar" title="账号">?</div>',
    '<button class="zb-btn" id="zb-auth">登录</button>',
    '<button class="zb-btn" id="zb-settings">设置</button>',
    '<div class="zb-user-menu" id="zb-user-menu">',
    '  <div class="zb-name" id="zb-menu-name">未登录</div>',
    '  <div class="zb-sep2"></div>',
    '  <div id="zb-menu-switch">切换账号…</div>',
    '  <div id="zb-menu-logout">退出登录</div>',
    '  <div class="zb-sep2"></div>',
    '  <div id="zb-menu-settings">客户端设置…</div>',
    '</div>'
  ].join('');
  (document.body || document.documentElement).appendChild(bar);

  function $ (id) { return document.getElementById(id); }
  function user () { try { return JSON.parse(localStorage.getItem('user') || 'null'); } catch (e) { return null; } }
  function loggedIn () { var u = user(); return !!(u && u.id) && !!localStorage.getItem('token'); }

  function familyName () {
    try {
      var el = document.querySelector('.topbar .logo');
      if (el && el.textContent.trim()) return el.textContent.trim();
    } catch (e) {}
    return '族谱';
  }

  function avatarText (u) {
    if (!u) return '?';
    var n = String(u.username || u.name || '?').trim();
    return n ? n.slice(0, 1).toUpperCase() : '?';
  }

  function paintAuth () {
    var on = loggedIn();
    $('zb-auth').textContent = on ? '退出' : '登录';
    $('zb-auth').title = on ? '退出登录' : '登录账号';
    var u = user();
    var av = $('zb-avatar');
    if (on) {
      if (u.avatar || u.avatar_url) av.innerHTML = '<img src="' + (u.avatar || u.avatar_url) + '" alt="">';
      else av.textContent = avatarText(u);
      av.title = u.username + (u.role ? ' · ' + u.role : '');
      av.style.display = '';
      $('zb-menu-name').innerHTML = '<span>' + u.username + '</span><span class="zb-role">' + (u.role || '') + '</span>';
      $('zb-menu-logout').style.display = '';
    } else {
      av.textContent = '?';
      av.title = '未登录';
      av.style.display = 'none';
      $('zb-menu-name').textContent = '未登录';
      $('zb-menu-logout').style.display = 'none';
    }
  }

  // ── 登录 / 退出 ──
  $('zb-auth').addEventListener('click', function () {
    if (loggedIn()) {
      try { fetch('/api/auth/logout', { method: 'POST' }).catch(function () {}); } catch (e) {}
      try {
        localStorage.removeItem('token');
        localStorage.removeItem('user');
        localStorage.removeItem('local_guest');
        localStorage.removeItem('branchCtx');
      } catch (e) {}
      // 交给客户端：清配置里的 token、隐藏主窗、弹出原生登录窗
      if (api && api.logout) {
        api.logout();
      } else {
        location.href = '/login';
      }
    } else {
      if (api && api.showLogin) api.showLogin();
      else location.href = '/login';
    }
  });

  // ── 账号菜单 ──
  $('zb-avatar').addEventListener('click', function (e) {
    e.stopPropagation();
    var m = $('zb-user-menu');
    var r = this.getBoundingClientRect();
    m.style.left = Math.max(8, r.right - 176) + 'px';
    m.style.top = (r.bottom + 6) + 'px';
    m.classList.toggle('show');
  });
  document.addEventListener('click', function () { $('zb-user-menu').classList.remove('show'); });
  $('zb-menu-switch').addEventListener('click', function () { if (api && api.showLogin) api.showLogin(); });
  $('zb-menu-settings').addEventListener('click', function () { if (api && api.openSettings) api.openSettings(); });
  $('zb-menu-logout').addEventListener('click', function () {
    $('zb-auth').click();
  });

  $('zb-settings').addEventListener('click', function () { if (api && api.openSettings) api.openSettings(); });

  // ── 房支切换 ──
  function branchUid () { var u = user(); return u && u.id ? Number(u.id) : 0; }

  function readCtx () {
    var uid = branchUid();
    // 优先读该账号自己的记录（网页端就是这么存的）
    if (uid) {
      try {
        var own = JSON.parse(localStorage.getItem('branchCtx:u' + uid) || 'null');
        if (own && typeof own.current !== 'undefined') return own;
      } catch (e) {}
    }
    try { return JSON.parse(localStorage.getItem('branchCtx') || 'null') || {}; } catch (e) { return {}; }
  }

  function saveCtx (current, includeChildren) {
    var uid = branchUid();
    try {
      localStorage.setItem('branchCtx', JSON.stringify({ current: current, includeChildren: includeChildren, uid: uid }));
      if (uid) {
        localStorage.setItem('branchCtx:u' + uid, JSON.stringify({
          v: 2, current: current, includeChildren: includeChildren, picked: true
        }));
      }
    } catch (e) {}
  }

  async function loadBranches () {
    try {
      var token = localStorage.getItem('token') || '';
      var res = await fetch('/api/branches', { headers: token ? { Authorization: 'Bearer ' + token } : {} });
      if (!res.ok) return [];
      var data = await res.json();
      var list = Array.isArray(data) ? data : (data.branches || data.items || []);
      return list.filter(function (b) { return b && b.id !== undefined; });
    } catch (e) { return []; }
  }

  function fillBranchSelect (list) {
    var sel = $('zb-branch');
    var ctx = readCtx();
    var opts = ['<option value="0">宗谱（全部）</option>'];
    list.forEach(function (b) {
      var level = Number(b.level || 1);
      var pad = new Array(Math.min(level, 4)).join('\u3000');
      opts.push('<option value="' + b.id + '">' + pad + (b.name || ('房支' + b.id)) + '</option>');
    });
    sel.innerHTML = opts.join('');
    sel.value = String(Number(ctx.current || 0));
    $('zb-inc').checked = ctx.includeChildren !== false;
    $('zb-center').style.display = (loggedIn() && list.length) ? 'flex' : 'none';
  }

  function switchBranch (current, includeChildren) {
    saveCtx(current, includeChildren);
    // 保留当前页面，只重挂数据
    var marker = 'zupu.branch.switching';
    try { sessionStorage.setItem(marker, String(current) + '|' + (includeChildren ? 1 : 0)); } catch (e) {}
    location.reload();
  }

  $('zb-branch').addEventListener('change', function () {
    switchBranch(Number(this.value || 0), $('zb-inc').checked);
  });
  $('zb-inc').addEventListener('change', function () {
    switchBranch(Number($('zb-branch').value || 0), this.checked);
  });

  // 切完后核对一次：若网页把值改回默认（没生效），再补写一次
  (function verifySwitch () {
    var marker = null;
    try { marker = sessionStorage.getItem('zupu.branch.switching'); } catch (e) {}
    if (!marker) return;
    try { sessionStorage.removeItem('zupu.branch.switching'); } catch (e) {}
    var parts = marker.split('|');
    var want = Number(parts[0] || 0);
    var inc = parts[1] === '1';
    setTimeout(function () {
      var ctx = readCtx();
      if (Number(ctx.current || 0) !== want) {
        saveCtx(want, inc);
      }
    }, 1200);
  })();

  // ── 启动 & 轮询 ──
  var branches = [];
  function refreshAll () {
    paintAuth();
    $('zb-family').textContent = familyName();
    loadBranches().then(function (list) {
      branches = list;
      fillBranchSelect(list);
    });
  }
  refreshAll();

  var lastToken = localStorage.getItem('token') || '';
  setInterval(function () {
    var now = localStorage.getItem('token') || '';
    if (now !== lastToken) {
      lastToken = now;
      refreshAll();
    } else {
      var f = familyName();
      if (f && $('zb-family').textContent !== f) $('zb-family').textContent = f;
    }
  }, 1500);
})();
