const { test } = require("node:test");
const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const { join } = require("node:path");
const vm = require("node:vm");

const source = readFileSync(join(__dirname, "battle-audio.js"), "utf8");
function harness() {
  const cues = [], document = { hidden: false };
  let now = 0;
  const window = {
    ArcaneAudio: {
      play(id, options) { cues.push({ id, ...options }); },
      cancel(group) {
        for (const cue of cues) if (cue.group === group) cue.stopped = true;
      },
    },
  };
  vm.runInNewContext(source, { window, document, performance: { now: () => now } });
  const { event, snapshot, reset } = window.ArcaneBattleAudio;
  return {
    send(type, data = {}, player = -1, slot = 0, spectator = false) {
      event({ type, data, player }, { phase: "main" }, slot, spectator);
    },
    cues, document, snapshot, reset,
    advance() { now += 1000; },
    playing: () => cues.filter(cue => !cue.stopped).map(cue => cue.id),
  };
}

test("public actions and private hand events coalesce within a burst", () => {
  const h = harness();
  for (const type of ["draw_card", "search_card", "discard"]) {
    h.send(type, {}, 1);
    h.send(type, {}, 0, 0, true);
  }
  h.send("opponent_draw", { count: 0 }, 0);
  assert.deepEqual(h.playing(), []);
  h.send("search_card", {}, 0);
  assert.deepEqual(h.playing(), ["draw"]);
  for (let i = 0; i < 4; i++) h.send("draw_card", {}, 0);
  h.send("discard", {}, 0);
  for (const type of ["consume", "learn_skill", "equip", "summon", "unit_destroyed",
    "counter_revealed", "turn_start"]) {
    h.send(type);
    h.send(type);
  }
  h.advance();
  h.send("opponent_draw", { count: 1 }, 0);
  assert.deepEqual(h.playing(), ["draw", "discard", "consume", "learn", "equip", "summon",
    "depart", "counter", "turn", "draw"]);
});

test("one impact per attack even for multi-target hits across all seven elements", () => {
  const h = harness();
  for (const [category, element] of Object.entries({
    火: "fire", 水: "water", 气: "air", 地: "earth", 光: "light", 暗: "dark", 无: "arcane",
  })) {
    const data = { skill: { category }, affected_positions: [{}, {}, {}] };
    h.send("spell_cast", data);
    assert.equal(h.cues.at(-1).id, element + "-cast");
    h.send("spell_hit", data);
    h.send("spell_hit", data);
    assert.deepEqual(h.playing(), [element + "-hit"]);
    h.reset();
  }
});

test("each legendary attack waits for resolution before releasing its recorded impact", () => {
  for (const [number, name] of Object.entries({
    3511010: "dawn", 3211101: "mind-sea", 3111102: "primal", 3411102: "blood-sand",
    3011101: "oneness", 3111101: "inferno", 3511101: "skyward", 3511102: "last-stand",
    3611102: "erebos",
  })) {
    const h = harness();
    const data = { skill: { number }, affected_positions: [{}, {}] };
    h.send("spell_cast", data);
    const [cast] = h.cues;
    assert.equal(cast.id, "legend-" + name);
    assert.ok(cast.duration > 0 && cast.duration < 1.13);
    h.send("spell_hit", data);
    assert.equal(h.cues[1].offset, cast.duration);
    assert.deepEqual(h.playing(), [cast.id]);
  }
});

test("only the responder hears the prompt and a defended AoE makes one block", () => {
  const h = harness();
  const data = { skill: { number: "3511010" }, affected_positions: [{}, {}, {}] };
  h.send("spell_cast", data);
  h.send("defense_window", { window_id: 3 }, 2);
  h.send("defense_window", { window_id: 3 }, 2, 2, true);
  assert.deepEqual(h.playing(), ["legend-dawn"]);
  h.send("defense_window", { window_id: 3 }, 2, 2);
  h.advance();
  h.send("defense_window", { window_id: 3 }, 2, 2);
  assert.deepEqual(h.playing(), ["legend-dawn", "prompt"]);
  h.send("defense_attempt", data);
  assert.deepEqual(h.playing(), ["legend-dawn"]);
  h.send("defense_success", data);
  h.send("defense_success", data);
  h.send("spell_miss", data);
  assert.deepEqual(h.playing(), ["block"]);
});

test("copied attacks use the copy prelude, cancelled and hidden spells never release", () => {
  const h = harness();
  const skill = { category: "火" };
  h.send("legendary_vfx", { scene: "learned_spell_copy" });
  h.send("spell_cast", { skill });
  h.send("spell_hit_cancelled");
  h.send("spell_cast", { skill: { ...skill, is_hidden: true } });
  h.send("spell_hit", { skill: { ...skill, is_set_counter: true } });
  h.send("spell_hit", { skill, affected_positions: [] });
  h.send("spell_cast", { skill, is_sorcery: true });
  h.send("spell_cast", { skill: { number: "3311102", is_sorcery: true } });
  assert.ok(h.cues[0].duration < 0.57);
  assert.deepEqual(h.playing(), ["legend-phantasm", "sorcery", "legend-silverleaf"]);
});

test("only confirmed damage to the attacked unit produces a hit", () => {
  const h = harness(), target = { instance_id: "hero" };
  h.send("unit_attack", { target, damage: 3 });
  h.send("shield_block", { target, prevented: 3 });
  h.send("damage_prevented", { target, amount: 1 });
  h.send("damage", { target: { instance_id: "other" }, amount: 2 });
  assert.deepEqual(h.playing(), ["slash", "shield-absorb"]);
  h.advance();
  h.send("unit_attack", { target, damage: 2 });
  h.send("shield_block", { target, prevented: 1, broken: true });
  h.send("damage", { target, amount: 1 });
  assert.ok(h.cues.at(-1).delay > 0);
  assert.deepEqual(h.playing(), ["slash", "shield-absorb", "slash", "shield-break", "hit"]);
});

test("spectators can confirm a strike from visible life loss without private events", () => {
  const h = harness(), target = { instance_id: "hero" };
  h.send("unit_attack", { target, damage: 3 }, -1, -1, true);
  const before = { revision: 1, you: { units: [[{ ...target, current_life: 4 }]] } };
  const next = { revision: 2, you: { units: [[{ ...target, current_life: 1 }]] } };
  h.snapshot(next, before, -1, true);
  assert.deepEqual(h.playing(), ["slash", "hit"]);
});

test("snapshot cues ignore reconnects, duplicate sync, private cards and new units", () => {
  const h = harness();
  const statuses = { 异能持续: 2 };
  const old = { revision: 1, you: { units: [[{ instance_id: "A", current_life: 2 }]] } };
  const next = { revision: 2, red_moon_active: true, you: {
    units: [[{ instance_id: "A", current_life: 3 }, { instance_id: "B", current_life: 1 }]],
    shield: 2, hand: [{ number: "3211102", statuses }],
    skills: [{ number: "3411101", statuses, hidden: true }],
  } };
  h.snapshot(next, null);
  h.snapshot(next, { ...old, revision: 2 });
  h.snapshot(next, { ...old, revision: 3 });
  assert.deepEqual(h.playing(), []);
  h.snapshot(next, old);
  h.advance();
  h.snapshot({ ...next, revision: 3 }, next);
  assert.deepEqual(h.playing(), ["legend-moon", "shield-gain", "heal"]);
  h.reset();
  h.snapshot({ revision: 3, you: { units: next.you.units } }, { revision: 2, you: {} });
  assert.deepEqual(h.playing(), []);
});

test("team spectators hear visible weather transitions once regardless of seat order", () => {
  const h = harness();
  const statuses = { 异能持续: 1 };
  const board = { player_id: 3, shield: 2 };
  const ally = { player_id: 1 };
  const before = { mode: "2v2", revision: 1, players: [ally, board] };
  const next = { mode: "2v2", revision: 2, players: [{
    ...board,
    skills: [{ number: "3211102", statuses }],
    units: [[{ instance_id: "A", bound_skills: [{ number: "3411101", statuses }] }]],
  }, ally] };
  h.snapshot(next, before, -1, true);
  h.advance();
  h.snapshot({ ...next, revision: 3 }, next, -1, true);
  assert.deepEqual(h.playing().sort(), ["legend-snowfield", "legend-time"]);
});

test("reset cancels scheduled sounds and hidden tabs do not enqueue old feedback", () => {
  const h = harness();
  h.send("turn_start");
  h.send("unit_attack", { damage: 1 });
  h.send("spell_cast", { skill: { category: "气" } });
  h.send("defense_window", { window_id: 1 }, 0);
  h.reset();
  h.document.hidden = true;
  h.send("defense_success");
  h.snapshot({ revision: 2, red_moon_active: true }, { revision: 1 });
  h.document.hidden = false;
  h.send("turn_start");
  assert.deepEqual(h.playing(), ["turn"]);
});
