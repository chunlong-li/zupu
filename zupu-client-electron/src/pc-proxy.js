// 电脑端作为服务器：把手机发来的 HTTP 请求代理到电脑所连的服务端，并注入电脑的 token。
// 这样手机页面和 API 都来自电脑这一侧，天然使用电脑的登录态，不需要单独登录
// （后端是单会话，手机一旦自己登录就会把电脑顶下线）。
const http = require('http');
const https = require('https');

/** 生成注入到 HTML 里的小脚本：把电脑的登录态写进页面 localStorage */
/** 生成注入到 HTML 里的小脚本：确保页面使用电脑的登录态（本地 token 失效时自动换成电脑的） */
function buildInjectScript(token, user) {
  const T = JSON.stringify(String(token || ''));
  const U = JSON.stringify(user || null);
  const N = JSON.stringify((user && (user.username || user.name)) || '');
  const apply = 'localStorage.setItem("token",' + T + ');' +
                'localStorage.setItem("user",' + U + ');' +
                'localStorage.setItem("username",' + N + ');';
  // 本地已有 token 先校验；无效（例如上一轮残留的失效 token）就换成电脑的
  return '<script>(function(){try{' +
    'var cur=localStorage.getItem("token");' +
    'if(!cur){' + apply + 'return;}' +
    'fetch("/api/auth/check",{headers:{Authorization:"Bearer "+cur}}).then(function(r){' +
    '  if(!r.ok){' + apply + 'location.reload();}' +
    '}).catch(function(){' + apply + '});' +
    '}catch(e){}})();</script>';
}

function createPcProxy({ getTarget, getToken, getUser, onWrite, log }) {
  // 手机访问统计：0 次说明手机根本没连到电脑（还在用服务器地址）
  const stats = { count: 0, lastPath: '', lastMethod: '', lastAt: 0, lastIp: '' };

  const server = http.createServer((req, res) => {
    try {
      stats.count++;
      stats.lastPath = req.url || '';
      stats.lastMethod = req.method || '';
      stats.lastAt = Date.now();
      stats.lastIp = (req.socket && (req.socket.remoteAddress || '')) .replace('::ffff:', '') || '';
    } catch (e) {}
    let target;
    try {
      target = new URL(req.url, getTarget());
    } catch (e) {
      res.writeHead(502, { 'Content-Type': 'text/plain; charset=utf-8' });
      res.end('电脑端服务器地址无效');
      return;
    }

    // 退出：不能转发（后端 Logout 会清掉该账号的 token，把电脑一起登出）
    // 手机只清自己的 localStorage 即可，电脑端保持登录
    if (/^\/api\/auth\/logout$/i.test(target.pathname)) {
      res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
      res.end(JSON.stringify({ message: '已退出（电脑端保持登录）' }));
      return;
    }

    // 后端是单会话：手机这边登录会把电脑顶下线，然后双方都用失效 token → 死循环
    if (/^\/api\/auth\/login$/i.test(target.pathname)) {
      const body = JSON.stringify({
        error: '请在电脑上登录：这台电脑就是服务器，手机单独登录会把电脑顶下线，之后两边都会掉线'
      });
      res.writeHead(409, { 'Content-Type': 'application/json; charset=utf-8' });
      res.end(body);
      return;
    }

    const isHttps = target.protocol === 'https:';
    const lib = isHttps ? https : http;

    const headers = Object.assign({}, req.headers);
    delete headers['accept-encoding'];        // 让上游返回未压缩内容，避免编码不匹配
    headers.host = target.host;

    // 只在手机「没有身份」时才用电脑的 token，避免手机自己登录后又被旧 token 覆盖
    const token = (getToken() || '').trim();
    const incomingAuth = String(headers.authorization || headers.Authorization || '').trim();
    if (!incomingAuth) {
      if (token) headers.authorization = 'Bearer ' + token;
    }

    const opts = {
      method: req.method,
      hostname: target.hostname,
      port: target.port || (isHttps ? 443 : 80),
      path: target.pathname + target.search,
      headers,
      rejectUnauthorized: false
    };

    const upstream = lib.request(opts, (ur) => {
      const h = Object.assign({}, ur.headers);
      const ctype = String(h['content-type'] || '');
      delete h['content-encoding'];
      delete h['content-length'];
      delete h['transfer-encoding'];

      // HTML：缓冲后插入登录态脚本，页面一打开就是已登录
      if (/text\/html/i.test(ctype)) {
        const chunks = [];
        ur.on('data', (c) => chunks.push(c));
        ur.on('end', () => {
          let html = Buffer.concat(chunks).toString('utf8');
          const token = (getToken() || '').trim();
          if (token) {
            const inj = buildInjectScript(token, typeof getUser === 'function' ? getUser() : null);
            // 尽量插在 <head> 之后，保证早于业务脚本执行
            if (/<head[^>]*>/i.test(html)) html = html.replace(/<head([^>]*)>/i, (m) => m + inj);
            else html = inj + html;
          }
          const buf = Buffer.from(html, 'utf8');
          h['content-length'] = String(buf.length);
          res.writeHead(ur.statusCode || 502, h);
          res.end(buf);
        });
        ur.on('error', () => { try { res.end(); } catch (e) {} });
        return;
      }

      res.writeHead(ur.statusCode || 502, h);
      ur.pipe(res);

      // 写操作成功后通知本机页面刷新（电脑跟随手机的操作）
      if (onWrite && req.method !== 'GET' && req.method !== 'HEAD' &&
          (ur.statusCode || 500) < 400 && /\/api\//.test(target.pathname)) {
        try { onWrite(req.method, target.pathname); } catch (e) {}
      }
    });

    upstream.on('error', (e) => {
      try {
        res.writeHead(502, { 'Content-Type': 'text/plain; charset=utf-8' });
        res.end('连不上服务器：' + e.message);
      } catch (err) {}
      if (log) log('代理失败 ' + target.pathname + ' → ' + e.message);
    });

    req.pipe(upstream);
  });

  server.on('clientError', (err, socket) => {
    try { socket.destroy(); } catch (e) {}
  });

  server.zupuStats = stats;
  return server;
}

module.exports = { createPcProxy };
