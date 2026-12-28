const {test} = require("node:test");
const assert = require("node:assert/strict");
const {readFileSync} = require("node:fs");
const vm = require("node:vm");
const catalog = require("../assets/preconstructed-decks.json");

function browser(request = async () => catalog) {
  const data = new Map();
  const localStorage = {
    getItem: key => data.get(key),
    setItem: (key, value) => data.set(key, value),
  };
  const source = readFileSync(require.resolve("./bot-profiles.js"), "utf8");
  return vm.runInNewContext(source + "\nArcaneBotGuide", {localStorage, ArcaneUI:{request}});
}

test("every opponent has a matching catalog entry, including the tournament deck", async () => {
  let attempts = 0;
  const guide = browser(async () => {
    if (!attempts++) throw Error("offline");
    return catalog;
  });
  assert.equal((await guide.ratedProfiles()).length, 9);
  const profiles = await guide.ratedProfiles();
  assert.equal(new Set(profiles.map(p => p.id)).size, 9);
  for (const p of profiles) {
    const entry = catalog.decks.find(d => d.id === p.recipe);
    assert.ok(entry?.deckCode.startsWith(p.heroNumber + " "), p.id);
    assert.equal(p.stars, entry.stars);
    assert.ok(p.stars >= 1 && p.stars <= 5);
  }
});

test("standalone progress counts distinct personal 1v1 wins and ignores cloud matches", () => {
  const guide = browser();
  const win = {phase:"game_over", winner:1, mode:"1v1", bot_profile:"tournament-fire-v1", bot_opponent:true, local_bot_match:true};
  for (const change of [{winner:0}, {winner:-2}, {mode:"2v2"}, {phase:"main"}, {bot_profile:"unknown"},
    {bot_opponent:false}, {local_bot_match:undefined}]) {
    guide.recordLocalWin("术士", {...win, ...change}, 1);
  }
  assert.equal(guide.localWins("术士").length, 0);
  guide.recordLocalWin(" 术士 ", win, 1);
  guide.recordLocalWin("术士", win, 1);
  assert.deepEqual([...guide.localWins("术士")], [win.bot_profile]);
  assert.equal(guide.localWins("另一人").length, 0);
});
