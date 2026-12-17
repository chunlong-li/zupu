@echo off
rem 打包 Windows 安装包 + 静默更新用的 zip
rem 全程走国内镜像，缓存放在工作区内（避免 %LOCALAPPDATA% 写入受限）
setlocal

set ROOT=%~dp0..
set TOOLS=%~dp0..\..\_tools
set NODE=%TOOLS%\node
if not exist "%NODE%\node.exe" (
  echo 找不到便携版 Node：%NODE%
  echo 先把 Node 解压到 %TOOLS%\node
  exit /b 1
)

set PATH=%NODE%;%PATH%
set TEMP=%TOOLS%\tmp
set TMP=%TOOLS%\tmp
set LOCALAPPDATA=%TOOLS%\localappdata
set ELECTRON_CACHE=%TOOLS%\electron-cache
set electron_config_cache=%TOOLS%\electron-cache
set ELECTRON_BUILDER_CACHE=%TOOLS%\eb-cache

rem ── 国内镜像（必须，否则会卡在 GitHub）──
set ELECTRON_MIRROR=https://npmmirror.com/mirrors/electron/
set ELECTRON_BUILDER_BINARIES_MIRROR=https://npmmirror.com/mirrors/electron-builder-binaries/
set npm_config_registry=https://registry.npmmirror.com

rem 本机没有代码签名证书，跳过签名（同时避免反复下载 winCodeSign）
set CSC_IDENTITY_AUTO_DISCOVERY=false

if not exist "%TEMP%" mkdir "%TEMP%"
if not exist "%LOCALAPPDATA%" mkdir "%LOCALAPPDATA%"
if not exist "%ELECTRON_CACHE%" mkdir "%ELECTRON_CACHE%"
if not exist "%ELECTRON_BUILDER_CACHE%" mkdir "%ELECTRON_BUILDER_CACHE%"

cd /d "%ROOT%"
echo == 打包（nsis 安装包 + zip 静默更新包）...
call "%NODE%\npx.cmd" electron-builder --win nsis zip --config.win.signAndEditExecutable=false
if errorlevel 1 (
  echo 打包失败
  exit /b 1
)

echo.
echo == 产物
dir /b "%ROOT%\dist\*.exe" "%ROOT%\dist\*.zip" 2>nul
endlocal
