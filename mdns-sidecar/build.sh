#!/bin/bash
# 一键构建 mDNS 旁车镜像（在能跑 docker 的机器上执行）
set -e
cd "$(dirname "$0")"
docker build -t zupu-mdns:latest .
echo "✅ 镜像构建完成：zupu-mdns:latest"
echo "   起容器：docker compose up -d mdns"
