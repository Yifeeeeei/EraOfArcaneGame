const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

global.window = globalThis;
const I = require("./i18n.js");
for (const file of ["common", "keywords", "skills", "items", "companions", "battle", "decisions", "engine", "events"]) {
  require("../i18n/" + file + ".js");
}
const P = require("./battle-presentation.js");
const {coordinate} = require("./board-view.js");
const boardName = seat => seat ? "敌方" : "己方";
const render = (type, data, options) => P.publicEvent({type, player:-1, data}, boardName, {coordinate, ...options});
const moonlight = Object.freeze({name:"月之辉", number:"3521013"});
const secret = Object.freeze({is_set_counter:true, get name() { assert.fail("Hidden card was inspected"); }});

test("public history keeps the visible faces and coordinates at event time", () => {
  I.setLanguage("zh-CN");
  const target = {type:"unit", position:{col:2, row:0}};
  const source = {card_name:"破晓", card_number:"3511010"};
  const row = render("spell_cast", {attacker:0, skill:moonlight, power_sources:[source, secret], target, power:7});
  const zh = "己方 · 月之辉 · 强化 破晓 · 威力 7 · → 3列1排";
  assert.equal(row.text, zh);
  source.card_name = "新卡";
  target.position.col = 1;
  I.setLanguage("en");
  assert.equal(row.label, "Declare Spell");
  assert.equal(row.text, "Your Side · Moonlight · Boost Dawn · Power 7 · → C3 R1");
  I.setLanguage("zh-CN");
  assert.equal(row.text, zh);
  assert.equal(row.label, "声明法术");
});

test("logs distinguish system seat labels, nicknames, card revisions and hidden information", () => {
  I.setLanguage("en");
  assert.equal(render("ability_used", {player:0, card:secret}).text, "Your Side");
  assert.equal(render("set_counter", {player:0, slot:3, card:moonlight}).text, "Your Side · Slot 4");
  assert.equal(render("consume", {player:0, strict_arcane_gained:2}, {findCard:() => secret}).text,
    "Your Side · Arcane +2");
  assert.equal(render("summon", {player:1, card:moonlight}, {team:true}).text, "敌方 · Moonlight");
  assert.equal(render("summon", {player:0, card:moonlight}, {spectator:true}).text, "己方 · Moonlight");
  assert.equal(render("deck_reveal", {cards:[secret, {...moonlight, number:"old"}, moonlight]}).text,
    "月之辉, Moonlight");
  assert.equal(render("search_card", {player:1, card:moonlight}), null);
  assert.equal(render("search_reveal", {player:1, card:secret}), null);
  assert.equal(P.publicEvent({type:"search_reveal", player:1, data:{card:secret}}, boardName), null);
  const reveal = render("search_reveal", {player:1, card:moonlight, source:{name:"破晓"}});
  assert.equal(reveal.text, "Enemy · Dawn");
  assert.equal(reveal.revealed, moonlight);
});

test("defense, damage, payment, substitutions and status changes use distinct templates", () => {
  I.setLanguage("en");
  const target = {...moonlight, owner:1};
  const pairs = [
    ["defense_attempt", {player:1, attack_power:8, defense_power:4, overexerted:1, power_sources:[{card_name:"月之辉"}]},
      "Enemy · Moonlight · Defense 4 / Incoming 8 · Overexert ×1"],
    ["damage", {target, amount:2, remaining:0}, "Enemy · Moonlight · Life −2, 0 left"],
    ["damage_prevented", {target, amount:3}, "Enemy · Moonlight · 3 damage"],
    ["shield_block", {owner:0, prevented:2, shield:1}, "Your Side · −2, 1 left"],
    ["game_over", {winner:0, actor:1, reason:"surrender"}, "Enemy conceded · Your Side won"],
    ["effect_trigger", {effect:"apply_status", target, status:"冻结", amount:2}, "Moonlight · Freeze +2"],
    ["cloud_top_trading_house_draw", {count:1}, "Draw 1 card from the opponent’s deck"],
  ];
  for (const [type, data, expected] of pairs) {
    const row = render(type, data);
    assert.equal(row.text, expected);
    assert.doesNotMatch(row.label, /\p{Script=Han}/u);
  }
});

test("status identifiers, slot kinds and stats stay stable in English", () => {
  I.setLanguage("en");
  const status = P.statuses({statuses:{眩晕:2}, suppressed_statuses:["眩晕"]}, true)[0];
  assert.deepEqual(status, {name:"眩晕", label:"Stun 2 (inactive)", suppressed:true});
  assert.equal(P.statuses({statuses:{cannot_use_skill_until_turn:6}})[0].label, "Skills locked");
  const stat = P.combatStats({attack:1, current_attack:3, power:2})[0];
  assert.deepEqual(stat, {key:"attack", label:"Attack", short:"ATK", value:3, change:2, title:"Attack 3 (+2)"});
  const page = P.slotPages([], 5, [moonlight])[1];
  assert.equal(page.kind, "bound");
  assert.equal(page.label, "Bound Skills");
  assert.equal(P.decisionMessage("can select at most 2"), "Choose at most 2.");
  assert.equal(P.abilityLabel({ultimate_requires_tap:true}, "ultimate"), "Exhaust for Ultimate");
  assert.equal(P.consumeActionLabel({}), "Exhaust");
});

function loadScript(name, context) {
  context.window = context;
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, name), "utf8"), context);
}

test("live effect labels switch without replaying an event or reading a hidden face", () => {
  I.setLanguage("zh-CN");
  const children = [];
  const layer = {
    append: node => children.push(node),
    querySelectorAll: () => children,
    getBoundingClientRect: () => ({left:0, top:0, width:300, height:200}),
  };
  const context = {
    ArcaneI18n:I, addEventListener() {}, setTimeout() {}, matchMedia:() => ({matches:false}),
    document:{
      addEventListener() {},
      createElement:() => ({style:{setProperty() {}}, setAttribute() {}}),
      querySelector:selector => selector === ".vfx-layer" ? layer : null,
    },
  };
  loadScript("battle-effects.js", context);
  const feedback = card => context.ArcaneEffects.event({type:"ability_used", data:{card, ability:"ultimate"}});
  feedback(moonlight);
  feedback(secret);
  context.ArcaneEffects.event({type:"turn_start", data:{turn_number:2}});
  assert.deepEqual(children.map(child => child.textContent), ["月之辉 · 绝技", "第 2 回合"]);
  I.setLanguage("en");
  assert.deepEqual(children.map(child => child.textContent), ["Moonlight · Ultimate", "Turn 2"]);
});

test("language changes during a drag preserve pointer capture and the selected square", () => {
  I.setLanguage("zh-CN");
  const listeners = {}, title = {}, label = {};
  const cell = {dataset:{col:"1", row:"2", coordinate:"2列3排"},
    closest:selector => selector.includes("unit-cell") ? cell : null};
  const copy = {querySelector:selector => selector.includes("fan-card-status") ? title : {remove() {}, addEventListener() {}}};
  const face = {getBoundingClientRect:() => ({left:0, top:0, width:100}), cloneNode:() => copy};
  const source = {dataset:{}, isConnected:true, addEventListener() {}, setPointerCapture() {}, hasPointerCapture:() => false,
    querySelector:() => face};
  const ghost = {style:{setProperty() {}}, classList:{toggle() {}}, setAttribute() {}, append() {}, remove() {}};
  let lifted = false, drops = 0;
  const context = {
    ArcaneI18n:I, ArcaneBoardView:{coordinate}, ArcaneUI:{}, innerHeight:800, AbortController, setTimeout() {},
    addEventListener(type, fn) { listeners[type] = fn; },
    document:{
      body:{dataset:{}, append() {}}, querySelectorAll:() => [cell],
      createElement() { if (lifted) return label; lifted = true; return ghost; },
      elementFromPoint:() => cell,
    },
  };
  loadScript("board-drag.js", context);
  const pointer = {isPrimary:true, pointerId:1, button:0, clientX:0, clientY:0, target:cell, currentTarget:source};
  context.ArcaneBoardDrag.start(pointer, {...moonlight, action:"summon", valid:() => true, allowed:() => true,
    replacements:[]}, () => drops++);
  listeners.pointermove({...pointer, clientX:60, buttons:1, preventDefault() {}});
  assert.equal(title.textContent, "月之辉");
  assert.equal(label.textContent, "松手召唤 · 2列3排");
  I.setLanguage("en");
  assert.equal(title.textContent, "Moonlight");
  assert.equal(label.textContent, "Release to summon · C2 R3");
  assert.equal(cell.dataset.dropHere, "active");
  assert.equal(drops, 0);
  listeners.pointerup({...pointer, clientX:60});
  assert.equal(drops, 1);
  I.setLanguage("zh-CN");
  assert.equal(title.textContent, "Moonlight");
});
