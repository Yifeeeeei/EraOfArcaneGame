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
  return {...window.ArcaneMatchSessions, history};
}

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
