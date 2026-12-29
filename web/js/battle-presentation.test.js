const { test } = require("node:test");
const assert = require("node:assert/strict");
const P = require("./battle-presentation.js");

test("选择失败提示保留数量限制和卡牌专属说明", () => {
  assert.equal(P.decisionMessage("must select at least 1"), "至少选择 1 项。");
  assert.equal(P.decisionMessage("can select at most 12"), "最多选择 12 项。");
  assert.equal(P.decisionMessage("此选择不可取消"), "此选择不可取消");
});

test("神谕卷轴荣耀作为主防或强化时，选定支援前提示威力待定", () => {
  const scroll = { instance_id:"s", power:0, preparation:"companion_support", is_spell_scroll:true };
  const fire = { instance_id:"f", power:3 };
  for (const quote of [P.attackPower, P.defensePower]) {
    assert.equal(quote(scroll, [], [], {}).pending, "待选择支援");
    assert.equal(quote(fire, [scroll], [], {}).pending, "待选择支援");
    assert.equal(quote(fire, [scroll], [], {s:6}).total, 9);
  }
});

test("缺口剑鞘提高每个己方回合首次无强化的主攻，先加威再结算倍率与虚弱", () => {
  const main = { instance_id:"m", power:5, statuses:{"虚弱":1},
    attack_power_plan:{main:5,scales:[[3,2]]} };
  const adventure = {relics:["scabbard"],used:[]};
  assert.equal(P.attackPower(main, [], [], {}, adventure).total, 10);
  assert.equal(P.attackPower(main, [{instance_id:"b", power:2}], [], {}, adventure).total, 9);
  assert.equal(P.attackPower({...main, is_sorcery:true}, [], [], {}, adventure), null);
  adventure.used.push("scabbard");
  assert.equal(P.attackPower(main, [], [], {}, adventure).total, 7);
  assert.equal(P.attackPower(main, [], [], {}, {...adventure, used:[]}).total, 10);
});

test("adventure warnings enter the public log once and keep the stated power", () => {
  const d = {type:"adventure", player:-1, data:{kind:"warning",message:"中列 · 5 威"}};
  assert.match(JSON.stringify(P.publicEvent(d, String)), /中列 · 5 威/);
  assert.equal(P.publicEvent({...d, player:0}, String), null);
});

test("冒险记录区分旅程能力、关卡事件和三卷各自的轮末效果", () => {
  for (const [kind, label, message] of [
    ["command", "军令", "先锋入列 · 获得 1 军令"],
    ["drum", "旅程能力", "擂鼓 · 消耗 3 军令"],
    ["moon", "旅程能力", "借月 · 支付 1 生命"],
    ["hazard", "关卡", "黑松林 · 伙伴获得1层点燃"],
    ["tide", "轮末", "暗河涨潮 · 第 13 轮结束"],
    ["tide", "轮末", "长夜将尽 · 第 13 轮结束"],
    ["tide", "轮末", "月蚀 · 第 13 轮结束"],
    ["miss", "归剑", "中列没有可选目标，剑光消散。"],
    ["unknown", "冒险", "新的旅程"],
  ]) {
    const entry = P.publicEvent({type:"adventure", player:-1, data:{kind, message}}, String);
    assert.equal(entry.label, label, kind);
    assert.equal(entry.text, message);
  }
});

test("attack previews use paired boosts, including zero power, and keep damage separate", () => {
  const main = {instance_id:"m", attack:99, power:1, effective_attack_power:3};
  const boost = {instance_id:"b", effective_attack_boost_power:3, effective_attack_boost_power_by_main:{m:5}};
  const scroll = {instance_id:"s", power:5};
  assert.equal(P.attackPower(main).total, 3);
  assert.deepEqual(P.attackPower(main, [boost, scroll]), {
    total:13, main:3, boost:10, powers:{m:3,b:5,s:5}, pending:"",
  });
  assert.equal(P.attackPower(main, [boost]).total, 8);
  assert.equal(P.attackPower({...main, is_sorcery:true}), null);
  assert.equal(P.attackPower(main, [{...boost, effective_attack_boost_power_by_main:{m:0}}]).total, 3);
  assert.match(P.attackPower(main, [{...boost, copies_spell:true}]).pending, /复制/);
});

test("defense applies shared charges once, before scaling, suppression, and weakening", () => {
  const main = {instance_id:"m", defense_power_plan:{main:6, charges:[0]}, effective_defense_power:6};
  const boost = {instance_id:"b", effective_defense_boost_power:5,
    defense_power_plan:{boost:5, charges:[0]}};
  const mods = [{amount:2, remaining_uses:1}];
  const preview = P.defensePower(main, [boost], mods);
  assert.deepEqual(preview.powers, {m:6, b:3});
  assert.equal(preview.total, 9);
  const scroll = {instance_id:"s", is_spell_scroll:true, statuses:{虚弱:1},
    defense_power_plan:{boost:5, by_main:{m:7}, charges:[0], scales:[[1,2]]}};
  assert.equal(P.defensePower(main, [scroll], mods).powers.s, 2);
  assert.equal(P.defensePower(main, [scroll], mods, {s:2}).powers.s, 3);
  assert.equal(P.defensePower(main, [{...scroll, suppressed_statuses:["虚弱"]}], mods).powers.s, 3);
  assert.equal(mods[0].remaining_uses, 1);
});

test("selected attack uses the total, explicit boost attack, and final zero floor", () => {
  const main = {instance_id:"m", effective_attack_power:5, attack_before_boosts:1, attack_power_step:5};
  const boost = {instance_id:"b", effective_attack_boost_power:4, attack:9, boost_attack_bonus:1};
  assert.equal(P.attackPower(main).attack, 2);
  assert.equal(P.attackPower(main, [boost]).attack, 3);
  assert.equal(P.attackPower(main, [boost, {instance_id:"c", power:1}]).attack, 4);
  assert.equal(P.attackPower({...main, attack_before_boosts:-2}, [boost]).attack, 0);
  assert.equal(P.attackPower(main, [{...boost, pending_stats:"待翻牌"}]).attack, undefined);
  assert.equal(P.combatStats({attack:1, current_attack:2}, 5, null, 0)[0].value, 0);
});

test("a full set doubles only the beam's own power before aura, weakening and boosts", () => {
  const main = {instance_id:"beam", attack_before_boosts:1, statuses:{虚弱:1},
    rainbow:{base:4, earth_power:3, fire_attack:2, full_scale:2},
    attack_power_plan:{main:5, scales:[[1,2]]}};
  const boosts = [{instance_id:"b", effective_attack_boost_power:3}];
  const quote = markers => P.attackPower(main, boosts, [], {}, null, null, markers);
  const markers = {火:2, 水:1, 气:1, 地:1, 光:1};
  // (4 + 3) * 2 + 1, then ceil(15/2) - 1, then add the boost.
  assert.equal(quote(markers).total, 10);
  assert.equal(quote(markers).attack, 5);
  assert.equal(quote({...markers, 光:0}).total, 6);
  assert.equal(quote({}).total, 5);
});

test("target, area, and scroll changes are evaluated before scaling in both roles", () => {
  const main = {instance_id:"m", attack_before_boosts:3, non_damaging_targets:["0:1:1"],
    attack_power_plan:{main:4, by_target:{"1:1:1":6}, outside_front:2, scroll_delta:[-1], scales:[[1,2]]}};
  const scroll = {instance_id:"b", power:1, is_spell_scroll:true};
  const target = {owner:1, key:"1:1:1", outsideFront:true};
  const quote = key => P.attackPower(main, [scroll], [], {}, null, key);
  assert.match(quote(null).pending, /目标/);
  assert.equal(quote(target).main, 4);
  assert.equal(quote({key:"1:1:0"}).main, 2);
  assert.equal(quote({key:"0:1:1"}).attack, 0);
  assert.equal(quote({...target, terrainOnly:true}).attack, 0);
  const defense = {instance_id:"d", defense_power_plan:{main:3, scroll_delta:[3]}};
  assert.equal(P.defensePower(defense, [scroll]).total, 7);
  assert.equal(P.defensePower(defense).total, 3);
});

test("only the first qualifying spell receives a shared charge before scaling and weaken", () => {
  const main = {instance_id:"m", attack_power_plan:{main:7, charges:[0]}};
  const boost = {instance_id:"b", statuses:{虚弱:1}, attack_power_plan:{
    charges:[0,1], boost:9, by_main:{m:11}, scales:[[1,2]],
  }};
  const mods = [{amount:4,remaining_uses:1}, {amount:2,remaining_uses:1}];
  const quote = P.attackPower(main, [boost], mods);
  assert.equal(quote.powers.b, 3); // ceil((11 - 4)/2) - 1
  assert.equal(quote.total, 10);
  assert.equal(P.attackPower(main, [boost], mods, {b:5}).total, 12);
  assert.equal(P.attackPower(main, [boost], mods).total, 10);
  assert.deepEqual(mods.map(m => m.remaining_uses), [1,1]);
});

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
  for (const defense_use of [false, true]) {
    const boost = render("spell_reaction", {player:1, card:{name:"火球术"}, effect:"ice_dissolve_boost", defense_use, boost_power:3, power:6});
    assert.equal(boost.label, defense_use ? "追加防御强化" : "追加攻击强化");
    assert.equal(boost.text, "席1 · 火球术 · +3 威 · 总威力 6");
  }
  assert.equal(render("spell_hit", {attacker:0, damage:4}).text, "席0 · 攻击 4");
  assert.equal(render("spell_hit", {attacker:0, power:7, damage:2}).text, "席0 · 威力 7 · 攻击 2");
  assert.equal(render("shield_block", {owner:2, broken:true, shield:0, prevented:1}).text, "席2 · −1，剩余 0");
  assert.equal(render("damage_prevented", {target,amount:3}).text, "席2 · 单位 · 3 点");
  assert.equal(render("damage", {target,amount:1, remaining:0}).text, "席2 · 单位 · 生命 −1，剩余 0");
  assert.equal(render("consume", {player:1, gained:{无:1}, strict_arcane_gained:2}).text, "席1 · 奥术 +3");
  assert.equal(render("counter_set", {player:2,card:{name:"隐藏"}}).text, "席2");
  assert.equal(render("draw_card", {card:{name:"隐藏"}}, 2), null);
  assert.equal(render("seat_presence", {}), null);
});

test("terrain destruction names the board and square without recording a unit's life loss", () => {
  const {coordinate} = require("./board-view.js");
  const data = {player:1, owner_id:0, position:{col:0,row:2}, card:{name:"城墙"}};
  const event = P.publicEvent({type:"terrain_destroyed", player:-1, data}, seat => "席" + seat, {coordinate});
  assert.deepEqual(event, {label:"地形摧毁", text:"席0 · 城墙 · 1列3排", tone:""});
});

test("public history identifies the committed spell combination, target and defense payment", () => {
  const {coordinate} = require("./board-view.js");
  const render = (type, data) => P.publicEvent({type, player:-1, data}, seat => "席" + seat, {coordinate});
  const power_sources = [{card_name:"火球术", is_main:true}, {card_name:"焚烧", is_main:false}];
  const target = {type:"unit", position:{col:0,row:2}};
  const cast = render("spell_cast", {cast_player:0, skill:{name:"火球术"}, power_sources, target, power:6});
  assert.equal(cast.text, "席0 · 火球术 · 强化 焚烧 · 威力 6 · → 1列3排");
  const defense = render("defense_attempt", {
    defender:1, attack_power:6, defense_power:4, overexerted:2,
    power_sources:[{card_name:"冰墙", is_main:true}, {card_name:"水盾", is_main:false}],
  });
  assert.equal(defense.text, "席1 · 冰墙 + 水盾 · 防御 4 / 来袭 6 · 透支 ×2");
  assert.equal(render("unit_moved", {card:{name:"火蝴蝶"}, from:target.position, to:{col:1,row:0}}).text,
    "火蝴蝶 · 1列3排 → 2列1排");
  const sorcery = render("spell_cast", {attacker:0, skill:{name:"治疗术"}, is_sorcery:true, power:0});
  assert.equal(sorcery.label, "施放咒术");
  assert.equal(sorcery.text, "席0 · 治疗术");
});

test("public history separates confirmed results and never names a hidden card", () => {
  const source = {name:"冰雹", owner:0}, target = {name:"火蝴蝶", owner:1};
  const secret = {name:"未揭示", is_set_counter:true};
  const render = (type, data, player=-1) => P.publicEvent({type, player, data}, seat => "席" + seat,
    {findCard:id => id === "secret" ? secret : target});
  assert.equal(render("consume", {player:1, instance_id:"unit", gained:{火:2}}).text, "席1 · 火蝴蝶 · 火 +2");
  assert.equal(render("consume", {player:1, instance_id:"secret"}).text, "席1");
  assert.equal(render("set_counter", {player:0, card:{name:"未揭示"}, slot:0}).text, "席0 · 1 号位");
  assert.equal(render("effect_trigger", {effect:"apply_status", source, target, status:"冻结", amount:2}).text,
    "席0 · 冰雹 · 火蝴蝶 · 冻结 +2");
  assert.equal(render("effect_trigger", {effect:"prayer", card:source}).label, "祈咒");
  assert.equal(render("effect_trigger", {effect:"charge", source, amount:1}), null);
  assert.equal(render("charge_change", {player:0, amount:1, total:3}).text, "席0 · +1，当前 3");
  assert.equal(render("effect_trigger", {effect:"damage", source, target, amount:5}).text, "席0 · 冰雹 · → 火蝴蝶");
  assert.equal(render("deck_reveal", {cards:[source, secret, {name:"隐藏", hidden:true}]}).text, "冰雹");
  assert.equal(render("draw_card", {card:target}), null);
  const found={number:"1521012", name:"独角天马"};
  const data={player:1,card:found,source:{name:"天马骑士"}};
  assert.equal(render("search_card",data),null);
  assert.equal(render("search_reveal",data,1),null);
  assert.equal(render("search_reveal",{...data,card:{...found,hidden:true}}),null);
  assert.deepEqual(render("search_reveal",data),{label:"检索",text:"席1 · 天马骑士",tone:"search",revealed:found});
  assert.equal(render("effect_trigger", {effect:"heal", target}, 0), null);
  assert.equal(render("game_over", {winner:0}).text, "席0获胜");
  assert.equal(render("game_over", null).label, "对局结束");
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

test("skill slots, bound skills and equipment have independent page numbers", () => {
  const card = { instance_id: "skill" };
  function headings(...args) {
    return P.slotPages(...args).map(({ label, count, number, total }) => [label, count, number, total]);
  }
  assert.deepEqual(headings([card], 5, [card]), [
    ["技能", "1/5", 1, 1], ["绑定技能", "1", 1, 1],
  ]);
  assert.deepEqual(headings([card, null, null, null, null, card], 8, Array(6).fill(card)), [
    ["技能", "2/8", 1, 2], ["技能", "2/8", 2, 2],
    ["绑定技能", "6", 1, 2], ["绑定技能", "6", 2, 2],
  ]);
  assert.deepEqual(headings([], 6, [], "装备"), [
    ["装备", "0/6", 1, 2], ["装备", "0/6", 2, 2],
  ]);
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
    ["眩晕", "点燃2", "冷却", "精通2"],
  );
  assert.ok(P.statuses(card, true).some((s) => s.label === "祈祷之焰标记物3"));
  assert.ok(!P.statuses(card, true).some((s) => s.label.includes("internal")));
  assert.deepEqual(P.statuses({ ...card, is_hidden: true }, true), []);
  assert.deepEqual(P.statuses(card, false, 2).map(s => s.label), ["眩晕", "点燃2"]);
  assert.equal(P.statuses(card, true)[0].label, "横置");
  assert.deepEqual(P.statuses({is_horizontal: true}), []);
});

test("人物详情显示炎者剩余标记和奥林已用种类，不占用战场状态栏", () => {
  for (const count of [2, 1, 0]) {
    const yan = { statuses: { "战狂 炎者标记物": count } };
    assert.deepEqual(P.statuses(yan, true).map(s => s.label), ["剩余标记物 " + count]);
    assert.deepEqual(P.statuses(yan), []);
  }
  const orin = { statuses: {
    "orin_seen_skill_kind:创造": 1, "orin_seen_skill_kind:幻变": 1,
    "orin_seen_skill_kind:灵媒": 1, "orin_seen_skill_kind:代赎": 1,
  }};
  assert.deepEqual(P.statuses(orin, true).map(s => s.label), ["创造已用", "幻变已用", "灵媒已用"]);
  assert.deepEqual(P.statuses(orin), []);
  assert.deepEqual(P.statuses({ ...orin, hidden: true }, true), []);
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

test("old sorcery snapshots have no power stat, while zero-power spells do", () => {
  const sorcery = { is_sorcery: true, base_power: -1, power: 0 };
  assert.deepEqual(P.combatStats(sorcery), []);
  assert.deepEqual(P.combatStats({ ...sorcery, power: 1 }), []);
  assert.deepEqual(P.combatStats({ is_sorcery: false, base_power: 0, power: 0 }).map(s => s.title), ["威力 0"]);
});

test("a card's next main attack preview yields to a declared spell contribution", () => {
  const card = { base_attack: 1, current_attack: 2, base_power: 2, power: 2, next_attack_power: 4 };
  assert.deepEqual(P.combatStats(card).map(stat => stat.title), ["攻击 2（+1）", "下次主攻威力 4（+2）"]);
  assert.equal(P.combatStats(card, 2)[1].title, "威力 2");
  assert.equal(P.combatStats(card, 0)[1].title, "威力 0（-2）");
});

test("reserved next-use power shows on the idle spell and yields to exact action quotes", () => {
  const card = { instance_id: "andis", number: "3621007", base_power: 4, power: 4, next_use_power: 7 };
  assert.equal(P.combatStats(card)[0].title, "下次使用威力 7（+3）");
  assert.equal(P.combatStats(card, 0)[0].title, "威力 0（-4）");
  assert.equal(P.combatStats({ ...card, next_attack_power: 9 })[0].title, "下次主攻威力 9（+5）");
  const pending = { power_sources: [{ instance_id: "andis", power: 6 }] };
  assert.equal(P.combatStats(card, undefined, pending)[0].title, "威力 6（+2）");
  assert.equal(P.combatStats({ ...card, instance_id: "other" }, undefined, pending)[0].value, 7);
  assert.equal(P.attackPower(card).total, 7);
  assert.equal(P.attackPower({ ...card, effective_attack_power: 9 }).total, 9);
  const fire = { instance_id: "fire", power: 3 };
  assert.equal(P.attackPower(fire, [{ ...card, effective_attack_boost_power: 5 }]).total, 8);
});

test("the pending main and boosts show their own contributions, including zero", () => {
  const card = { instance_id: "a", number: "3621101", base_power: 2, power: 2, base_attack: 1, current_attack: 1 };
  const pending = {
    skill: { ...card }, power: 7, attack: 2,
    power_sources: [
      { instance_id: "a", card_number: "3621101", power: 4, is_main: true },
      { instance_id: "b", power: 3, is_main: false },
      { instance_id: "c", power: 0, is_main: false },
    ],
  };
  const stats = (props = {}, spell = pending) => P.combatStats({ ...card, ...props }, undefined, spell).map(s => s.value);
  assert.deepEqual(stats(), [2, 4]);
  assert.deepEqual(stats({ instance_id: "b" }), [1, 3]);
  assert.deepEqual(stats({ instance_id: "c", next_attack_power: 4 }), [1, 0]);
  assert.deepEqual(stats({ instance_id: "other" }), [1, 2]);
  assert.deepEqual(stats({ number: "different" }), [1, 2]);
  assert.deepEqual(stats({}, { ...pending, attack: 0, power_sources: undefined }), [0, 2]);
  assert.deepEqual(stats({}, null), [1, 2]);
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
