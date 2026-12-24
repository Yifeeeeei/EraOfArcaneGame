// Exercise the published client protocol against the local Compose stack.
const {execFileSync} = require('node:child_process');
const {randomBytes} = require('node:crypto');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const vm = require('node:vm');
const WebSocket = require('ws');

const tag = process.argv[2];
if (!/^desktop-v\d+\.\d+\.\d+$/.test(tag || '')) throw new Error('Expected a desktop release tag');
const root = path.resolve(__dirname,'..');
const origin = 'http://localhost:8080';
const read = file => execFileSync('git',['show',tag+':'+file],{cwd:root,encoding:'utf8'});
const deck = read('server/api/ws_test.go').match(/const testDeckCode = "([^"]+)"/)[1];
const clientJS = read('web/js/match-sessions.js');
const storage = {encryptStringAsync:s=>Buffer.from(s),decryptStringAsync:b=>({result:b.toString()})};

function connect(account, room, resume=false) {
  const browser = {
    URLSearchParams,
    ArcaneDesktop:{socket:'ws://localhost:8080'}, location:{protocol:'http:'},
    WebSocket:class extends WebSocket {
      constructor(url) { super(url,{headers:{Origin:origin,Cookie:account.current.cookie}}); }
    }
  };
  vm.runInNewContext(clientJS,browser);
  const params = new URLSearchParams({room,player_id:'test',player_name:'Compatibility',deck_code:deck});
  if (resume) params.set('resume','1');
  const ws = browser.ArcaneMatchSessions.openSocket(params);
  const messages = [];
  let wake;
  ws.on('message',raw=>{messages.push(JSON.parse(raw)); wake?.()});
  ws.on('error',()=>{messages.push({type:'error'}); wake?.()});
  const readEvent = async predicate=>{
    const deadline = Date.now()+10000;
    while (Date.now()<deadline) {
      if (!messages.length) {
        await new Promise(resolve=>{
          const timer=setTimeout(resolve,deadline-Date.now());
          wake=()=>{clearTimeout(timer);resolve()};
        });
      }
      const message=messages.shift();
      if (message?.type==='error') throw new Error('Client protocol rejected');
      if (message && predicate(message)) return message;
    }
    throw new Error('Timed out waiting for match event');
  };
  return {ws,readEvent};
}

async function main() {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(),'arcane-compat-'));
  const clients = [], sockets = [];
  try {
    const file = path.join(tmp,'session.cjs');
    fs.writeFileSync(file,read('desktop/session.cjs'));
    const Account = require(file);
    for (const kind of ['register','guest']) {
      const dir = fs.mkdirSync(path.join(tmp,kind),{recursive:true});
      const account = new Account(origin,dir,storage);
      const body = kind==='guest'?{}:{username:'smoke_'+randomBytes(6).toString('hex'), password:randomBytes(24).toString('hex')};
      assert.equal((await account.login('/api/account/'+kind,JSON.stringify(body))).status,200);
      clients.push(account);
    }
    const [a,b]=clients;
    const res = await a.api(new Request(origin+'/api/room/create',{method:'POST',body:'{"disconnect_seconds":90}'}),new URL(origin+'/api/room/create'));
    assert.equal(res.status,200);
    const room=(await res.json()).room_id;
    const join=async (account,resume=false)=>{
      const socket=connect(account,room,resume);
      sockets.push(socket.ws);
      const joined=await socket.readEvent(m=>m.type==='joined');
      return {...socket,slot:joined.data.slot};
    };
    const first=await join(a), second=await join(b);
    for (const s of [first,second]) s.ws.send(JSON.stringify({action:'room_ready',data:{ready:true}}));
    const sync=async s=>(await s.readEvent(m=>m.event?.type==='state_sync')).event.data;
    const state=await sync(first);
    assert.equal(state.phase,'mulligan');
    first.ws.send(JSON.stringify({action:'mulligan',data:{keep:true},request_id:'keep',expected_revision:state.revision}));
    assert.equal((await first.readEvent(m=>m.request_id==='keep')).ok,true);
    first.ws.close();
    await a.restore();
    const resumed=await join(a,true);
    assert.equal(resumed.slot,first.slot);
    assert.equal((await sync(resumed)).mulligan_done[first.slot],true);
    resumed.ws.send(JSON.stringify({action:'surrender',request_id:'finish'}));
    assert.equal((await resumed.readEvent(m=>m.request_id==='finish')).ok,true);
    console.log(tag+' passed: login, join, mulligan, reconnect, state sync, result');
  } finally {
    for (const ws of sockets) ws.terminate();
    await Promise.allSettled(clients.map(account=>account.logout()));
    fs.rmSync(tmp,{recursive:true,force:true});
  }
}
main().catch(err=>{console.error(err.message);process.exitCode=1});
