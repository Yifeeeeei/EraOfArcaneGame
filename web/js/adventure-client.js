/* Keep the long-lived recovery code out of match links and saved room entries. */
(function (root) {
  "use strict";
  const key = "eraofarcane.river.v1";
  let loaded, activeCode;
  const api = { nodes: {}, packs: {}, relics: {}, oaths: {}, lessons, load, act, restore, code, clear, catalog };
  function lessons(run) {
    const equipped = (run?.packs || []).map(id => api.packs[id]?.cards[2]).filter(n => n && run.skills.includes(n));
    return [...new Set([...(run?.order || []), ...equipped])].filter(n => equipped.includes(n));
  }
  function code() {
    try { return localStorage.getItem(key) || ""; } catch { return ""; }
  }
  function remember(value) {
    try {
      localStorage.setItem(key, value);
    } catch { throw new Error("无法保存旅程，请允许浏览器在本机保存数据。"); }
    activeCode = value;
  }
  function clear() {
    localStorage.removeItem(key);
    activeCode = "";
  }
  function catalog() {
    if (!loaded) {
      loaded = fetch("/api/adventure/book").then(async res => {
        if (!res.ok) throw new Error();
        const {nodes, packs, relics, oaths} = await res.json();
        Object.assign(api.oaths,oaths);
        Object.assign(api.nodes,nodes);
        Object.assign(api.packs,packs);
        Object.assign(api.relics,relics);
        return api;
      }).catch(() => {
        loaded = null;
        throw new Error("无法读取暗河地图，请检查网络后重试。");
      });
    }
    return loaded;
  }
  async function request(action, token, revision, data = {}) {
    let res, reply;
    try {
      res = await fetch("/api/adventure", {
        method: "POST", headers: {"Content-Type":"application/json"},
        body: JSON.stringify({...data,action,code:token,revision}),
      });
      reply = await res.json();
    } catch {
      throw new Error("没有收到旅程记录，请检查网络并重新载入地图。");
    }
    if (!res.ok) {
      const error = new Error(reply.error || "旅程暂时无法保存");
      error.state = reply.state;
      throw error;
    }
    return reply;
  }
  async function restore(value) {
    const token = value.trim().toLowerCase();
    if (!/^[0-9a-f]{48}$/.test(token)) throw new Error("请完整粘贴 48 位恢复码。");
    await catalog();
    const reply = await request("load",token);
    remember(token);
    return reply.state;
  }
  async function load() {
    await catalog();
    activeCode = code();
    if (!activeCode) return null;
    return (await request("load",activeCode)).state;
  }
  async function act(state, action, data) {
    const token = code();
    if (token !== activeCode || (!state && token)) throw new Error("旅程已在其他页面切换，请重新载入。");
    if (!token && action === "start") remember("");
    const reply = await request(action,token,state?.revision || 0,data);
    if (reply.code) remember(reply.code);
    if (action === "enter" && reply.battle) {
      const s = reply.state;
      const deck = [s.hero,s.main.join(" "),s.skills.join(" ")].join(" // ");
      const seat = {...reply.battle,player_name:"蕾曦娅",deck_code:deck};
      location.assign(root.ArcaneMatchSessions.url(seat));
    }
    return reply.state;
  }
  root.ArcaneAdventure = api;
})(window);
