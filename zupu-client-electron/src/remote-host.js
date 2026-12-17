// 被控端：局域网同步服务（WebSocket）
//
// 职责很轻：持有配对码、记住"当前在哪一页"、把一端发来的操作转发给其他端。
// 不做屏幕串流、不注入输入。

const { EventEmitter } = require('events');
const { WebSocketServer } = require('ws');

const MAX_CONTROLLERS = 3;

class RemoteHost extends EventEmitter {
  constructor() {
    super();
    this.wss = null;
    this.port = 0;
    this.pin = '';
    this.state = { path: '/' };
    this.clients = new Set();
    // 最近一次连接尝试，用于界面诊断
    this.lastAttempt = null;
  }

  get running() {
    return !!this.wss;
  }

  get clientCount() {
    return this.clients.size;
  }

  start({ port, pin, serverUrl, token, user, httpServer }) {
    if (this.wss) this.stop();
    this.port = port;
    this.pin = pin;
    this.serverUrl = serverUrl || '';
    this.token = token || '';
    this.user = user || null;

    return new Promise((resolve, reject) => {
      // 有现成的 HTTP 服务器就共用端口（手机只连一个地址，页面和同步都走它）
      const wss = httpServer
        ? new WebSocketServer({ server: httpServer })
        : new WebSocketServer({ port, host: '0.0.0.0' });
      let settled = false;

      const markReady = () => {
        this.wss = wss;
        settled = true;
        // 死连接回收：手机刷新/切后台时 TCP 可能不立刻关，久了会占满 3 个名额
        this.reaper = setInterval(() => {
          const now = Date.now();
          for (const ws of [...this.clients]) {
            if (ws.lastSeen && now - ws.lastSeen > 90000) {
              try { ws.terminate(); } catch (e) {}
              this.clients.delete(ws);
              this.emit('log', '回收空闲连接');
            }
          }
          this.emit('presence', this.clientCount);
        }, 30000);
        resolve({ port, pin });
      };
      if (httpServer) {
        markReady();
      } else {
        wss.on('listening', markReady);
      }

      wss.on('error', (err) => {
        if (!settled) {
          settled = true;
          reject(err);
        } else {
          this.emit('log', '同步服务错误：' + err.message);
        }
      });

      wss.on('connection', (ws, req) => {
        const ip = (req.socket.remoteAddress || '').replace('::ffff:', '');
        let authed = false;

        const reject = (reason) => {
          this.lastAttempt = { time: Date.now(), ip, result: reason };
          console.log('[remote] 拒绝连接 ' + ip + ' → ' + reason);
          try { ws.send(JSON.stringify({ type: 'auth_fail', reason })); } catch (e) {}
          try { ws.close(); } catch (e) {}
        };

        const timer = setTimeout(() => { if (!authed) reject('timeout'); }, 10000);
        ws.lastSeen = Date.now();

        ws.on('message', (raw) => {
          let msg;
          try { msg = JSON.parse(raw.toString()); } catch (e) { return; }

          if (!authed) {
            if (msg.type !== 'hello') return reject('hello required');
            if (String(msg.pin || '') !== String(this.pin)) return reject('pin');
            // 同一台手机刷新 → 先踢掉它的旧连接，避免占满名额
            const deviceId = String(msg.deviceId || '');
            if (deviceId) {
              for (const old of [...this.clients]) {
                if (old.deviceId === deviceId) {
                  try { old.close(4001, 'replaced'); } catch (e) {}
                  this.clients.delete(old);
                }
              }
            }
            if (this.clients.size >= MAX_CONTROLLERS) {
              this.lastAttempt = { time: Date.now(), ip, result: 'busy' };
              return reject('busy');
            }

            authed = true;
            ws.deviceId = deviceId;
            ws.hasOwnAuth = false;
            clearTimeout(timer);
            this.clients.add(ws);
            this.lastAttempt = { time: Date.now(), ip, result: 'ok', device: String(msg.device || '') };
            this.emit('log', `控制端已连接 ${ip}`);

            const controllerOrigin = String(msg.origin || '');
            try {
              ws.send(JSON.stringify({
                type: 'welcome',
                proto: 1,
                state: this.state,
                server: this.serverUrl,          // 被控端的服务器地址，控制端要切过来
                host: { name: require('os').hostname(), os: process.platform }
              }));
            } catch (e) {}

            // 控制端已经和被控端同一个服务器 → 把本机登录身份推过去（手机端一般没有这里的账号）
            try {
              if (this.token && controllerOrigin && this.serverUrl && !ws.hasOwnAuth &&
                  controllerOrigin === new URL(this.serverUrl).origin) {
                ws.send(JSON.stringify({ type: 'auth-host', token: this.token, user: this.user }));
              }
            } catch (e) {}
            this.emit('presence', this.clientCount);
            return;
          }

          ws.lastSeen = Date.now();
          switch (msg.type) {
            case 'ping':
              try { ws.send(JSON.stringify({ type: 'pong', ts: msg.ts })); } catch (e) {}
              break;

            case 'navigate':
              // 注意：不在这里记录 state —— 控制端请求的路径可能被前端重定向，
              // 真正的当前页面由本机页面回报（applyLocal）。
              this.broadcast(msg, ws);
              this.emit('action', { type: 'navigate', path: msg.path });
              break;

            case 'mutate':
              this.broadcast(msg, ws);
              break;

            case 'auth':
              // 控制端自带登录身份 → 不要再把本机身份推回去（否则互相覆盖）
              ws.hasOwnAuth = true;
              // 控制端的登录身份，只给本机页面用，不转发给其他控制端
              this.emit('auth', msg);
              break;

            case 'sync-request':
              try { ws.send(JSON.stringify({ type: 'navigate', path: this.state.path })); } catch (e) {}
              break;
          }
        });

        ws.on('close', () => {
          clearTimeout(timer);
          if (authed) {
            this.clients.delete(ws);
            this.emit('presence', this.clientCount);
            this.emit('log', `控制端断开 ${ip}`);
          }
        });

        ws.on('error', () => {});
      });
    });
  }

  /** 本机页面发来的操作 → 记住路径并转发给所有控制端 */
  applyLocal(action) {
    if (!action) return;
    if (action.type === 'navigate' && action.path) this.state = { path: action.path };
    this.broadcast(action, null);
  }

  broadcast(msg, except) {
    const payload = JSON.stringify(msg);
    for (const ws of this.clients) {
      if (ws === except) continue;
      if (ws.readyState !== 1) continue;
      try { ws.send(payload); } catch (e) {}
    }
  }

  stop() {
    if (this.reaper) { clearInterval(this.reaper); this.reaper = null; }
    if (!this.wss) return;
    for (const ws of this.clients) {
      try { ws.close(); } catch (e) {}
    }
    this.clients.clear();
    try { this.wss.close(); } catch (e) {}
    this.wss = null;
    this.emit('presence', 0);
  }
}

module.exports = { RemoteHost };
