// 被控端广播：让手机在「发现局域网设备」里能扫到这台电脑
// 用 UDP 广播（每 2 秒一次），同一网段的手机监听 47820 端口即可发现。
const dgram = require('dgram');
const os = require('os');

const DISCOVERY_PORT = 47820;

function broadcastTargets() {
  const out = new Set(['255.255.255.255']);
  try {
    for (const addrs of Object.values(os.networkInterfaces())) {
      for (const a of addrs || []) {
        if (a.family !== 'IPv4' || a.internal) continue;
        // 由地址和掩码算广播地址
        const ip = a.address.split('.').map(Number);
        const mask = (a.netmask || '255.255.255.0').split('.').map(Number);
        if (ip.length === 4 && mask.length === 4) {
          const b = ip.map((v, i) => (v & mask[i]) | (~mask[i] & 255));
          out.add(b.join('.'));
        }
      }
    }
  } catch (e) {}
  return [...out];
}

function lanIp() {
  try {
    for (const addrs of Object.values(os.networkInterfaces())) {
      for (const a of addrs || []) {
        if (a.family === 'IPv4' && !a.internal) return a.address;
      }
    }
  } catch (e) {}
  return '127.0.0.1';
}

class Discovery {
  constructor() {
    this.sock = null;
    this.timer = null;
    this.info = null;
  }

  get running() {
    return !!this.sock;
  }

  /** 开始广播：port 是被控端口，pin 只在首次配对时给，列表里不显示 */
  start({ port, name }) {
    this.stop();
    this.info = { port, name: name || os.hostname(), ip: lanIp() };
    try {
      const sock = dgram.createSocket({ type: 'udp4', reuseAddr: true });
      sock.on('error', (e) => {
        console.warn('[discovery] 广播失败', e.message);
        this.stop();
      });
      sock.bind(() => {
        try { sock.setBroadcast(true); } catch (e) {}
      });
      this.sock = sock;
      const payload = () => Buffer.from(JSON.stringify({
        app: 'zupu',
        role: 'remote',
        proto: 1,
        name: this.info.name,
        host: this.info.ip,
        port: this.info.port
      }), 'utf8');
      const send = () => {
        if (!this.sock) return;
        const buf = payload();
        for (const target of broadcastTargets()) {
          try { sock.send(buf, 0, buf.length, DISCOVERY_PORT, target); } catch (e) {}
        }
      };
      send();
      this.timer = setInterval(send, 2000);
      console.log('[discovery] 正在广播被控端 ' + this.info.ip + ':' + port);
    } catch (e) {
      console.warn('[discovery] 启动失败', e.message);
    }
  }

  stop() {
    if (this.timer) { clearInterval(this.timer); this.timer = null; }
    if (this.sock) {
      try { this.sock.close(); } catch (e) {}
      this.sock = null;
    }
  }
}

module.exports = { Discovery, DISCOVERY_PORT };
