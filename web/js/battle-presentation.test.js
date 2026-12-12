const { test } = require("node:test");
const assert = require("node:assert/strict");
const P = require("./battle-presentation.js");

test("an aura can suppress a stack without clearing its duration", () => {
  const unit = {statuses:{眩晕:2,冷却:1},suppressed_statuses:["眩晕"]};
  assert.equal(P.activeStatus(unit, "眩晕"), false);
  assert.equal(P.activeStatus(unit, "冷却"), true);
  assert.equal(P.statuses(unit, true)[0].label,"眩晕2（暂不生效）");
  assert.equal(P.statuses(unit)[0].suppressed,true);
  delete unit.suppressed_statuses;
  assert.equal(P.activeStatus(unit, "眩晕"), true);
  assert.equal(P.statuses(unit)[0].label,"眩晕2");
});

test("public record distinguishes attack value, blocked and actual damage", () => {
  const render = (type, data, player=-1) => P.publicEvent({type, player, data}, seat => "席" + seat);
  const target = {owner:2, name:"单位"};
  assert.equal(render("spell_hit", {attacker:0, damage:4}).text, "席0 · 攻击 4");
  assert.equal(render("shield_block", {owner:2, broken:true, shield:0, prevented:1}).text, "席2 · −1，剩余 0");
  assert.equal(render("damage_prevented", {target,amount:3}).text, "席2 · 单位 · 3 点");
  assert.equal(render("damage", {target,amount:1, remaining:0}).text, "席2 · 单位 · 生命 −1，剩余 0");
  assert.equal(render("consume", {player:1, gained:{无:1}, strict_arcane_gained:2}).text, "席1 · 奥术 +3");
  assert.equal(render("counter_set", {player:2,card:{name:"隐藏"}}).text, "席2");
  assert.equal(render("draw_card", {card:{name:"隐藏"}}, 2), null);
  assert.equal(render("seat_presence", {}), null);
});

test("bound skills retain physical identity and their host on every visible field zone", () => {
  const host = id => ({instance_id:id, bound_skills:[{instance_id:"spell-" + id, number:"3111001"}]});
  const board = {
    hero:host("hero"), units:[[host("hero"), host("unit")]], terrain:[[host("terrain")]],
    equipment:[null, host("item"), {...host("secret"), is_hidden:true}], skills:[host("skill")],
  };
  assert.deepEqual(P.boundSkillEntries(board).map(row => row.host.instance_id),
    ["hero","unit","skill","terrain","item"]);
  assert.deepEqual(P.boundSkillEntries({...board,defeated:true}), []);
});

test("life bars use the current maximum and clamp overkill and partial snapshots", () => {
  assert.equal(P.lifePercent({current_life: 4, max_life: 8, life: 6}), "50%");
  assert.equal(P.lifePercent({current_life: -2, life: 6}), "0%");
  assert.equal(P.lifePercent({current_life: 9, life: 6}), "100%");
  assert.equal(P.lifePercent({current_life: 4}), "0%");
});

test("five-slot pages preserve actual slot indexes, gaps and bound-skill separation", () => {
  const cards = Array.from({ length: 7 }, (_, i) => ({ instance_id: `s${i}` }));
  cards[2] = null;
  const bound = Array.from({ length: 6 }, (_, i) => ({ instance_id: `b${i}` }));
  const pages = P.slotPages(cards, 7, bound);
  assert.equal(pages.length, 4);
  assert.ok(pages.every((page) => page.entries.length === 5));
  assert.equal(pages[0].entries[2].card, null);
  assert.equal(pages[1].entries[1].index, 6);
  assert.equal(pages[1].entries[1].card.instance_id, "s6");
  assert.equal(pages[1].entries[2].card, null);
  assert.equal(pages[2].kind, "bound");
  assert.equal(pages[3].entries[0].card.instance_id, "b5");
  assert.equal(P.cardPage(pages, "b5"), 3);
  assert.equal(P.cardPage(pages, "missing"), -1);
  assert.equal(P.slotPages([], 99, [], "装备").length, 20);
  assert.equal(
    P.slotPages(cards, 5).length,
    2,
    "cards awaiting a capacity cleanup remain visible",
  );
});

test("battle badges keep important states; full inspection preserves the other public labels", () => {
  const card = {
    is_horizontal: true,
    statuses: {
      祈祷之焰标记物: 3,
      精通: 2,
      冷却: 1,
      眩晕: 1,
      点燃: 2,
      internal_counter: 5,
    },
  };
  assert.deepEqual(
    P.statuses(card).map((s) => s.label),
    ["横置", "眩晕", "点燃2", "冷却", "精通2"],
  );
  assert.ok(P.statuses(card, true).some((s) => s.label === "祈祷之焰标记物3"));
  assert.ok(!P.statuses(card, true).some((s) => s.label.includes("internal")));
  assert.deepEqual(P.statuses({ ...card, is_hidden: true }, true), []);
  assert.equal(P.statuses(card, false, 2).length, 2);
});

test("targeting follows structured needs_target for all skill categories", () => {
  for (const is_sorcery of [true, false]) {
    assert.equal(
      P.needsTarget({ is_sorcery, needs_target: false, power: 8 }),
      false,
    );
    assert.equal(
      P.needsTarget({ is_sorcery, needs_target: true, power: 0 }),
      true,
    );
  }
  assert.equal(P.needsTarget(null), false);
});
test("combat stats show the current value, including zero and decreases", () => {
  const card = { base_attack: 3, attack: 3, current_attack: 0, base_power: 4, power: 6 };
  assert.deepEqual(P.combatStats(card).map(stat => stat.title), ["攻击 0（-3）", "威力 6（+2）"]);
  assert.deepEqual(P.combatStats({ ...card, is_hidden: true }), []);
});

test("a card's next main attack preview yields to a declared spell contribution", () => {
  const card = { base_attack: 1, current_attack: 2, base_power: 2, power: 2, next_attack_power: 4 };
  assert.deepEqual(P.combatStats(card).map(stat => stat.title), ["攻击 2（+1）", "下次主攻威力 4（+2）"]);
  assert.equal(P.combatStats(card, 2)[1].title, "威力 2");
  assert.equal(P.combatStats(card, 0)[1].title, "威力 0（-2）");
});

test("normal consumption and tap abilities use distinct action labels", () => {
  const pickaxe = { has_per_turn: true, per_turn_requires_tap: true, per_turn_label: "消耗翻取" };
  assert.equal(P.consumeActionLabel(pickaxe), "消耗（无负载）");
  assert.equal(P.abilityLabel(pickaxe, "per_turn"), "消耗翻取");
  assert.equal(P.abilityLabel({ ...pickaxe, per_turn_label: "消耗" }, "per_turn"), "消耗发动");
  assert.equal(P.abilityLabel({ ...pickaxe, per_turn_label: "回合技" }, "per_turn"), "消耗发动");

  const tapUltimate = { has_ultimate: true, ultimate_requires_tap: true, elements_gain: { 火: 1 } };
  assert.equal(P.consumeActionLabel(tapUltimate), "消耗取元素");
  assert.equal(P.abilityLabel(tapUltimate, "ultimate"), "消耗发动绝技");
  assert.equal(P.consumeActionLabel({ elements_gain: { 火: 1 } }), "消耗");
});
