const {contextBridge, ipcRenderer} = require('electron');
const {username, socket} = ipcRenderer.sendSync('desktop-settings');
contextBridge.exposeInMainWorld('ArcaneDesktop', {username, socket});
