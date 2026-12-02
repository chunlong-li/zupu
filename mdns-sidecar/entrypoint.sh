#!/bin/sh
# 两种运行环境都能用：
#  1) 宿主机已有 avahi（飞牛/群晖/装了 avahi 的 Linux）→ 借它的 dbus 发布，不抢占 5353；
#  2) 宿主机没有 avahi → 容器内自己起 dbus + avahi-daemon 发布。
# 注意：发布失败**不能退出**，否则 docker 会判定容器崩溃、无限重启。
set -u

NAME="${ADVERTISE_NAME:-zupu}"
LABEL="${ADVERTISE_LABEL:-族谱系统}"
PORT="${ADVERTISE_PORT:-8888}"
PATH_TXT="${ADVERTISE_PATH:-/}"
VERSION="${ADVERTISE_VERSION:-}"

# 服务名只留 ASCII 安全字符（avahi 不允许中文，会被替换成下划线）
NAME=$(echo "$NAME" | tr -cd 'A-Za-z0-9._-')
[ -n "$NAME" ] || NAME=zupu
INSTANCE="$NAME-$PORT"

publish_loop() {
  while true; do
    echo "[mdns] 发布：$INSTANCE  $LABEL  $PORT"
    if [ -n "$VERSION" ]; then
      avahi-publish-service "$INSTANCE" "_zupu._tcp" "$PORT" \
        "path=$PATH_TXT" "app=zupu" "name=$LABEL" "version=$VERSION"
    else
      avahi-publish-service "$INSTANCE" "_zupu._tcp" "$PORT" \
        "path=$PATH_TXT" "app=zupu" "name=$LABEL"
    fi
    echo "[mdns] 发布进程退出（$?），3 秒后重试"
    sleep 3
  done
}

if [ -S /var/run/avahi-daemon/socket ] && avahi-browse -a -t >/dev/null 2>&1; then
  echo "[mdns] 使用宿主机 avahi 发布"
  publish_loop
fi

echo "[mdns] 宿主机无 avahi，容器内自启 dbus + avahi-daemon"
mkdir -p /run/dbus /var/run/dbus
dbus-daemon --system --fork 2>/dev/null || true
avahi-daemon --no-drop-root --no-chroot -D 2>/dev/null || avahi-daemon -D 2>/dev/null || true
sleep 1
publish_loop
