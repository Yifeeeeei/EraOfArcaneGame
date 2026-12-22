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
  async function load(id) {
    const [meta,data] = await Promise.all([
      transact("readonly",index=>index.get(id)),
      transact("readonly",(_,battles)=>battles.get(id)),
    ]);
    if (!data || !meta) throw Error("此浏览器中没有这份战斗记录");
    const raw = data.gzip ? await new Response(data.blob.stream().pipeThrough(new DecompressionStream("gzip"))).text()
      : await data.blob.text();
    return {meta,frames:framesOf(JSON.parse(raw))};
  }
  async function list() {
    const rows = await transact("readonly",index=>index.getAll());
    return rows.sort((a,b)=>b.at-a.at);
  }
  function remove(id) {
    return transact("readwrite",(index,battles)=>{index.delete(id); battles.delete(id);});
  }
  const api = {save,load,list,remove,recorder,framesOf};
  if (typeof module !== "undefined") module.exports = api;
  else root.ArcaneReplays = api;
})(globalThis);
