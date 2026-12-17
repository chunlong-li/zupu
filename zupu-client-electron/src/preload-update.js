// 更新窗专用预加载
const { contextBridge, ipcRenderer } = require('electron');

contextBridge.exposeInMainWorld('zupuUpdate', {
  onProgress: (cb) => {
    if (typeof cb !== 'function') return () => {};
    const handler = (_e, p) => cb(p);
    ipcRenderer.on('update:progress', handler);
    return () => ipcRenderer.removeListener('update:progress', handler);
  },
  close: () => ipcRenderer.send('update:close')
});
