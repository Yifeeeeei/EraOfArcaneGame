/* Browser-local seats retain the original player ID when returning to a room. */
(function (root) {
  "use strict";
  const KEY = "eraofarcane.matches.v1" + (root.ArcaneDesktop ? "." + root.ArcaneDesktop.username : ""), TTL = 24 * 60 * 60 * 1000;
  // A reserved seat can only reconnect. Its deck stays on the server.
  function hasSeatData(seat) {
    return seat?.resume === true || (typeof seat?.deck_code === "string" && !!seat.deck_code);
  }
  // A lesson's private seat belongs to the current tab only, never to the
  // lobby. This also hides seats saved before tutorials were excluded.
  function isTutorialSeat(id) {
    return typeof id === "string" && id.startsWith("learner_");
  }
  function accountMatches(username, matches) {
    // The account endpoint lists recent matches newest first. An older
    // interruption says nothing about a newer active or finished game.
    const rows = matches.filter(m => !isTutorialSeat(m.player_id));
    const active = rows.filter(m => m.status === "active");
    const latest = rows[0];
    if (active.length || latest?.status !== "interrupted" || !latest.match_id) return {active};
    const key = "eraofarcane.interrupted." + username;
    try {
      if (root.localStorage.getItem(key) === latest.match_id) return {active};
      root.localStorage.setItem(key, latest.match_id);
    } catch {
      // A history notice is optional. Do not repeat it on every visit.
      return {active};
    }
    return {active, interrupted: latest.room};
  }
  function list() {
    try {
      const rows = JSON.parse(root.localStorage.getItem(KEY) || "[]");
      return Array.isArray(rows) ? rows.filter(r => r && /^\d{4}$/.test(r.room) &&
        typeof r.player_id === "string" && r.player_id && !isTutorialSeat(r.player_id) && hasSeatData(r) &&
        Number.isFinite(r.saved_at) && Date.now() - r.saved_at < TTL) : [];
    } catch { return []; }
  }
  function write(rows) {
    try { root.localStorage.setItem(KEY, JSON.stringify(rows.slice(0, 6))); return true; }
    catch { return false; }
  }
  function save(seat) {
    if (!seat?.room || !seat.player_id || isTutorialSeat(seat.player_id) || !hasSeatData(seat)) return false;
    return write([{room:seat.room, player_id:seat.player_id, player_name:seat.player_name || "玩家",
      ...(seat.deck_code ? {deck_code:seat.deck_code} : {resume:true}), saved_at:Date.now()},
      ...list().filter(r => r.room !== seat.room || r.player_id !== seat.player_id)]);
  }
  function remove(room, playerID) {
    write(list().filter(r => r.room !== room || r.player_id !== playerID));
    try {
      const kept = tabEntries().filter(r => r.room !== room || r.player_id !== playerID);
      root.sessionStorage.setItem(TAB_KEY, JSON.stringify(kept));
    } catch { /* No tab storage available. */ }
    const fallback = root.history?.state?.arcaneSeat;
    if (fallback?.room === room && fallback.player_id === playerID) {
      try { root.history.replaceState({...root.history.state, arcaneSeat: null}, ""); }
      catch { /* The browser can also deny access to history. */ }
    }
  }
  function newPlayerID() {
    // getRandomValues also works on the HTTP origins used for LAN play.
    const bytes = root.crypto.getRandomValues(new Uint8Array(16));
    return "p_" + Array.from(bytes, n => n.toString(16).padStart(2, "0")).join("");
  }
  const TAB_KEY = "eraofarcane.tab.v1";
  function tabEntries() {
    const entries = JSON.parse(root.sessionStorage.getItem(TAB_KEY) || "[]");
    return Array.isArray(entries) ? entries.filter(r => r && Date.now() - r.saved_at < TTL) : [];
  }
  function url(seat) {
    const params = new URLSearchParams({room:seat.room});
    for (const key of ["role", "seat", "test_mode", "journey"]) {
      if (seat[key] != null) params.set(key, seat[key]);
    }
    const privateFields = new URLSearchParams({
      player_id: seat.player_id,
      player_name: seat.player_name || "玩家",
    });
    // Distinguish the automatic tutorial name from a nickname of the same spelling.
    if (seat.default_name) privateFields.set("default_name", "1");
    if (seat.deck_code) privateFields.set("deck_code", seat.deck_code);
    if (seat.resume) privateFields.set("resume", "1");
    if (seat.match_id) privateFields.set("match_id", seat.match_id);
    try {
      // Back/forward must distinguish visits to the same room, even in the same role.
      // This public identifier is independent of the server's player credentials.
      const entry = newPlayerID().slice(2);
      const record = {
        entry, route: params.toString(), room: seat.room, player_id: seat.player_id,
        fields: privateFields.toString(), saved_at: Date.now(),
      };
      root.sessionStorage.setItem(TAB_KEY, JSON.stringify([record, ...tabEntries()].slice(0, 24)));
      params.set("entry", entry);
      return "/game.html?" + params;
    } catch {
      // Storage-disabled browsers still support refresh. Fragments stay client-side.
      return "/game.html?" + params + "#" + privateFields;
    }
  }
  function readEntry(location) {
    const params = new URLSearchParams(location.search);
    // Explicit links from the command-line client and test fixtures remain valid.
    if (params.has("player_id") || !params.has("room")) return params;
    let fields = new URLSearchParams(location.hash?.slice(1));
    if (fields.has("player_id")) {
      // Clear the storage-disabled transport fragment before the player can share
      // the address. History state stays bound to this visit across reloads.
      const arcaneSeat = {
        route: params.toString(), fields: fields.toString(), room: params.get("room"),
        player_id: fields.get("player_id"), saved_at: Date.now(),
      };
      try { root.history.replaceState({...root.history.state, arcaneSeat}, "", location.pathname + location.search); }
      catch { /* Keep the fragment if even history storage is disabled. */ }
    } else if (!params.has("entry")) {
      const saved = root.history?.state?.arcaneSeat;
      if (saved?.route === params.toString() && Date.now() - saved.saved_at < TTL) {
        fields = new URLSearchParams(saved.fields);
      }
    } else {
      const entry = params.get("entry");
      params.delete("entry");
      try {
        const record = tabEntries().find(r => r.entry === entry && r.route === params.toString());
        if (record) fields = new URLSearchParams(record.fields);
      }
      catch { return params; }
    }
    for (const key of ["player_id", "player_name", "deck_code", "resume", "match_id", "default_name"]) {
      if (fields.has(key)) params.set(key, fields.get(key));
    }
    return params;
  }
  function markStarted(params) {
    if (params.get("role") === "spectator" || params.get("resume") === "1") return;
    // Before a match starts, leaving releases the seat. Once started, both
    // reconnects and reloads of this visit must only reclaim the original seat.
    params.set("resume", "1");
    try { root.history.replaceState({...root.history.state, arcaneStarted:true}, ""); }
    catch { /* In-page reconnects still use the updated params. */ }
  }
  function openSocket(params) {
    const protocol = root.location.protocol === "https:" ? "wss:" : "ws:";
    const route = new URLSearchParams({room: params.get("room"), join: "frame"});
    const server = root.ArcaneDesktop?.socket || protocol + "//" + root.location.host;
    const socket = new root.WebSocket(server + "/ws?" + route);
    const join = {
      type: "join",
      player_id: params.get("player_id"),
      player_name: params.get("player_name") || "观战者",
    };
    if (params.get("role") === "spectator") {
      join.role = "spectator";
    } else if (params.get("resume") === "1" || root.history?.state?.arcaneStarted) {
      join.resume = true;
      if (params.has("match_id")) join.match_id = params.get("match_id");
    } else {
      join.deck_code = params.get("deck_code");
      if (params.has("seat")) join.seat = params.get("seat");
    }
    socket.addEventListener("open", () => socket.send(JSON.stringify(join)), {once: true});
    return socket;
  }
  root.ArcaneMatchSessions = {KEY, list, save, remove, url, newPlayerID, readEntry, markStarted, openSocket, accountMatches};
})(typeof window === "undefined" ? globalThis : window);
