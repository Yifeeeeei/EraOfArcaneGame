const test = require("node:test");
const assert = require("node:assert/strict");

global.window = globalThis;
const I = require("./i18n.js");
for (const file of ["common", "keywords", "skills", "items", "companions", "battle", "decisions", "engine"]) {
  require("../i18n/" + file + ".js");
}

test("the engine's original prompts and errors survive language changes", () => {
  const pairs = [
    ["供奉之炬:选择要移出游戏的火焰法术", "Offering Torch · Choose a Fire spell to banish."],
    ["选择最多2个敌方法术虚弱2", "Choose up to 2 enemy spells to gain Weaken 2."],
    ["装备 2", "Equipment 2"],
    ["支付1点无负载", "Pay 1 Arcane Element Yield"],
    ["触发3", "Trigger 3"],
    ["重置月之辉", "Ready Moonlight"],
    ["选择月之辉的方阵", "Choose a square for Moonlight."],
    ["是否发动盖放的「月之辉」？", "Activate the face-down Moonlight?"],
    ["主防 月之辉 · 当前 8 威，需 10 威。可继续强化，或不选牌结束。",
      "Defense Spell Moonlight · 8 Power now, 10 required. Keep boosting or select no cards to finish."],
    ["必须分配全部3点暗负载", "You must distribute the full 3 points of Dark Element Yield."],
    ["月之辉 is horizontal", "Moonlight is exhausted."],
    ["invalid target position", "Invalid target space."],
  ];
  for (const lang of ["zh-CN", "en", "zh-CN"]) {
    I.setLanguage(lang);
    for (const [source, target] of pairs) {
      assert.equal(I.message(source), lang === "en" ? target : source);
    }
  }
});

test("nested conditions, counters and devour requirements retain their values", () => {
  I.setLanguage("en");
  for (const number of ["adventure-book", "adventure-c_boot", "adventure-m_lace"]) {
    assert.equal(I.field({number, description:"重置月之辉"}, "description"), "Ready Moonlight");
    assert.equal(I.field({number, description:"重置旧技能"}, "description"), "重置旧技能");
  }
  assert.equal(I.message("虚弱层数不足，需要3层，当前有1层"),
    "Not enough stacks of Weaken. Need 3, have 1.");
  assert.equal(I.message("月之辉 · 入场前吞噬1 个火属性伙伴，至少 2 点无负载"),
    "Moonlight · Devour before entry — 1 Fire Companion, At least 2 Arcane Element Yield");
  assert.equal(I.message("需要满足所有条件，但 1 个条件未满足: 没有手牌"),
    "All conditions are required. 1 condition is unmet — No cards in hand.");
  assert.equal(I.message("弃牌至手牌上限（需弃1张）"), "Discard 1 card to reach your hand limit.");
  assert.equal(I.message("弃牌至手牌上限（需弃2张）"), "Discard 2 cards to reach your hand limit.");
});

test("player names and unrecognized revisions stay literal", () => {
  I.setLanguage("en");
  for (const name of ["敌方", "月之辉", "阿风 · {row}"]) {
    assert.equal(I.message(name + " · 第1列第2排"), name + " · Column 1, row 2");
  }
  for (const source of ["新版本词条", "选择未收录卡的方阵", "触发3?", "私有：是否发动盖放的「月之辉」？"]) {
    assert.equal(I.message(source), source);
  }
});
