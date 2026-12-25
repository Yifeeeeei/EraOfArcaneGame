const {app, BrowserWindow, protocol, net, ipcMain, safeStorage, shell, dialog, session} = require('electron');
const {pathToFileURL} = require('node:url');
const path = require('node:path');
const {endpoint} = require('./endpoint.cjs');
const Account = require('./session.cjs');

const base = 'arcane://client/';
const assets = path.join(__dirname, 'web');
const smoke = !app.isPackaged && process.argv.includes('--smoke');
if (smoke) app.setPath('userData',require('node:fs').mkdtempSync(path.join(app.getPath('temp'),'arcane-smoke-')));
protocol.registerSchemesAsPrivileged([{
  scheme:'arcane', privileges:{standard:true,secure:true,supportFetchAPI:true,stream:true}
}]);

async function start() {
  if (!await safeStorage.isAsyncEncryptionAvailable()) throw new Error('系统凭据保护不可用');
  const dir = app.getPath('userData');
  const origin = await endpoint(dir);
  const account = new Account(origin,dir,safeStorage);
  const socket = origin.replace('https:', 'wss:');
  await account.restore();
  ipcMain.on('desktop-settings',event=>{
    if (event.senderFrame.url.startsWith(base)) {
      event.returnValue = {socket,username:account.current?.username || 'signed-out'};
    }
  });
  protocol.handle('arcane',async req=>{
    try {
      const url = new URL(req.url);
      if (!req.url.startsWith(base)) return new Response(null,{status:403});
      if (url.pathname.startsWith('/api/')) return await account.api(req,url);
      const file = path.resolve(assets, '.' + decodeURIComponent(url.pathname === '/' ? '/index.html' : url.pathname));
      if (!file.startsWith(assets + path.sep)) return new Response(null,{status:403});
      const response = await net.fetch(pathToFileURL(file).href);
      const headers = new Headers(response.headers);
      headers.set('Content-Security-Policy', "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https://dtiy3vyx7mglh.cloudfront.net; connect-src 'self' "+socket+"; media-src 'self' blob: data:; object-src 'none'; frame-src 'none'; base-uri 'none'");
      return new Response(response.body,{headers,status:response.status});
    } catch {
      return Response.json({error:'无法连接游戏服务，请稍后重试'}, {status:503});
    }
  });
  const web = session.defaultSession;
  web.setPermissionRequestHandler((_wc,_permission,cb)=>cb(false));
  web.setPermissionCheckHandler(()=>false);
  web.webRequest.onBeforeSendHeaders({urls:[socket+'/ws*']},(details,done)=>{
    if (details.resourceType!=='webSocket' || new URL(details.url).pathname!=='/ws' || !account.current?.cookie) {
      return done({cancel:true});
    }
    const headers = details.requestHeaders;
    for (const name of Object.keys(headers)) {
      if (['origin','cookie'].includes(name.toLowerCase())) delete headers[name];
    }
    headers.Origin=origin;
    headers.Cookie=account.current.cookie;
    done({requestHeaders:headers});
  });
  const win = new BrowserWindow({
    icon: path.join(__dirname, 'app-icon.png'),
    width:1440,height:920,minWidth:960,minHeight:620,backgroundColor:'#161719',title:'奥术纪元',
    show:!smoke, autoHideMenuBar:true,webPreferences:{preload:path.join(__dirname,'preload.cjs'), sandbox:true,contextIsolation:true,nodeIntegration:false}
  });
  win.webContents.on('will-navigate',(event,url)=>{if(!url.startsWith(base))event.preventDefault()});
  win.webContents.setWindowOpenHandler(({url})=>{
    if(url==='https://yifeeeeei.github.io/EraOfArcane/world/')shell.openExternal(url);
    return {action:'deny'};
  });
  await win.loadURL(base+(account.current?'':'login.html'));
  if (app.isPackaged) require('./updater.cjs').startUpdates(win);
  if(smoke) {
    await require('./electron-smoke.cjs')(win,account);
    app.exit(0);
  }
}

if (!app.requestSingleInstanceLock()) app.quit();
else {
  app.on('second-instance',()=>{const win=BrowserWindow.getAllWindows()[0];if(win){win.restore();win.focus()}});
  app.on('window-all-closed',()=>app.quit());
  app.whenReady().then(start).catch(err=>{
    if(smoke){console.error(err.message);app.exit(1);return}
    dialog.showErrorBox('奥术纪元','启动失败，请检查网络后重试。\n'+err.message);
    app.quit();
  });
}
