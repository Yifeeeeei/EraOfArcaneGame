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

test("plugin discovery is live while optional deck ratings are cached and retried", async () => {
  const entry = catalog.decks[0];
  const heroNumber = entry.deckCode.split(" ")[0];
  const opponent = {id:"champion", name:"冠军", heroNumber, recipe:entry.id};
  let available = [opponent];
  let attempts = 0;
  const guide = browser(async url => {
    if (url === "/api/bots") return available;
    if (!attempts++) throw Error("offline");
    return catalog;
  });
  assert.equal((await guide.profiles())[0].stars, null);
  assert.equal((await guide.profiles())[0].stars, entry.stars);
  available = [{...opponent, heroNumber:"0000000"}];
  assert.equal((await guide.profiles())[0].stars, null);
  available = [];
  assert.equal((await guide.profiles()).length, 0);
  assert.equal(attempts, 2);
});

test("legacy official decks and third-party opponents with the same name stay distinct", async () => {
  const entry = catalog.decks.find(d => d.id.startsWith("王权纷争/"));
  const old = {id:"legacy", name:entry.name+" · 测试", heroNumber:entry.deckCode.split(" ")[0]};
  const other = {...old, id:"custom/legacy", supportsBase:true};
  const guide = browser(async url => url === "/api/bots" ? [old, other] : catalog);
  const rows = await guide.profiles();
  assert.equal(rows[0].stars, entry.stars);
  assert.equal(rows[1].stars, null);
  const base = await guide.profiles(true);
  assert.deepEqual(base.map(p => p.id), [other.id]);
});

test("catalog failure and no registered service are different states", async () => {
  const guide = browser(async () => ({}));
  await assert.rejects(guide.profiles(), /无法读取 AI 列表/);
});

test("standalone progress counts distinct personal 1v1 wins and ignores cloud matches", () => {
  const guide = browser();
  const win = {phase:"game_over", winner:1, bot_profile:"custom/fire", bot_opponent:true, local_bot_match:true};
  const roster = [{id:win.bot_profile}, {id:"another/fire"}];
  for (const change of [{winner:0}, {winner:-2}, {mode:"2v2"}, {phase:"main"}, {bot_profile:""},
    {bot_opponent:false}, {local_bot_match:undefined}]) {
    guide.recordLocalWin("术士", {...win, ...change}, 1);
  }
  assert.equal(guide.localWins("术士", roster).length, 0);
  guide.recordLocalWin(" 术士 ", win, 1);
  guide.recordLocalWin("术士", win, 1);
  assert.deepEqual(guide.localWins("术士", roster), [win.bot_profile]);
  assert.equal(guide.localWins("术士", roster.slice(1)).length, 0);
  assert.equal(guide.localWins("另一人", roster).length, 0);
});
