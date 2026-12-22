/* Keep the long-lived recovery code out of match links and saved room entries. */
(function (root) {
  "use strict";
  const ids = ["river", "crown", "moon"];
  const id = new URLSearchParams(location.search).get("journey") || "";
  const key = volume => "eraofarcane." + volume + ".v1";
  const books = new Map();
  let activeCode;
  const api = { id, nodes: {}, packs: {}, relics: {}, load, act, restore, code, clear, catalog, library };
  function code(volume = id) {
    try { return localStorage.getItem(key(volume)) || ""; } catch { return ""; }
  }
  function remember(value) {
    try {
      localStorage.setItem(key(id), value);
    } catch { throw new Error("无法保存旅程，请允许浏览器在本机保存数据。"); }
    activeCode = value;
  }
  function clear() {
    localStorage.removeItem(key(id));
    activeCode = "";
  }
  async function catalog(volume = id || "river") {
    if (!ids.includes(volume)) throw new Error("没有找到这卷旅程，请返回书架。");
    if (!books.has(volume)) {
      books.set(volume, fetch("/api/adventure/book?journey=" + volume).then(async res => {
        if (!res.ok) throw new Error();
        const book = await res.json();
        if (volume !== id) return book;
        Object.assign(api, book);
        return api;
      }).catch(() => {
        books.delete(volume);
        throw new Error("无法读取地图，请检查网络后重试。");
      }));
    }
    return books.get(volume);
  }
  async function library() {
    return Promise.all(ids.map(async volume => ({
      id: volume, journey: (await catalog(volume)).journey, saved: !!code(volume)
    })));
  }
  async function request(action, token, revision, data = {}) {
    let res, reply;
    try {
      res = await fetch("/api/adventure", {
        method: "POST", headers: {"Content-Type":"application/json"},
        body: JSON.stringify({...data,action,code:token,revision,journey:id}),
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
      const seat = {...reply.battle,player_name:api.journey.heroName,deck_code:deck};
      location.assign(root.ArcaneMatchSessions.url({...seat, journey:id}));
    }
    return reply.state;
  }
  root.ArcaneAdventure = api;
})(window);
