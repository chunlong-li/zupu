#!/usr/bin/env bash
# 在 Linux（含 NAS）上打族谱客户端的 Linux 包
#
#   bash scripts/build-linux.sh              # AppImage + tar.gz
#   bash scripts/build-linux.sh --dir        # 只出解包目录（调试用）
#
set -euo pipefail

cd "$(dirname "$0")/.."

if ! command -v node >/dev/null 2>&1; then
  echo "需要 Node.js 18+：https://nodejs.org/" >&2
  exit 1
fi

echo "== Node $(node -v) / npm $(npm -v)"

# 国内网络建议走镜像，可用环境变量覆盖
export ELECTRON_MIRROR="${ELECTRON_MIRROR:-https://npmmirror.com/mirrors/electron/}"
export ELECTRON_BUILDER_BINARIES_MIRROR="${ELECTRON_BUILDER_BINARIES_MIRROR:-https://npmmirror.com/mirrors/electron-builder-binaries/}"

if [ ! -d node_modules ]; then
  echo "== 安装依赖"
  npm install --no-audit --no-fund
fi

# AppImage 打包需要 libfuse 或允许解包运行；缺少时 electron-builder 会自动回退
if [ "${1:-}" = "--dir" ]; then
  echo "== 打包（目录模式）"
  npx electron-builder --linux dir
else
  echo "== 打包 AppImage + tar.gz"
  npx electron-builder --linux AppImage tar.gz
fi

echo
echo "== 产物"
ls -lh dist/ 2>/dev/null || true
