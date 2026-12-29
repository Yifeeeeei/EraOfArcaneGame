const test = require("node:test");
const assert = require("node:assert/strict");
const I = require("./i18n.js");
const store = require("./deck-store.js");
global.window = global;
require("../i18n/common.js");
require("../i18n/decks.js");
require("../i18n/presets.js");

const han = /\p{Script=Han}/u;

test("all deck size warnings keep their counts and translate as complete messages", () => {
  for (const hero of ["", "4511003"]) {
    for (const n of [0, 13, 30, 31]) {
      for (const k of [0, 10, 11]) {
        const warning = store.sizeWarning({hero, main:Array(n), skills:Array(k)});
        if (!warning) continue;
        for (const raw of [warning, "请调整卡组（" + warning + "）"]) {
          I.setLanguage("zh-CN");
          assert.equal(I.message(raw), raw);
          I.setLanguage("en");
          const en = I.message(raw);
          assert.doesNotMatch(en, han);
          assert.deepEqual(en.match(/\d+/g), raw.match(/\d+/g));
        }
      }
    }
  }
  assert.equal(I.message("请调整卡组（未知提示）"), "请调整卡组（未知提示）");
});

test("import, backup, and validation errors retain card IDs", () => {
  I.setLanguage("en");
  const trials = [
    () => store.parse("bad format"),
    () => store.parse("1 // //"),
    () => store.parse("4511003 4511003 // //"),
    () => store.checkDerivedZones(store.parse("4511003 // 1001101 //")),
    () => store.checkDerivedZones(store.parse("4511003 // // // 1121001")),
    () => store.load({getItem:()=>"{!"}),
    () => store.load({getItem:()=>"{}"}),
  ];
  for (const run of trials) {
    assert.throws(run, error => {
      const source = error.message;
      for (const prefix of ["", "备份恢复失败：", "已保存卡组无法读取："]) {
        const en = I.message(prefix + source);
        assert.doesNotMatch(en, han);
        assert.deepEqual(en.match(/\d+/g), source.match(/\d+/g));
      }
      return true;
    });
  }
  assert.equal(I.message("card 1121001 (伙伴) is not a skill"), "card 1121001 (Companion) is not a skill");
  assert.equal(I.message("card 4511003 (人物) cannot be in main deck"), "card 4511003 (Hero) cannot be in main deck");
  assert.equal(I.message("已追加恢复 1 套卡组"), "Restored 1 deck to your library.");
  assert.equal(I.message("已追加恢复 2 套卡组"), "Restored 2 decks to your library.");
});

test("only unmodified official titles with a matching source ID are localized", () => {
  for (const recipe of require("../assets/preconstructed-decks.json").decks) {
    const data = store.useRecipe({decks:[]}, recipe);
    const deck = data.decks[0];
    const name = store.recipeName(recipe);
    assert.equal(deck.name, name);
    I.setLanguage("en");
    assert.equal(I.deckName(deck), window.ArcaneRecipes[recipe.id].displayName);
    assert.equal(I.deckName({name}), name);
    assert.equal(I.deckName({...deck, name:"未命名卡组"}), "未命名卡组");
    I.setLanguage("zh-CN");
    assert.equal(I.deckName(deck), name);
    assert.equal(deck.code, store.encode(store.parse(recipe.deckCode)));
  }
});
