#!/bin/bash
# 一条命令给自己的 compose 加上 mDNS 旁车（不用手工改 yml）
# 用法：bash install-mdns.sh [compose文件或目录]   默认当前目录
set -e
TARGET="${1:-.}"
[ -d "$TARGET" ] && TARGET="$TARGET/docker-compose.yml"
[ -f "$TARGET" ] || { echo "找不到 compose 文件：$TARGET"; exit 1; }

DIR="$(cd "$(dirname "$TARGET")" && pwd)"
FILE="$(basename "$TARGET")"
SRC="/vol1/1000/开发/zupu/mdns-sidecar"

# 从 familytree 服务的 ports 里推断对外端口（"8888:8080" → 8888）
PORT=$(awk '/^[[:space:]]*- "?[0-9]+:[0-9]+"?/{print; exit}' "$TARGET" | grep -oE '[0-9]+:[0-9]+' | cut -d: -f1)
PORT=${PORT:-8888}
NAME="zupu-mdns-$(basename "$DIR")"

if grep -q '^  mdns:' "$TARGET"; then
  echo "已有 mdns 服务，跳过添加（端口用 $PORT）"
else
  cp -f "$TARGET" "$TARGET.bak-$(date +%m%d-%H%M)"
  python3 - "$TARGET" "$SRC" "$NAME" "$PORT" <<'PY'
import sys, io
p, src, name, port = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
s = io.open(p, encoding='utf-8').read()
block = f'''  mdns:
    build:
      context: {src}
    pull_policy: build
    container_name: {name}
    network_mode: host
    restart: unless-stopped
    volumes:
      - /run/dbus:/run/dbus
      - /var/run/avahi-daemon/socket:/var/run/avahi-daemon/socket
    environment:
      - ADVERTISE_NAME={name}
      - ADVERTISE_LABEL=族谱系统
      - ADVERTISE_PORT={port}
'''
    idx = s.find('\nnetworks:')
    s = (s[:idx] + '\n' + block + s[idx:]) if idx != -1 else (s.rstrip('\n') + '\n' + block)
io.open(p, 'w', encoding='utf-8').write(s)
print("已写入 mdns 服务（对外端口 %s）" % port)
PY
fi

cd "$DIR"
echo "正在重建 mdns 容器…"
docker compose -f "$FILE" up -d --build mdns
echo
echo "✅ 完成，验证："
echo "   docker ps | grep mdns"
echo "   avahi-browse -rt _zupu._tcp"
