// Only the viewer's already filtered game feed is recorded. Never record the
// join message, command stream, credentials or global WebSocket traffic.
(function (root) {
  "use strict";
  const sessionKey = "eraofarcane.replay.draft.v1";
  const format = 1;
  // [value] replaces a subtree, null deletes a property, otherwise the patch
  // addresses just the changed children. Arrays with a new length are replaced.
  function diff(a,b) {
    if (a === b) return undefined;
    if (!a || !b || typeof a !== "object" || typeof b !== "object" ||
        Array.isArray(a) !== Array.isArray(b) || (Array.isArray(b) && a.length !== b.length)) return [b];
    const patch = Object.create(null);
    let changed = false;
    for (const k of Object.keys(b)) {
      const child = diff(a[k],b[k]);
      if (child !== undefined) { patch[k] = child; changed = true; }
    }
    for (const k of Object.keys(a)) {
      if (!Object.hasOwn(b,k)) { patch[k] = null; changed = true; }
    }
    return changed ? patch : undefined;
  }
  function apply(a,p) {
    if (Array.isArray(p)) return p[0];
    const result = Array.isArray(a) ? a.slice() : {...a};
    for (const [k,child] of Object.entries(p)) {
      if (k === "__proto__") continue;
      if (child === null) delete result[k];
      else result[k] = apply(a[k],child);
    }
    return result;
  }
  function framesOf(record) {
    if (record?.format !== format || !record.frames?.length) throw Error("暂不支持这份战斗记录");
    let state;
    return record.frames.map(f => {
      state = apply(state,f.patch);
      return {state,events:f.events, gap:f.gap};
    });
  }
  function recorder(binding) {
    let previous, queued = [], missing = false;
    let tape = {format,frames:[]};
    // Keep at most one unfinished recording in the current tab for reload.
    // No draft is written to the persistent replay library.
    function restore(state,slot) {
      if (!binding) return;
      try {
        const raw = sessionStorage.getItem(sessionKey);
        sessionStorage.removeItem(sessionKey);
        if (!raw) return;
        const saved = JSON.parse(raw);
        if (saved.binding !== binding || saved.slot !== slot || Date.now()-saved.at>86400000) return;
        const last = framesOf(saved.tape).at(-1).state;
        if (last.game_id !== state.game_id || last.revision > state.revision || last.phase === "game_over") return;
        tape = saved.tape;
        previous = last;
      } catch { /* A damaged temporary record cannot block reconnect. */ }
    }
    return {
      event(evt) {
        if (evt.player === -1 && !["state_sync","room_update","seat_presence","game_setup"].includes(evt.type)) {
          queued.push({type:evt.type,player:-1,data:evt.data || {}});
        }
      },
      interrupted() { missing = !!previous; queued = []; },
      snapshot(view,slot) {
        const {turn_clock, ...state} = view;
        if (!previous) restore(state,slot);
        if (previous && state.revision < previous.revision) return;
        const patch = diff(previous,state);
        if (!patch) { missing = false; return; }
        const gap = previous ? state.revision > previous.revision + 1 || (missing && queued.length === 0 && state.revision !== previous.revision)
          : state.phase !== "mulligan" || state.revision > 1;
        tape.frames.push({patch, events:queued, gap});
        queued = [];
        missing = false;
        previous = state;
      },
      suspend(slot) {
        if (!binding || !previous || previous.phase === "game_over") return;
        try {
          const raw = JSON.stringify({binding,slot,tape,at:Date.now()});
          if (raw.length < 1800000) sessionStorage.setItem(sessionKey,raw);
        } catch { /* Storage disabled or tab at quota. */ }
      },
      finish(meta) {
        if (!previous || previous.phase !== "game_over") throw Error("对局还未结束");
        const first = tape.frames[0].patch[0];
        const seats = first.players?.length ? first.players : [first.you,first.opponent];
        return {tape,meta:{...meta,format, at:Date.now(),mode:previous.mode || "1v1",
          players:seats.map(p => p?.player_name || p?.hero?.name || "旅法师"),
          hero:first.you?.hero?.number, turns:previous.turn_number || 0,
          steps:tape.frames.length, partial:tape.frames.some(f => f.gap)}};
      },
    };
  }

  const dbName = "eraofarcane.battles";
  function open() {
    return new Promise((resolve,reject) => {
      const req = indexedDB.open(dbName,1);
      req.onupgradeneeded = () => {
        req.result.createObjectStore("index",{keyPath:"id"});
        req.result.createObjectStore("battles");
      };
      req.onerror = () => reject(req.error);
      req.onsuccess = () => resolve(req.result);
    });
  }
  async function transact(mode,op) {
    const db = await open();
    try {
      return await new Promise((resolve,reject) => {
        const tx = db.transaction(["index","battles"],mode);
        tx.onabort = () => reject(tx.error);
        let req;
        try { req = op(tx.objectStore("index"),tx.objectStore("battles")); }
        catch (e) { tx.abort(); reject(e); return; }
        tx.oncomplete = () => resolve(req?.result);
      });
    } finally { db.close(); }
  }
  async function save({tape,meta}) {
    const id = Array.from(crypto.getRandomValues(new Uint32Array(4)), v=>v.toString(16).padStart(8,"0")).join("");
    let blob = new Blob([JSON.stringify(tape)],{type:"application/json"});
    const gzip = typeof CompressionStream === "function" && typeof DecompressionStream === "function";
    if (gzip) blob = await new Response(blob.stream().pipeThrough(new CompressionStream("gzip"))).blob();
    await transact("readwrite",(index,battles) => {
      index.add({...meta,id,bytes:blob.size});
      battles.add({gzip,blob},id);
    });
    return id;
  }
  const limit = 32 * 1024 * 1024;
  function invalid(message = "文件损坏或不是奥术纪元回放。") { throw new Error(message); }
  async function inflate(blob) {
    if (typeof DecompressionStream !== "function") invalid("请使用支持 gzip 的新版浏览器打开回放。");
    const stream = blob.stream().pipeThrough(new DecompressionStream("gzip"));
    const reader = stream.getReader();
    const parts = [];
    let length = 0;
    for (;;) {
      const {done,value} = await reader.read();
      if (done) break;
      if ((length += value.length) > limit) {
        await reader.cancel();
        invalid("解压后回放过大。");
      }
      parts.push(value);
    }
    return new Blob(parts).text();
  }

  // Imported files are untrusted data. Only allow format-1 patches, never
  // arbitrary object paths, URLs for the art host, or client session fields.
  function validateTree(value, depth = 0) {
    if (depth > 80) invalid();
    if (!value || typeof value !== "object") return;
    for (const key of Object.keys(value)) {
      if (["constructor","prototype","__proto__","__v_raw","__v_isRef","__v_isVNode"].includes(key)) invalid();
      validateTree(value[key],depth+1);
    }
  }
  function validatePatch(old,p,budget) {
    if (Array.isArray(p)) {
      if (p.length !== 1) invalid();
      return;
    }
    if (!p || typeof p !== "object" || !old || typeof old !== "object") invalid();
    // A tiny patch may otherwise duplicate a huge array in every frame.
    budget.left -= Array.isArray(old) ? old.length : Object.keys(old).length;
    if (budget.left<0) invalid("回放过于复杂。");
    for (const [key,value] of Object.entries(p)) {
      if (Array.isArray(old) && (!/^(0|[1-9]\d*)$/.test(key) || +key >= old.length)) invalid();
      if (value !== null) validatePatch(old[key],value,budget);
    }
  }
  function validateFile({meta,tape}) {
    if (!meta || !tape || meta.format !== 1 || tape.format !== 1) invalid("不支持此回放版本，请更新客户端。");
    if (!Array.isArray(meta.players) || ![2,4].includes(meta.players.length) ||
        !meta.players.every(n=>typeof n==="string" && n.length<=128) ||
        !Number.isInteger(meta.slot) || meta.slot < -1 || meta.slot>=meta.players.length ||
        !Number.isFinite(meta.at) || !Number.isFinite(new Date(meta.at).getTime()) ||
        !["room","type","result"].every(k=>typeof meta[k]==="string" && meta[k].length<=80) ||
        !Array.isArray(tape.frames) || !tape.frames.length || tape.frames.length>10000) invalid();
    validateTree(tape);
    const budget={left:8000000};
    let state;
    for (const f of tape.frames) {
      if (!Array.isArray(f.events) || !f.events.every(e=>e && typeof e.type==="string" && e.player===-1)) invalid();
      validatePatch(state,f.patch,budget);
      state=apply(state,f.patch);
      if (!state || typeof state.phase!=="string" || !state.you || !state.opponent ||
          !Number.isInteger(state.turn_number) || !Number.isInteger(state.revision)) invalid();
    }
    if (state.phase!=="game_over") invalid("文件中没有完整的结算记录。");
    return {meta:{...meta,steps:tape.frames.length,turns:state.turn_number},tape};
  }
  async function read(id) {
    if (id.startsWith("cloud-")) {
      if (!/^cloud-[0-9a-f-]{36}$/.test(id)) invalid();
      const res=await fetch("/api/account/replays/"+encodeURIComponent(id.slice(6)),{cache:"no-store"});
      if (!res.ok) invalid(res.status===401?"请先登录。":"找不到该账号的回放。");
      const {meta,gzip}=await res.json();
      if (meta.format!==1) invalid("不支持此回放版本，请更新客户端。");
      const bytes=Uint8Array.from(atob(gzip),c=>c.charCodeAt(0));
      return {meta,tape:JSON.parse(await inflate(new Blob([bytes])))};
    }
    const [meta,data] = await Promise.all([
      transact("readonly",index=>index.get(id)),
      transact("readonly",(_,battles)=>battles.get(id)),
    ]);
    if (!data || !meta) invalid("此浏览器中没有这份战斗记录");
    return {meta,tape:JSON.parse(await (data.gzip?new Response(data.blob.stream().pipeThrough(new DecompressionStream("gzip"))).text():data.blob.text()))};
  }
  async function load(id) {
    const {meta,tape}=await read(id);
    return {meta,frames:framesOf(tape)};
  }
  async function exportFile(id) {
    const {meta,tape}=await read(id);
    const {id:omitID,bytes:omitBytes,...info}=meta;
    const blob=new Blob([JSON.stringify({kind:"eraofarcane-replay",version:1,meta:info,tape})]);
    if (blob.size>limit) invalid("回放过大，无法导出。");
    const file=await new Response(blob.stream().pipeThrough(new CompressionStream("gzip"))).blob();
    const link=document.createElement("a");
    link.href=URL.createObjectURL(file);
    link.download="奥术纪元-"+String(meta.room).replace(/[^0-9a-z_-]/gi,"")+"-"+meta.at+".arcane";
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(()=>URL.revokeObjectURL(link.href),60000);
  }
  async function importFile(file) {
    if (!file || file.size>12*1024*1024) invalid("请选择小于 12 MB 的回放文件。");
    let data;
    try {data=JSON.parse(await inflate(file));} catch {invalid();}
    if (data?.kind!=="eraofarcane-replay" || data.version!==1) invalid("文件格式或版本不受支持。");
    validateTree(data.meta);
    const {meta,tape}=validateFile(data);
    return save({meta:{...meta,imported:true},tape});
  }
  async function list() {
    const rows = await transact("readonly",index=>index.getAll());
    return rows.sort((a,b)=>b.at-a.at);
  }
  function remove(id) {
    return transact("readwrite",(index,battles)=>{index.delete(id); battles.delete(id);});
  }
  const api = {save,load,list,remove,recorder,framesOf,exportFile,importFile,validateFile};
  if (typeof module !== "undefined") module.exports = api;
  else root.ArcaneReplays = api;
})(globalThis);
