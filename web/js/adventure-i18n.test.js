const test = require("node:test");
const assert = require("node:assert/strict");
const I = require("./i18n.js");
const river = require("./adventure-story.js");
const chart = require("./adventure-routes.js");
const foes = require("../../server/adventure/content/foes.json");
global.window = global;
require("../i18n/common.js");
require("../i18n/companions.js");
require("../i18n/adventure.js");

const han = /\p{Script=Han}/u;
const numbers = text => (text.match(/\d+/g) || []).sort();
function verify(value, path) {
  if (value && typeof value === "object") {
    for (const key of Object.keys(value)) verify(value[key], path + "." + key);
  } else if (typeof value === "string" && han.test(value)) {
    I.setLanguage("zh-CN");
    assert.equal(I.t(path, value), value);
    I.setLanguage("en");
    const en = path.endsWith(".element") ? I.element(value) : I.t(path, value);
    assert.doesNotMatch(en, han, path);
    assert.deepEqual(numbers(en), numbers(value), path);
    assert.doesNotMatch(I.message(value), han, path);
  }
}

for (const id of ["book", "crown", "moon"]) {
  test("public adventure text, hero cards, numbers and fallback: " + id, () => {
    const {journey, nodes, packs, relics} = require("../../server/adventure/content/" + id + ".json");
    verify(id === "book" ? {...river.journey, ...journey} : journey, "journey." + (id === "book" ? "river" : id));
    verify(packs, "journey.packs");
    verify(relics, "journey.relics");
    for (const [key, node] of Object.entries(nodes)) {
      verify({...river.places[key], ...node, threat: foes[key].threat}, "journey.nodes." + key);
      const card = {number: "adventure-" + key, name: node.enemy, description: node.description};
      assert.equal(I.field(card), I.message(card.name));
      assert.equal(I.field(card, "description"), I.message(node.description));
      assert.equal(I.field({...card, hidden:true}, "description"), "");
      assert.equal(I.field({...card, name: "未来版"}), "未来版");
    }
  });
}

test("adventure announcements translate known messages only", () => {
  I.setLanguage("en");
  assert.equal(I.message("北门残旗 · 额外获得 1 火"), "North Gate Banner · Gain 1 extra Fire");
  assert.equal(I.message("黑松林 · 火焰精灵获得1层点燃"), "Blackpine Wood · Fire Sprite gains 1 stack of Burn");
  assert.equal(I.message("黑松林 · 未知卡获得1层点燃"), "黑松林 · 未知卡获得1层点燃");
  assert.equal(I.message("黑松林 · 未知效果"), "黑松林 · 未知效果");
});

test("changing language preserves the route, chart branches and rewards", () => {
  for (const [id, variant, end, route, choices] of [
    ["crown", "siege", "c_throne", ["c_gate","c_armory","c_canal"], ["c_bell"]],
    ["moon", "banquet", "m_cup", ["m_rose","m_pool","m_feast","m_pines"], ["m_grave"]],
  ]) {
    const {journey, nodes} = require("../../server/adventure/content/" + id + ".json");
    const run = {variant, route, choices};
    I.setLanguage("zh-CN");
    const zh = chart(journey, nodes, run, choices[0]);
    assert.match(zh.consequence(end), han);
    I.setLanguage("en");
    const en = chart(journey, nodes, run, choices[0]);
    assert.deepEqual(zh.paths, en.paths);
    assert.doesNotMatch(en.progress, han);
    for (const key of Object.keys(nodes)) {
      assert.equal(zh.status(key), en.status(key));
      assert.deepEqual(zh.gifts(key), en.gifts(key));
      assert.doesNotMatch(en.title(key) + en.consequence(key), han);
    }
  }
});
