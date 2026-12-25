const fs = require('node:fs');
const path = require('node:path');
const {spawn} = require('node:child_process');
const {setTimeout: delay} = require('node:timers/promises');
const {app, dialog, Menu, MenuItem} = require('electron');
const {check, download} = require('./updates.cjs');

const windows = process.platform === 'win32';

// A ZIP may have been extracted directly onto the desktop. Never move a
// directory containing personal files, or an installation with links.
function windowsFolder(exe) {
  const dir = path.dirname(exe);
  const files = new Set([
    'EraOfArcane.exe','chrome_100_percent.pak','chrome_200_percent.pak',
    'd3dcompiler_47.dll','dxcompiler.dll','dxil.dll','electron_wer.dll','ffmpeg.dll',
    'icudtl.dat','libEGL.dll','libGLESv2.dll','LICENSE','LICENSES.chromium.html',
    'resources.pak','snapshot_blob.bin','v8_context_snapshot.bin','version',
    'vk_swiftshader_icd.json','vk_swiftshader.dll','vulkan-1.dll'
  ]);
  const entries = fs.readdirSync(dir,{withFileTypes:true});
  if (path.basename(exe) !== 'EraOfArcane.exe' || entries.some(e =>
    e.isDirectory() ? !['locales','resources'].includes(e.name) : !e.isFile() || !files.has(e.name)))
    throw new Error('请先把客户端放在独立文件夹中');
  for (const name of ['locales','resources']) {
    if (fs.readdirSync(path.join(dir,name),{withFileTypes:true}).some(e =>
      !e.isFile() || (name === 'resources' ? e.name !== 'app.asar' : !e.name.endsWith('.pak'))))
      throw new Error('客户端文件夹包含额外文件，请先移出');
  }
  return dir;
}

async function install(release, archive, win) {
  const exe = app.getPath('exe');
  const dir = windows ? windowsFolder(exe) : path.resolve(exe,'../../..');
  if (!windows && !dir.endsWith('.app')) throw new Error('请从应用程序文件夹启动客户端');
  const parent = path.dirname(dir);
  const stage = fs.mkdtempSync(path.join(parent,'.arcane-update-'));
  const script = 'install-update.' + (windows ? 'ps1' : 'sh');
  const helper = path.join(stage,script);
  fs.copyFileSync(path.join(__dirname,script),helper);
  const command = windows ? path.join(process.env.SystemRoot,'System32','WindowsPowerShell','v1.0','powershell.exe') : '/bin/sh';
  const args = windows ? ['-NoProfile','-NonInteractive','-ExecutionPolicy','Bypass','-File'] : [];
  const child = spawn(command,[...args,helper,String(process.pid),dir,stage,archive,release.sha256],{
    cwd:stage,detached:true,windowsHide:true,stdio:'ignore'
  });
  let stopped = false;
  child.on('error',()=>{stopped=true});
  child.on('exit',()=>{stopped=true});
  const deadline = Date.now() + 5*60*1000;
  while (!stopped && Date.now() < deadline && !fs.existsSync(path.join(stage,'ready'))) await delay(200);
  if (stopped || Date.now() >= deadline) {
    child.kill();
    throw new Error('无法准备更新，请检查安装目录权限');
  }
  if (!inLobby(win)) {
    child.kill();
    return;
  }
  child.unref();
  app.quit();
}

function inLobby(win) {
  return !win.isDestroyed() && ['/', '/index.html', '/login.html'].includes(new URL(win.webContents.getURL()).pathname);
}

function startUpdates(win) {
  let checking = false;
  let ready;
  let prompted = false;
  let installing = false;
  async function offer(manual) {
    if (!ready || !inLobby(win) || installing || (prompted && !manual)) return;
    prompted = true;
    installing = true;
    try {
      const {response} = await dialog.showMessageBox(win,{
        title:'奥术纪元', message:'客户端 ' + ready.release.version + ' 已下载',
        detail:'重启后将自动安装更新。', buttons:['重启并更新','稍后'], cancelId:1, defaultId:0
      });
      if (response === 0 && inLobby(win)) await install(ready.release, ready.archive, win);
    } catch (err) {
      dialog.showErrorBox('更新失败',err.message);
    } finally {
      installing = false;
    }
  }
  async function refresh(manual) {
    if (!inLobby(win) && manual) return;
    if (checking) {
      if (manual) dialog.showMessageBox(win,{message:'正在检查或下载更新，完成后会在大厅提示。'});
      return;
    }
    if (ready) return offer(manual);
    checking = true;
    try {
      const release = await check(app.getVersion());
      if (release) {
        const archive = await download(release,path.join(app.getPath('userData'),'updates'));
        ready = {archive,release};
        await offer(manual);
      } else if (manual) {
        await dialog.showMessageBox(win,{message:'当前版本 ' + app.getVersion() + '，暂无可用更新。'});
      }
    } catch (err) {
      if (manual && !win.isDestroyed()) dialog.showErrorBox('检查更新失败',err.message);
    } finally {
      checking = false;
    }
  }
  const menu = Menu.getApplicationMenu() || new Menu();
  menu.append(new MenuItem({label:'更新',submenu:[
    {label:'检查更新',accelerator:'CmdOrCtrl+Shift+U',click:()=>refresh(true)}
  ]}));
  Menu.setApplicationMenu(menu);
  win.webContents.on('did-finish-load',()=>offer(false));
  refresh(false);
}

module.exports = {startUpdates};
