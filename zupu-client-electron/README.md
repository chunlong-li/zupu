# 族谱客户端 · Electron 版

族谱系统的跨平台桌面客户端。用 **Electron 外壳** 加载服务器上的网页应用，
Windows / Linux 同一套代码，不含任何原生自绘界面。

> 与旧的 Windows 客户端（`windows-client/`，WinForms + CefSharp + 自绘侧栏/顶栏）的区别：
> 那一版为了"像桌面软件"重写了整套侧栏、顶栏、设置界面（约 3100 行 UI）；
> 这一版直接用网页自己的界面，外壳只负责窗口、连接、自启、托盘、更新。

## 功能

| 功能 | 实现 |
|---|---|
| 打开客户端 | 等服务器 `/health` 就绪（最多 90 秒）后加载网页 |
| 连接设置 | 连不上时自动显示设置页：服务器地址 + 测试连接 + 自启/托盘开关 |
| 开机自启 | Linux 写 `~/.config/autostart/zupu-client.desktop`；Windows 写 `HKCU\...\Run` |
| 关闭行为 | 默认最小化到托盘（`closeToTray` 可关） |
| 检查更新 | 拉取 `Client/latest.json`，逐段比较版本，弹窗提供下载 |
| 外链 | 一律用系统浏览器打开，不在客户端内新开窗口 |
| 单实例 | 第二次启动会激活已有窗口 |

网页里可以通过 `window.zupuClient` 判断自己运行在桌面客户端中：

```js
if (window.zupuClient?.isDesktop) {
  // 例如隐藏网页自带顶栏，交给窗口标题栏
}
```

暴露的 API：`getConfig / saveConfig / connect / testConnection / checkUpdate /
openExternal / reload / quit / onBootStatus`。

## 开发运行

需要 Node.js 18+（本项目用 Node 26 验证）。

```bash
npm install
npm start                 # 打开客户端
npm start -- --server http://192.168.1.190:8080   # 临时指定服务器
npm start -- --autostart-launch                    # 模拟开机自启（不主动弹窗）
```

配置文件位置（Electron 的 `userData`）：

- Windows：`%APPDATA%\zupu-client\config.json`
- Linux：`~/.config/zupu-client/config.json`

```json
{ "serverUrl": "http://192.168.1.190:8080", "closeToTray": true }
```

## 打包

```bash
# Linux：AppImage + tar.gz（需要在 Linux 上跑，或 Docker）
npm run pack:linux

# Windows：NSIS 安装包
npm run pack:win
```

**在 NAS（Linux）上打 Linux 包**：

```bash
bash scripts/build-linux.sh          # 自动装依赖 → 出 AppImage/tar.gz 到 dist/
```

产物文件名由 `package.json` 的 `build.artifactName` 决定：
`ZupuClient-1.2.0-linux-x64.AppImage`。

## 版本号

`package.json` 里：

- `version`：三段正式版号（Electron/构建工具要求 semver，只能是 `1.2.0`）；
- `zupuBuild`：完整测试版号（`1.2.0.1114.1`），界面显示和更新比较用它。

## 目录

```
zupu-client-electron/
├── package.json          应用与打包配置（electron-builder 配置内嵌）
├── src/
│   ├── main.js           主进程：窗口、连接、自启、托盘、更新
│   ├── preload.js        contextBridge 暴露 window.zupuClient
│   ├── loading.html      启动等待页
│   └── setup.html        连接设置页
├── assets/icon.png       图标（从 windows-client/app.ico 提取）
└── scripts/build-linux.sh
```

## 已知限制（v0.1）

- 更新目前是"检查 + 跳转下载"，还没做应用内自动替换（Linux 上可比 Windows 简单：
  下载 AppImage → 原子替换 → 重启）；
- 服务端一键安装（旧客户端里的 `ServerInstaller`）还没移植，目前提示用户手动装；
- Linux 托盘依赖桌面环境的 AppIndicator 支持（GNOME 需要装扩展），失败时自动降级为普通窗口。

## 局域网同步（电脑被控 + 安卓控制）

被控端（Windows/Linux 客户端）打开「允许被控」，安卓/平板用浏览器或 WebView 打开
下面的地址，两端就共用同一份界面状态：**谁在哪一页、谁改了什么，彼此立即跟上**。

```
http://<服务器IP>:8080/?zupu-remote=<电脑IP>:47810&pin=<6位配对码>
```

地址和配对码在客户端的「连接设置 → 允许被控」里直接列出，端口默认 `47810`。

- 同步内容：**页面跳转**（含详情页、返回）、**数据改动**（增删改后另一端自动刷新）
- 不同步：表单里正在输入但没提交的草稿（避免两边光标打架）
- 不传画面、不注入鼠标键盘，只走局域网，不经过服务器
- 安卓端不需要装第二套 UI：WebView 指向同一前端，横屏即是电脑上的布局

实现见 `src/bridge.js`（注入页面的桥接脚本，两端共用）和 `src/remote-host.js`（被控端的
WebSocket 服务），协议见 `docs/remote-sync-protocol.md`。

### 本机自测

```bash
# A：被控端（配置里 allowRemote=true，或界面上打开开关）
npm start

# B：控制端（同一台机器模拟安卓）
npm start -- --server "http://192.168.1.190:8080/?zupu-remote=127.0.0.1:47810&pin=123456"
```

两个实例同时跑需要 `ZUPU_ALLOW_MULTI=1`（否则单实例锁会关掉第二个）。

## 局域网同步的自测结果（2026-11-14）

| 方向 | 操作 | 结果 |
|---|---|---|
| 控制端 → 被控端 | WS 客户端发 `navigate /members` | 被控端页面跟着跳 ✓ |
| 被控端 → 控制端 | 在被控端点「登录」 | 控制端同步到登录页 ✓ |
| 连接时对齐 | 控制端连上后收到 `welcome.state` | 直接落在被控端当前页面 ✓ |

### 读写角色

| 角色 | 能否改数据 | 行为 |
|---|---|---|
| 控制端（安卓/平板） | ✅ 可以 | 修改后不广播给被控端，被控端只是刷新 |
| 被控端（电脑） | ❌ 只读 | 控制端在线时，本机写请求被拦截并提示「被控端只读」 |

控制端断开后，电脑立即恢复可写。

### 身份：连上后使用手机端的身份

电脑不用先登录。手机连上电脑后会自动把自己的登录态（token/user）推过去，
电脑随即切换成手机的身份并刷新；手机断开后电脑还原成本机原本身份。

- 手机未登录时不推身份，电脑保持自己的登录态；
- 身份只从通过配对码校验的连接接收，且不会转发给其他控制端；
- Android 端由 `MainActivity` 在 `onPageFinished` 注入 `assets/zupu-sync.js`（即同一份 bridge.js）。
