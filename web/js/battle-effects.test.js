const { test } = require("node:test");
const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const { join } = require("node:path");
const vm = require("node:vm");

function harness() {
  const selectors = new Map(), overlays = [], effects = [], classes = new Set();
  const timers = [];
  function position(left, top, width = 80, height = 60) {
    return {
      getBoundingClientRect: () => ({ left, top, width, height, right: left + width, bottom: top + height }),
      querySelector: key => selectors.get(key),
      closest: () => null,
    };
  }
  const stage = {
    ...position(10, 20, 900, 510),
    querySelectorAll: () => [],
    append: node => overlays.push(node),
    replaceChildren: () => { overlays.length = 0; },
  };
  selectors.set(".vfx-layer", stage);
  const document = {
    querySelector: key => selectors.get(key),
    querySelectorAll: () => [],
    addEventListener() {},
    documentElement: {
      classList: { toggle(key, enabled) { if (enabled) classes.add(key); else classes.delete(key); } },
    },
    createElement: () => ({ style: { setProperty() {} }, setAttribute() {} }),
  };
  const preferences = { effects: "normal" };
  const window = {
    addEventListener() {},
    ArcaneUI: { preferences: () => preferences },
    ArcaneSpellVFX: new Proxy({}, {
      get: (_, name) => (_scene, ...args) => effects.push({ name, args }),
    }),
  };
  vm.runInNewContext(readFileSync(join(__dirname, "battle-effects.js"), "utf8"), {
    window, document, CSS: { escape: id => id }, performance,
    matchMedia: () => ({ matches: false }),
    setTimeout: fn => timers.push(fn),
    clearTimeout: id => { timers[id - 1] = () => {}; },
  });
  const cell = (owner, col, row, value) => selectors.set(
    `.unit-cell[data-owner-id="${owner}"][data-col="${col}"][data-row="${row}"]`, value);
  const event = (type, data, state = {}) => window.ArcaneEffects.event({ type, data }, state, 0, false);
  const snapshot = (state, previous = null) => window.ArcaneEffects.snapshot(state, previous, 0, false);
  const flush = () => timers.splice(0).forEach(fn => fn());
  return { event, snapshot, selectors, overlays, effects, cell, position, preferences, classes, flush };
}

test("ability feedback follows the actual source, honors reduced motion and never reveals hidden cards", () => {
  const h = harness();
  h.selectors.set('.slot[data-instance-id="lamp"]',h.position(260,140));
  h.preferences.motion = "reduced";
  const card = {instance_id:"lamp", name:"蓝晶灯盏", category:"光"};
  h.event("ability_used", {card,ability:"ultimate"});
  assert.equal(h.overlays.length,2);
  assert.equal(h.overlays[1].textContent,"蓝晶灯盏 · 绝技");
  assert.equal(h.overlays[1].style.left,"290px");
  assert.match(h.overlays[1].className,/vfx-static/);
  h.event("ability_used",{card:{...card,is_hidden:true},ability:"per_turn"});
  h.preferences.effects = "off";
  h.event("ability_used",{card,ability:"per_turn"});
  assert.equal(h.overlays.length,2);
});

test("shield loss appears over the shield owner's hero, including a breaking hit", () => {
  const h = harness();
  h.cell(3, 1, 1, h.position(190, 110));
  const hero = {owner:3, position:{col:1, row:1}};
  h.event("shield_block", {owner:3, prevented:2, broken:true},
    {mode:"2v2", players:[{player_id:3, hero}]});
  assert.equal(h.overlays.length, 1);
  assert.equal(h.overlays[0].textContent, "破盾 −2");
  assert.equal(h.overlays[0].style.left, "220px");
  assert.equal(h.effects[0].args[1], "break");
});

test("only an actual shield increase plays a gain, including on another 2v2 board", () => {
  const h = harness();
  h.cell(2, 1, 2, h.position(240,160));
  const hero = {owner:2, position:{col:1,row:2}};
  const state = (revision, shield) => ({revision, mode:"2v2", players:[{player_id:2,hero,shield}]});
  h.snapshot(state(1,1));
  h.event("effect_trigger", {effect:"gain_shield",amount:2});
  assert.equal(h.overlays.length,0);
  h.snapshot(state(2,3),state(1,1));
  h.snapshot(state(2,3),state(2,3));
  h.snapshot(state(3,2),state(2,3));
  assert.equal(h.effects.length,1);
  assert.equal(h.effects[0].args[0].x,280);
  assert.equal(h.effects[0].args[1],"gain");
  assert.equal(h.overlays[0].textContent,"护盾 +2");
  h.event("shield_block", {owner:2,prevented:1,broken:false}, state(3,2));
  assert.equal(h.effects[1].args[1],"block");
  h.cell(2, 1, 2, null);
  h.selectors.set('.team-board-tabs button[data-owner-id="2"]',h.position(120,40));
  h.event("shield_block", {owner:2,prevented:1,broken:true}, state(4,1));
  assert.equal(h.effects.length,2);
  assert.equal(h.overlays.at(-1).style.left,"150px");
});

test("life recovery uses net change and actual cell position", () => {
  const h = harness();
  h.cell(0,0,0,h.position(70,100));
  const state = (revision, life) => ({revision,you:{units:[[{instance_id:"u",current_life:life}]]}});
  h.snapshot(state(2,4),state(1,1));
  h.snapshot(state(3,4),state(2,4));
  assert.equal(h.effects.length,1);
  assert.equal(h.effects[0].name,"restoreLife");
  assert.equal(h.overlays[0].textContent,"+3");
});

test("a new team slot lights up once it is rendered, never over a different card", () => {
  const h = harness(), lane = h.position(20,10), rack = h.position(15,10);
  lane.closest = () => rack;
  h.selectors.set('[data-slot-lane$="-skills"][data-owner-id="3"]',lane);
  const d = {player:3,slot:1,card:{instance_id:"new",category:"光"}};
  h.event("learn_skill", d, {mode:"2v2"});
  assert.equal(h.overlays.length,0);
  const skill = {...h.position(210,90),dataset:{instanceId:"new"}};
  h.selectors.set('[data-slot-index="1"]',skill);
  h.flush();
  assert.ok(h.overlays[0].className.includes("vfx-slot-placement"));
  assert.equal(h.overlays[0].style.left,"240px");
});

test("consumption uses real gains and the moving terrain cell, never the pool balance", () => {
  const h = harness();
  h.cell(0, 0, 0, h.position(40, 50));
  h.snapshot({ you: { terrain: [[{ instance_id: "ground" }]] } });
  h.cell(0, 0, 0, h.position(150, 90));
  h.selectors.set(".player-panel.is-active .elem-grid", h.position(800, 90));
  h.selectors.set('img[src$="/none.png"]', h.position(800, 110, 20, 20));
  h.event("consume", { player: 0, instance_id: "ground", gained: { 无: 0, 水: 0 }, strict_arcane_gained: 2 });
  const [source, gains] = h.effects[0].args;
  assert.equal(h.effects[0].name, "collect");
  assert.equal(source.x, 190);
  assert.equal(gains.length, 1);
  assert.equal(gains[0].to.x, 810);
  assert.equal(gains[0].element, "无");
  assert.equal(gains[0].amount, 2);
  h.event("consume", { player: 0, instance_id: "ground", gained: null, elements: { 火: 8 } });
  assert.equal(h.effects.length, 1);
  assert.equal(h.overlays.at(-1).textContent, "消耗");
});

test("delegated area defense shows one ward on the threatened cell, even on older servers", () => {
  const h = harness();
  const target = { type: "unit", owner_id: 2, position: { col: 1, row: 2 } };
  h.cell(2, 1, 2, h.position(420, 90));
  h.cell(2, 1, 1, h.position(420, 155));
  h.cell(3, 1, 2, h.position(740, 90));
  const affected_positions = [1, 2, 2].map(row => ({ owner_id: 2, col: 1, row }));
  h.event("defense_success", { defender: 3 }, {
    mode: "2v2", pending_spell: { attacker: 0, target, affected_positions },
  });
  const ward = h.effects.find(effect => effect.name === "ward");
  const [cells] = ward.args;
  assert.equal(cells.length, 1);
  assert.equal(cells[0].x, 460);
  assert.equal(cells[0].y, 120);
});

test("a defense event keeps the selected empty square cell, not its corner or a later pending spell", () => {
  const h = harness();
  h.cell(1, 0, 0, h.position(80, 60));
  h.cell(1, 1, 1, h.position(165, 125));
  const corner = { col: 0, row: 0 };
  const target = { type: "unit", area: "square", area_origin: corner, position: { col: 1, row: 1 } };
  const data = { defender: 1, attacker: 0, target_player: 1, target };
  for (const pending_spell of [null, { target: { ...target, position: corner }, attacker: 0 }]) {
    h.event("defense_success", data, { pending_spell });
    const [cells] = h.effects.at(-1).args;
    assert.equal(cells.length, 1);
    assert.equal(cells[0].x, 205);
    assert.equal(cells[0].y, 155);
    assert.equal(h.overlays.at(-1).style.left, "195px");
  }
  assert.equal(h.effects.length, 2);
});

test("a hidden board never moves a defense effect onto a visible splash target", () => {
  const h = harness();
  h.cell(1, 1, 2, h.position(190, 240));
  h.selectors.set('.team-board-tabs button[data-owner-id="1"]', h.position(80, 20));
  h.event("defense_success", { defender: 3 }, { mode: "2v2", pending_spell: {
    attacker: 0, target_player: 1, target: { type: "unit", position: { col: 1, row: 1 } },
    affected_positions: [{ owner_id: 1, col: 1, row: 2 }],
  } });
  assert.equal(h.effects.length, 0);
  assert.equal(h.overlays[0].style.left, "110px");
});

test("multi-hit spells radiate from the selected cell without inventing or duplicating hits", () => {
  const h = harness();
  for (let col = 0; col < 3; ++col) h.cell(1, col, 1, h.position(80 + col * 85, 80));
  const spell = {
    attacker: 0, target: { type: "unit", position: { col: 2, row: 1 } },
    skill: { category: "火" },
    affected_positions: [0, 1, 0, 2].map(col => ({ owner_id: 1, col, row: 1 })),
  };
  h.event("spell_hit", spell);
  assert.equal(h.effects[0].name, "hit");
  assert.deepEqual(Array.from(h.effects[0].args[0], p => p.x), [290, 205, 120]);
  spell.affected_positions.pop();
  spell.skill.number = "3511102";
  h.event("spell_hit", spell);
  assert.equal(h.effects[1].name, "legendaryImpact");
  assert.deepEqual(Array.from(h.effects[1].args[1], p => p.x), [205, 120]);
  assert.equal(h.effects[1].args[2].origin.x, 290);
  h.event("spell_hit", { ...spell, affected_positions: [] });
  assert.equal(h.effects[2].args[1].length, 0);
});

test("a mobile board switch uses the caster tab and never replays a cancelled spell", () => {
  const h = harness();
  const state = { mode: "2v2", players: [] };
  h.selectors.set('.team-board-tabs button[data-owner-id="3"]', h.position(85, 25));
  const data = {
    attacker: 3, skill: { category: "水", instance_id: "s" },
    target: { type: "unit", position: { col: 2, row: 0 } },
    affected_positions: [{ owner_id: 1, col: 2, row: 0 }],
  };
  h.event("spell_cast", data, state);
  h.event("spell_cancelled", {}, state);
  h.cell(1, 2, 0, h.position(440, 210));
  h.flush();
  assert.equal(h.effects.length, 0);
  h.cell(1, 2, 0, null);
  h.event("spell_cast", data, state);
  h.cell(1, 2, 0, h.position(440, 210));
  h.flush();
  assert.equal(h.effects.length, 1);
  assert.equal(h.effects[0].args[0].x, 125);
  assert.equal(h.effects[0].args[1].x, 480);
});

test("sorceries do not invent a trail and hidden team targets do not keep stale coordinates", () => {
  const h = harness();
  const target = { type: "unit", owner_id: 1, position: { col: 1, row: 0 } };
  const card = { instance_id: "source", category: "火" };
  h.cell(1, 1, 0, h.position(440, 120));
  h.cell(0, 0, 0, h.position(180, 210));
  h.snapshot({ you: { units: [[card]] } });
  h.event("spell_cast", { attacker: 0, skill: card, target, is_sorcery: true });
  assert.equal(h.effects.length, 0);
  h.event("spell_cast", { attacker: 0, skill: card, target });
  assert.equal(h.effects[0].name, "cast");
  assert.equal(h.effects[0].args[1].x, 480);
  h.cell(1, 1, 0, h.position(0, 0, 0, 0));
  h.event("spell_cast", { attacker: 0, skill: card, target });
  assert.equal(h.effects.length, 1);
});

test("weather and bound skills retire on game over, effects off suppresses overlays", () => {
  const h = harness();
  const weather = { instance_id: "bound", number: "3211102", statuses: { 异能持续: 1 } };
  const host = { instance_id: "host", bound_skills: [weather] };
  const state = { red_moon_active: true, you: { units: [[host]] } };
  h.snapshot(state);
  assert.ok(h.classes.has("red-moon-table"));
  assert.ok(h.classes.has("snowfield-table"));
  h.snapshot({ ...state, phase: "game_over" });
  assert.equal(h.classes.size, 0);
  h.preferences.effects = "off";
  h.event("turn_start", { turn_number: 4 });
  h.snapshot(state);
  assert.equal(h.classes.size, 0);
  assert.equal(h.overlays.length, 0);
});
