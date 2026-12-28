const { test } = require("node:test");
const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const vm = require("node:vm");

function browser(blocked = false) {
  const data = new Map();
  const storage = {
    getItem: key => data.get(key),
    setItem(key, value) {
      if (blocked) throw new Error("storage unavailable");
      data.set(key, value);
    },
  };
  const history = {replaceState(state, _, path) { this.state = state; this.path = path; }};
  class Socket extends EventTarget {
    constructor(url) { super(); this.url = url; }
    send(payload) { this.payload = JSON.parse(payload); }
  }
  const window = {
    sessionStorage: storage, localStorage: storage, history, crypto: require("node:crypto").webcrypto,
    WebSocket: Socket, location: {protocol: "https:", host: "game.example"},
  };
  vm.runInNewContext(readFileSync(require.resolve("./match-sessions.js"), "utf8"), {window, URLSearchParams});
  return {...window.ArcaneMatchSessions, history, storage};
}

function joinFrame(tab, params) {
  const socket = tab.openSocket(params);
  socket.dispatchEvent(new Event("open"));
  return socket.payload;
}

test("lessons can refresh in the current tab without becoming resumable in the lobby", () => {
  const tab = browser();
  const lesson = {room:"1432",player_id:"learner_" + "a".repeat(32),deck_code:"lesson",saved_at:Date.now()};
  const duel = {room:"1432",player_id:"p_normal",deck_code:"duel",saved_at:Date.now()};
  tab.storage.setItem(tab.KEY, JSON.stringify([lesson,duel]));
  assert.equal(tab.save(lesson), false);
  assert.deepEqual(Array.from(tab.list(), s => s.player_id), [duel.player_id]);
  const url = new URL(tab.url(lesson), "http://localhost");
  tab.markStarted(tab.readEntry(url));
  assert.equal(joinFrame(tab, tab.readEntry(url)).resume, true);
  tab.remove(lesson.room, lesson.player_id);
  assert.equal(tab.readEntry(url).has("player_id"), false);
  assert.equal(tab.list()[0].player_id, duel.player_id);
});

test("cloud lobby only announces the latest interruption once per account and match", () => {
  const tab = browser();
  const stopped = {room:"2558",match_id:"first",status:"interrupted",player_id:"user:one"};
  const active = {room:"1432",match_id:"current",status:"active",player_id:"user:one"};
  const lesson = {...active,player_id:"learner_" + "b".repeat(32)};
  const lobby = rows => tab.accountMatches("one", rows);
  assert.deepEqual(lobby([lesson,active,stopped]).active, [active]);
  assert.equal(lobby([active,stopped]).interrupted, undefined);
  assert.equal(lobby([{...active,status:"finished"},stopped]).interrupted, undefined);
  assert.equal(lobby([{...lesson,status:"interrupted"}]).interrupted, undefined);
  assert.equal(lobby([stopped]).interrupted, stopped.room);
  assert.equal(lobby([stopped]).interrupted, undefined);
  assert.equal(tab.accountMatches("two", [stopped]).interrupted, stopped.room);
  assert.equal(lobby([{...stopped,match_id:"new"}]).interrupted, stopped.room);
  assert.deepEqual(browser(true).accountMatches("one", [active,stopped]).active, [active]);
  assert.equal(browser(true).accountMatches("one", [stopped]).interrupted, undefined);
});

test("returning from the lobby only requests the saved seat, even after reload", () => {
  for (const blocked of [false, true]) {
    const tab = browser(blocked);
    const seat = {room:"0421", player_id:"original", player_name:"观星", deck_code:"deck", seat:"2", resume:true};
    const url = new URL(tab.url(seat), "http://localhost");
    const expected = {type:"join", player_id:"original", player_name:"观星", resume:true};
    assert.deepEqual(joinFrame(tab, tab.readEntry(url)), expected);
    url.hash = "";
    assert.deepEqual(joinFrame(tab, tab.readEntry(url)), expected);
    tab.remove(seat.room, seat.player_id);
    assert.equal(tab.readEntry(url).has("player_id"), false);
  }
});

test("a private return link resumes the same seat without a deck, including after reload", () => {
  const tab = browser();
  const url = new URL("http://localhost/game.html?room=0421#player_id=private-token&resume=1");
  const seat = {room:"0421", player_id:"private-token", player_name:"观星"};
  assert.equal(tab.save(seat), false);
  const params = tab.readEntry(url);
  assert.equal(tab.history.path, "/game.html?room=0421");
  const refresh = new URL(tab.history.path, url);
  for (const entry of [params, tab.readEntry(refresh)]) {
    const join = joinFrame(tab, entry);
    assert.equal(join.player_id, seat.player_id);
    assert.equal(join.resume, true);
    assert.equal("deck_code" in join, false);
  }
  assert.equal(tab.readEntry({search:"?room=0422"}).has("player_id"), false);
  assert.equal(tab.save({...seat, resume:true}), true);
  const [saved] = tab.list();
  const returned = new URL(tab.url(saved), url);
  assert.equal(returned.href.includes("private-token"), false);
  assert.deepEqual(joinFrame(tab, tab.readEntry(returned)), {
    type:"join", player_id:seat.player_id, player_name:seat.player_name, resume:true,
  });
  tab.remove(seat.room, seat.player_id);
  assert.equal(tab.list().length, 0);
  assert.equal(tab.readEntry(refresh).has("player_id"), false);
});

test("only a started match changes retries and refreshes to resume, observers stay read-only", () => {
  for (const blocked of [false, true]) {
    const tab = browser(blocked);
    const seat = {room:"1030", player_id:"fresh", player_name:"星火", deck_code:"deck", seat:"1"};
    const url = new URL(tab.url(seat), "http://localhost");
    const params = tab.readEntry(url);
    url.hash = "";
    assert.equal(joinFrame(tab, params).seat, "1");
    assert.equal(joinFrame(tab, tab.readEntry(url)).deck_code, "deck");
    tab.markStarted(params);
    const expected = {type:"join", player_id:"fresh", player_name:"星火", resume:true};
    assert.deepEqual(joinFrame(tab, params), expected);
    assert.deepEqual(joinFrame(tab, tab.readEntry(url)), expected);
    const spectator = new URLSearchParams({...seat, role:"spectator"});
    tab.markStarted(spectator);
    assert.deepEqual(joinFrame(tab, spectator), {type:"join", player_id:"fresh", player_name:"星火", role:"spectator"});
  }
});

test("tab-local seat survives refresh, without putting the deck or identity in the address", () => {
  const tab = browser();
  const seat = {room:"0421", player_id:tab.newPlayerID(), player_name:"月影 & 星火", deck_code:"123 // 456 // 789"};
  assert.match(seat.player_id, /^p_[a-f0-9]{32}$/);
  const url = new URL(tab.url(seat), "http://localhost");
  assert.match(url.search, /^\?room=0421&entry=[a-f0-9]{32}$/);
  assert.equal(url.href.includes(seat.player_id.slice(2)), false);
  assert.equal(url.hash, "");
  assert.deepEqual(Object.fromEntries(tab.readEntry(url)), seat);
  assert.equal(browser().readEntry(url).has("player_id"), false);
  assert.equal(tab.readEntry({search:"?room=0422"}).has("deck_code"), false);
  assert.equal(tab.readEntry({search:"?room=0421&player_id=legacy"}).get("player_id"), "legacy");
});

test("history keeps visits separate and forgetting one seat clears all its tab entries", () => {
  const tab = browser();
  const seat = {room:"0421", player_id:"first", player_name:"玩家", deck_code:"a"};
  const watcher = {room:"0421", player_id:"watcher", player_name:"观众", role:"spectator"};
  const other = {...seat, player_id:"second", deck_code:"b"};
  const urls = [seat, watcher, other, seat].map(s => new URL(tab.url(s), "http://localhost"));
  assert.deepEqual(Object.fromEntries(tab.readEntry(urls[0])), seat);
  assert.deepEqual(Object.fromEntries(tab.readEntry(urls[1])), watcher);
  assert.deepEqual(Object.fromEntries(tab.readEntry(urls[2])), other);
  const changedRole = new URL(urls[0]);
  changedRole.searchParams.set("role", "spectator");
  assert.equal(tab.readEntry(changedRole).has("player_id"), false);
  tab.remove(seat.room, seat.player_id);
  assert.equal(tab.readEntry(urls[0]).has("player_id"), false);
  assert.equal(tab.readEntry(urls[3]).has("player_id"), false);
  assert.deepEqual(Object.fromEntries(tab.readEntry(urls[2])), other);
});

test("only room number and join mode appear in the WebSocket address", () => {
  const tab = browser();
  const player = {room:"1049", player_id:"secret", player_name:"炽焰", deck_code:"deck", seat:"3"};
  for (const role of ["player", "spectator"]) {
    const socket = tab.openSocket(new URLSearchParams({...player, role}));
    assert.equal(socket.url, "wss://game.example/ws?room=1049&join=frame");
    assert.equal(socket.payload, undefined);
    socket.dispatchEvent(new Event("open"));
    assert.deepEqual(socket.payload, {
      type:"join", player_id:"secret", player_name:"炽焰",
      ...(role === "spectator" ? {role} : {deck_code:"deck", seat:"3"}),
    });
  }
});

test("storage-denied fallback never sends private fields on the page request", () => {
  const tab = browser(true);
  const seat = {room:"1012", role:"spectator", player_id:tab.newPlayerID(), player_name:"观众"};
  const url = new URL(tab.url(seat), "http://localhost");
  assert.equal(url.search, "?room=1012&role=spectator");
  assert.deepEqual(Object.fromEntries(tab.readEntry(url)), seat);
  assert.equal(tab.history.path, "/game.html?room=1012&role=spectator");
  const refreshed = new URL(tab.history.path, url);
  assert.deepEqual(Object.fromEntries(tab.readEntry(refreshed)), seat);
  tab.remove(seat.room, seat.player_id);
  assert.equal(tab.readEntry(refreshed).has("player_id"), false);
});

test("adventure entries keep the volume across reloads and reject altered routes", () => {
  const tab = browser();
  const seat = {room:"4814", player_id:"adv_123", player_name:"梅", journey:"moon"};
  const url = new URL(tab.url(seat), "http://localhost");
  assert.deepEqual(Object.fromEntries(tab.readEntry(url)), seat);
  url.searchParams.set("journey", "crown");
  assert.equal(tab.readEntry(url).has("player_id"), false);
});
