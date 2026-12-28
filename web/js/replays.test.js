const {test} = require("node:test");
const assert = require("node:assert/strict");
const replay = require("./replays.js");
const rooms = require("./room-ui.js");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const beginning = {
  game_id:"5681", revision:1, turn_number:0, phase:"mulligan",
  you:{hero:{number:"4511003"}, hand:[{number:"123",statuses:{fog:1}},null], player_name:"晨星"},
  opponent:{player_name:"钟楼", hand_count:4}, pending_spell:null,
};
const end = {...beginning, revision:3, phase:"game_over", turn_number:1, winner:0};

test("second seat saves player names in absolute seat order",()=>{
  const r=replay.recorder();
  r.snapshot(beginning,1);
  r.snapshot(end,1);
  assert.deepEqual(r.finish({slot:1}).meta.players,["钟楼","晨星"]);
});

test("replay reproduces the delivered perspective across nested changes and duplicate syncs",()=>{
  const r = replay.recorder();
  r.event({type:"room_update",player:-1,data:{player_id:"secret"}});
  r.snapshot(beginning,0);
  const main = structuredClone(beginning);
  main.phase = "main";
  main.revision++;
  delete main.you.hand[0].statuses.fog;
  main.you.hand[0].statuses.immune = 0;
  main.you.hand[1] = {instance_id:"instance"};
  main.pending_spell = {target:{position:[0,1]}};
  r.event({type:"draw_card",player:1,data:{card:"secret"}});
  r.event({type:"turn_start",player:-1,data:{turn_number:1}});
  r.snapshot(main,0);
  r.snapshot({...main,turn_clock:{server_ms:123455}},0);
  assert.throws(()=>r.finish({}));
  r.snapshot(end,0);
  const {tape,meta} = r.finish({slot:0});
  assert.equal(meta.steps,3);
  assert.equal(meta.partial,false);
  assert.deepEqual(meta.players,["晨星","钟楼"]);
  const raw = JSON.stringify(tape);
  assert.doesNotMatch(raw,/secret|server_ms/);
  const frames = replay.framesOf(JSON.parse(raw));
  assert.deepEqual(frames.map(f=>f.state),[beginning,main,end]);
  assert.deepEqual(frames[1].events.map(e=>e.type),["turn_start"]);
  assert.equal(frames[1].state.opponent,frames[0].state.opponent);
  assert.throws(()=>replay.framesOf({format:100}));
});

test("a refresh restores only the previous visit to the same room in this tab", t=>{
  const cache = new Map();
  global.sessionStorage = {getItem:k=>cache.get(k),setItem:(k,v)=>cache.set(k,v),removeItem:k=>cache.delete(k)};
  t.after(()=>{delete global.sessionStorage;});
  for (const entry of ["original","new"]) {
    const first = replay.recorder("original");
    first.snapshot(beginning,0);
    first.suspend(0);
    const second = replay.recorder(entry);
    second.snapshot({...beginning,revision:2,phase:"main"},0);
    second.snapshot(end,0);
    const {meta} = second.finish({});
    assert.equal(meta.steps,entry==="original"?3:2);
    assert.equal(meta.partial,entry!=="original");
    second.suspend(0);
    assert.equal(cache.size,0);
  }
});

function browserReplay(cache) {
  let resolve;
  const identity = new Promise(done=>resolve=done);
  const context = vm.createContext({
    window:{},
    sessionStorage:{getItem:k=>cache.get(k),setItem:(k,v)=>cache.set(k,v),removeItem:k=>cache.delete(k)},
    fetch:()=>identity,
  });
  vm.runInContext(fs.readFileSync(path.join(__dirname,"replays.js"),"utf8"),context);
  return {api:context.ArcaneReplays, bind:async username=>{
    resolve({ok:true,status:200,json:async()=>({username})});
    await new Promise(setImmediate);
  }};
}

test("reload waits for account binding before restoring the earlier recording",async()=>{
  const key="eraofarcane.replay.draft.v1.account.alice";
  const cache=new Map([[key,JSON.stringify({binding:"original",slot:0,at:Date.now(),
    tape:{format:1,frames:[{patch:[beginning],events:[],gap:false}]}})]]);
  const browser=browserReplay(cache);
  const r=browser.api.recorder("original");
  r.event({type:"turn_start",player:-1,data:{turn_number:1}});
  r.snapshot({...beginning,revision:2,phase:"main",turn_number:1},0);
  r.snapshot(end,0);
  assert.throws(()=>r.finish({slot:0}));
  assert(cache.has(key));
  await browser.bind("alice");
  const {meta,tape}=r.finish({slot:0});
  assert.equal(meta.partial,false);
  assert.equal(meta.steps,3);
  const frames=browser.api.framesOf(tape);
  assert.deepEqual(Array.from(frames,f=>f.state.phase),["mulligan","main","game_over"]);
  assert.deepEqual(Array.from(frames[1].events,e=>e.type),["turn_start"]);
  assert.equal(cache.has(key),false);
});

test("pending account binding never restores a different account's draft",async()=>{
  const key="eraofarcane.replay.draft.v1.account.alice";
  const draft=JSON.stringify({binding:"original",slot:0,at:Date.now(),
    tape:{format:1,frames:[{patch:[beginning],events:[],gap:false}]}});
  const cache=new Map([[key,draft]]);
  const browser=browserReplay(cache);
  const r=browser.api.recorder("original");
  r.snapshot({...beginning,revision:2,phase:"main"},0);
  r.snapshot(end,0);
  await browser.bind("bob");
  assert.equal(r.finish({slot:0}).meta.steps,2);
  assert.equal(r.finish({slot:0}).meta.partial,true);
  assert.equal(cache.get(key),draft);
});

test("the public view stays public and missing turns are flagged",()=>{
  const r = replay.recorder();
  const pub = {...beginning,you:{player_name:"晨星",hand_count:4}};
  r.snapshot(pub,-1);
  r.interrupted();
  r.snapshot({...pub,phase:"game_over",revision:40},-1);
  const {meta,tape} = r.finish({slot:-1});
  assert.equal(meta.partial,true);
  assert.ok(replay.framesOf(tape).every(f=>!f.state.you.hand));
});

test("server deadlines use a zero floor and identify active and disconnected seats",()=>{
  const c = {seats:[0],end:12250,kind:"defense"};
  const items = rooms.countdown(2000,c,[0,3100],0,false);
  assert.deepEqual(items.map(i=>i.text),["你防御 11秒","席位2断线 2秒"]);
  assert.equal(items[0].urgent,false);
  assert.equal(items[1].urgent,true);
  assert.equal(rooms.countdown(32000,c,[],0,true)[0].text,"席位1防御 0秒");
  assert.match(rooms.rules({version:"基础包",turn_seconds:60,disconnect_seconds:0}),/基础包.*60.*断线不限/);
});

test("portable files validate perspective, patches, completion and version",()=>{
  const r=replay.recorder();
  r.snapshot(beginning,0);
  r.snapshot(end,0);
  const file=JSON.parse(JSON.stringify(r.finish({slot:0,room:"5555",result:"胜利",type:"1v1"})));
  const initial=file.tape.frames[0].patch[0];
  for (const board of [initial.you,initial.opponent]) {
    const grid=()=>Array.from({length:3},()=>[null,null,null]);
    Object.assign(board,{elements:{},units:grid(),terrain:grid(),skills:[],equipment:[],hero:board.hero||null});
  }
  assert.equal(replay.validateFile(file).meta.steps,2);
  for (const change of [
    f=>delete f.tape.frames[0].patch[0].you.elements,
    f=>f.tape.frames[1].patch.opponent={elements:null},
    f=>f.tape.frames[1].patch.opponent={hand_count:[257]},
    f=>f.tape.frames[1].patch.you={skill_slot_capacity:[100]},
    f=>f.tape.frames[1].patch.you={equipment:[{}]},
    f=>f.tape.frames[1].patch.you={terrain:[[]]},
    f=>f.meta.slot=2, f=>f.tape.format=2, f=>f.tape.frames.pop(),
    f=>f.tape.frames[1].patch=JSON.parse('{"__proto__":[{}]}'),
    f=>f.tape.frames[1].patch.you={hand:{"9000000":[{}]}},
    f=>f.tape.frames[1].events.push({type:"private",player:0})
  ]) {
    const other=structuredClone(file);
    change(other);
    assert.throws(()=>replay.validateFile(other));
  }
});
