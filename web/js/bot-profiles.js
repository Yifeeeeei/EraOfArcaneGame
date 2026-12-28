// The host can add or withdraw a plugin at any time. Cache only the static
// preconstructed deck ratings, never the list of available opponents.
const ArcaneBotGuide = (() => {
  let ratings;
  async function profiles(baseOnly = false) {
    const data = await ArcaneUI.request("/api/bots", {cache: "no-store"});
    if (!Array.isArray(data)) throw new Error("无法读取 AI 列表");
    const available = baseOnly ? data.filter(p => p.supportsBase === true) : data;
    if (!available.length) return [];
    ratings ??= ArcaneUI.request("/assets/preconstructed-decks.json", {cache: "no-cache"})
      .then(({decks}) => new Map(decks.map(d => [d.id, d])))
      .catch(() => { ratings = null; });
    const catalog = await ratings;
    return available.map(p => {
      // The original official plugin predates recipe IDs. Do not infer a
      // third-party build's strength from a coincidentally similar name.
      const legacy = !p.id.includes("/") && "王权纷争/" + p.name.split(" · ")[0];
      const entry = catalog?.get(p.recipe || legacy);
      const stars = entry?.deckCode?.startsWith(p.heroNumber + " ") && entry.stars;
      return {...p, stars: Number.isInteger(stars) && stars >= 1 && stars <= 5 ? stars : null};
    });
  }

  // Standalone LAN games have no accounts. Store one flag per opponent to
  // avoid losing a win when two tabs finish at the same time.
  function key(name, id) {
    return "eraofarcane.solo.win." + JSON.stringify([name.trim(), id]);
  }
  function localWins(name, opponents) {
    try {
      return opponents.filter(p => localStorage.getItem(key(name, p.id)) === "1").map(p => p.id);
    } catch { return []; }
  }
  function recordLocalWin(name, state, slot) {
    // A duel's player view omits mode. Only team matches send it.
    if (!name?.trim() || !state?.local_bot_match || !state.bot_opponent || state.mode === "2v2" ||
        state.phase !== "game_over" || slot < 0 || state.winner !== slot || !state.bot_profile) return;
    try { localStorage.setItem(key(name, state.bot_profile), "1"); }
    catch { /* Allow play without local storage. */ }
  }
  return {profiles, localWins, recordLocalWin};
})();
