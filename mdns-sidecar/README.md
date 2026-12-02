# mDNS 旁车（zupu-mdns）

把族谱服务通过 **mDNS/Bonjour** 广播到局域网，手机 App（以及任何支持 mDNS 的设备）能直接发现，
**不需要 UDP 端口映射、不需要宿主机开机脚本**。

## 两种运行环境（自动判断，无需配置）

| 宿主机 | 行为 |
|---|---|
| **飞牛 / 群晖 / 已装 avahi 的 Linux** | 挂载宿主机 avahi 的 dbus socket → 直接借它发布，**不抢占 5353**（不影响宿主机已有的 mDNS） |
| **裸 Docker / Windows / 未装 avahi** | 容器内自启 `dbus` + `avahi-daemon` → 自己发布（host 网络下多播能出网卡） |

两种都**不需要用户执行任何开机命令**，`docker compose up -d` 即生效。

## 为什么单独一个容器

mDNS 是多播，Docker 默认 bridge 网络不转发多播。让**整个族谱容器**用 host 网络会削弱隔离
（进程绑多少端口就暴露多少）。所以只让这个「只广播」的小旁车用 host 网络，主应用保持 bridge。

## 一条命令安装（推荐）

```bash
bash /vol1/1000/开发/zupu/mdns-sidecar/install-mdns.sh /vol1/1000/Docker/prod
```

脚本会自动：读出该实例的对外端口 → 往 `docker-compose.yml` 追加 `mdns` 服务（已存在则跳过、改前备份）→ 执行 `docker compose up -d --build mdns`。

## 构建

```bash
cd /vol1/1000/开发/zupu/mdns-sidecar
CGO_ENABLED=0 GOOS=linux go build -ldflags '-s -w' -o zupu-mdns .
docker build -t zupu-mdns:latest .
```

## 使用（compose 片段）

```yaml
services:
  familytree:
    # 保持原来的 bridge + ports 映射，不动
    ports: ["8888:8080"]

  mdns:
    image: zupu-mdns:latest
    container_name: zupu-mdns
    network_mode: host          # 只有它用 host（多播需要）
    restart: unless-stopped
    environment:
      - ADVERTISE_NAME=李氏家族·族谱
      - ADVERTISE_PORT=8888     # 对外端口（不是容器内的 8080）
      - ADVERTISE_VERSION=1.3.16
```

同一台机器跑多个实例时，起多个 mdns 容器，`ADVERTISE_PORT` 各填自己的对外端口即可。

## 环境变量

| 变量 | 默认 | 说明 |
|---|---|---|
| `ADVERTISE_NAME` | 族谱系统 | 手机上显示的名称 |
| `ADVERTISE_PORT` | 8888 | **对外**端口 |
| `ADVERTISE_HOST` | 自动 | 指定广播的 IP（多网卡时可固定） |
| `ADVERTISE_VERSION` | 空 | 版本号，写进 TXT 记录 |
| `ADVERTISE_PATH` | `/` | 访问路径 |

## 验证

```bash
avahi-browse -rt _zupu._tcp
# 应该能看到 hostname / address / port
```
