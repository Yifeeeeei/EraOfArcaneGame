const {test} = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

function tab(saved = {}) {
  const events = [], listeners = {}, storage = new Map();
  const key = "eraofarcane.preferences.v1";
  storage.set(key, JSON.stringify(saved));
  const page = {
    localStorage: { getItem: k => storage.get(k), setItem: (k, v) => storage.set(k, v) },
    document: { title: "奥术纪元 · 大厅", documentElement: { classList:{ toggle() {} }, dataset:{} }, addEventListener() {} },
    addEventListener: (k, cb) => (listeners[k] ??= []).push(cb),
    dispatchEvent: e => events.push(e),
    CustomEvent: class { constructor(type, data) { Object.assign(this, {type}, data); } },
  };
  page.window = page;
  const load = name => vm.runInNewContext(fs.readFileSync(path.join(__dirname, name), "utf8"), page);
  load("i18n.js");
  load("arcane-ui.js");
  return { page, events, storage, key, listeners, load, ui:page.ArcaneUI, i:page.ArcaneI18n };
}

test("old preferences and invalid locales stay Chinese, a language save has no audio/layout event", () => {
  const {page, ui, i, load, events} = tab({language:"xx", fanSpread:88, muted:true, other:12});
  load("../i18n/common.js");
  assert.equal(i.language,"zh-CN");
  assert.equal(ui.save({...ui.preferences(),language:"en"}),true);
  assert.equal(page.document.title,"Era of Arcane · Lobby");
  assert.equal(page.document.documentElement.lang,"en");
  assert.equal(events.length,0);
  assert.equal(ui.preferences().fanSpread,88);
  assert.equal(ui.preferences().other,12);
  assert.equal(ui.preferences().muted,true);
  assert.equal(i.t("absent","原文"),"原文");
  assert.equal(i.t("common.settings","旧设置"),"旧设置");
  assert.equal(i.format("{n} {n|card|cards} · {name}",{n:2,name:"{n}"}),"2 cards · {n}");
});

test("use an exact card revision only, never inspect the name on a hidden card", () => {
  const {i, load} = tab({language:"en"});
  const card = Object.freeze({number:"3511010",name:"破晓",description:"旧版"});
  assert.equal(i.field(card),"破晓");
  load("../i18n/skills.js");
  load("../i18n/common.js");
  assert.equal(i.field(card),"Dawn");
  assert.equal(i.field(card,"description"),"旧版");
  assert.equal(i.field({is_hidden:true, get name(){throw Error("private");}}),"Face-down Card");
  i.setLanguage("zh-CN");
  for (const text of ["dAwN","破晓","3511010"]) assert.equal(i.search(card,text), true);
  assert.equal(i.field(card),"破晓");
});

test("translated rulings, historical prompts and connection failures follow the current locale", () => {
  const {i, load} = tab({language:"en"});
  for (const name of ["common","engine","rooms","keywords","adventure","battle","items","skills"]) load("../i18n/" + name + ".js");
  const prompt = "选择1张入场花费大于等于4的火焰伙伴加入手牌";
  const warning = "无法读取房间：Failed to fetch";
  assert.match(i.message(prompt), /4 or more/);
  assert.match(i.message("雷光战士:每件雷光道具可选择1项奖励"), /may choose/);
  assert.match(i.message("元素附魔:选择1个敌方法术虚弱1"), /Elemental Enchantment.*1 enemy spell.*Weaken 1/);
  assert.equal(i.message("供奉之炬:选择要移出游戏的火焰法术"), i.message("祀祭之炬:选择要移出游戏的火焰法术"));
  assert.match(i.message("每层虚弱使该法术的威力减 1，最低为 0。"), /on a spell reduces its Power/);
  assert.match(i.message(warning), /load the room.*Failed to fetch/);
  assert.match(i.message("卡牌数据加载失败：Failed to fetch"), /load card data.*Failed to fetch/);
  assert.match(i.message("战斗进度暂时无法保存，正在重试。"), /Retrying/);
  assert.match(i.message("无法还原这场战斗，原记录已保留。请检查游戏版本与存档。 (command 17)"), /restore.*command 17/);
  i.setLanguage("zh-CN");
  assert.equal(i.message(warning), warning);
  assert.equal(i.message(prompt), prompt);
});

test("room options keep protocol values while rendered rules change", () => {
  const {page, i, load} = tab();
  for (const name of ["../i18n/common.js","room-ui.js"]) load(name);
  const room = Object.freeze({version:"王权纷争",turn_seconds:90,disconnect_seconds:0});
  const before = page.ArcaneRoomUI.rules(room);
  i.setLanguage("en");
  assert.equal(page.ArcaneRoomUI.rules(room),"Royal Conflict · Turn 90s · Reconnect Unlimited");
  assert.equal(room.version,"王权纷争");
  i.setLanguage("zh-CN");
  assert.equal(page.ArcaneRoomUI.rules(room),before);
});
