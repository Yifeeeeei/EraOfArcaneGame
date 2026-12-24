const {safeStorage,net,app} = require('electron');
const {randomBytes} = require('node:crypto');
const assert = require('node:assert/strict');
const Account = require('./session.cjs');

module.exports = async function smoke(win,account) {
  assert.equal(win.webContents.getTitle(),'奥术纪元 · 登录');
  const username = 'smoke_' + randomBytes(6).toString('hex');
  const password = randomBytes(24).toString('hex');
  const response = await net.fetch('arcane://client/api/account/register',{
    method:'POST',body:JSON.stringify({username,password})
  });
  assert.equal(response.status,200);
  assert.deepEqual(await response.json(),{username,guest:false});
  const restored = new Account(account.origin,app.getPath('userData'),safeStorage);
  await restored.restore();
  assert.equal(restored.current.username,username);
  await account.restore();
  const me = await net.fetch('arcane://client/api/account/me');
  assert.equal((await me.json()).username,username);
  await win.loadURL('arcane://client/');
  assert.equal(win.webContents.getTitle(),'奥术纪元 · 大厅');
  const room = await net.fetch('arcane://client/api/room/create',{method:'POST',body:'{}'});
  const {room_id} = await room.json();
  const deck = require('node:fs').readFileSync(require('node:path').join(__dirname,'../server/api/ws_test.go'),'utf8').match(/const testDeckCode = "([^"]+)"/)[1];
  const result = await win.webContents.executeJavaScript(`new Promise((resolve,reject)=>{
    const ws=new WebSocket(ArcaneDesktop.socket+'/ws?join=frame&room=${room_id}');
    ws.onopen=()=>ws.send(JSON.stringify({type:'join',player_name:'smoke',player_id:'test',deck_code:${JSON.stringify(deck)}}));
    ws.onmessage=e=>{ws.close();resolve(JSON.parse(e.data).type)};
    ws.onerror=()=>reject(new Error('WebSocket connection failed'));
  })`);
  assert.equal(result,'joined');
  assert.equal((await account.logout()).status,200);
  console.log('Electron: built-in pages, encrypted restart and logout OK');
};
