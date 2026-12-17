// 登录窗专用的预加载脚本：只暴露登录所需的最小接口
const { contextBridge, ipcRenderer } = require('electron');

const versionArg = process.argv.find((a) => a.startsWith('--zupu-client-version='));
const version = versionArg ? versionArg.split('=')[1] : '';

contextBridge.exposeInMainWorld('zupuLogin', {
  version,
  getInfo: () => ipcRenderer.invoke('auth:info'),
  login: (form) => ipcRenderer.invoke('auth:login', form),
  useSaved: (server) => ipcRenderer.invoke('auth:useSaved', server),
  openSettings: () => ipcRenderer.send('settings:open'),
  quit: () => ipcRenderer.send('auth:quit')
});
