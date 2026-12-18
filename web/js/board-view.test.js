const { test } = require("node:test");
const assert = require("node:assert/strict");
const view = require("./board-view.js");

test("card racks fit between the two controls, including the last exposed card", () => {
  for (const width of [402, 510, 744, 845, 1278]) {
    for (const mode of ["fan", "flat", "pool"]) {
      for (const count of [1, 4, 7, 10, 31]) {
        const { size, style } = view.rack(width, count, mode, 105);
        const [face, step, span] = ["--face", "--stride", "--span"].map(k => parseFloat(style[k]));
        assert.ok(span <= width - 176 && size >= 1);
        assert.equal(span, face + (Math.min(size, count) - 1) * step);
        if (mode === "flat" && count > 1 && size > 1) assert.ok(step > face);
      }
    }
  }
  assert.equal(view.rack(744, 10, "fan", 105).size, 10);
});

test("board and selection labels use one-based columns and rows", () => {
  assert.equal(view.coordinate(0, 2), "1列3排");
  assert.equal(view.squareLabel({ col: 0, row: 1 }), "1–2列 · 2–3排方阵");
  assert.equal(view.cells("enemy", [], null, false)[0].key, "0-2");
  assert.equal(view.cells("enemy")[0].key, "2-2");
});

test("front-right is top-right for you and bottom-left for your opponent", () => {
  const position = { col: 2, row: 0 };
  const own = view.cells("own", [position]);
  const enemy = view.cells("enemy", [position]);
  assert.equal(
    own.findIndex((c) => c.active),
    2,
  );
  assert.equal(
    enemy.findIndex((c) => c.active),
    6,
  );
  assert.deepEqual(
    own.map((c) => c.key).sort(),
    enemy.map((c) => c.key).sort(),
  );
});

test("a square can start on an empty cell but must include a unit in its chosen direction", () => {
  const units = [[], [], []];
  const choices = (c, r) => view.squareOptions(units, c, r).map(p => [p.col, p.row]);
  assert.deepEqual(choices(1, 0), []);
  units[0][1] = { has_stealth: true };
  assert.deepEqual(choices(1, 0), [[0, 0]]);
  assert.deepEqual(choices(2, 0), []);
  units[1][1] = { is_hero: true };
  assert.deepEqual(choices(1, 0), [[0, 0], [1, 0]]);
  assert.deepEqual(choices(1, 1), [[0, 0], [0, 1], [1, 0], [1, 1]]);
  assert.deepEqual(choices(2, 2), [[1, 1]]);
});

test("a square preview rotates the display while preserving its four wire positions", () => {
  const area = view.square({ col: 1, row: 0 });
  const own = view.cells("own", area, { col: 1, row: 1 });
  const enemy = view.cells("enemy", area, { col: 1, row: 1 });
  assert.deepEqual(
    own
      .filter((c) => c.active)
      .map((c) => c.key)
      .sort(),
    enemy
      .filter((c) => c.active)
      .map((c) => c.key)
      .sort(),
  );
  assert.deepEqual(
    enemy.filter((c) => c.active).map((c) => c.key),
    ["2-1", "1-1", "2-0", "1-0"],
  );
  assert.equal(enemy.filter((c) => c.center).length, 1);
});

const board = () => ({ units: [[], [], []], terrain: [[], [], []] });
const spell = (spell_area = "single", traits = {}) => ({ needs_target: true, spell_area, ...traits });
const hidden = { has_stealth: true };
const wall = { can_be_destroyed: true };

test("a hidden row establishes neither the front nor a direct attack target", () => {
  const b = board();
  b.units[1][0] = hidden;
  b.units[2][1] = hidden;
  b.terrain[0][0] = wall;
  assert.equal(view.frontRow(b), -1);
  assert.equal(view.attackTarget(b, 1, 0), false);
  assert.equal(view.spellTarget(b, 0, 0, spell("front_row")), false);
  assert.equal(view.spellTarget(b, 2, 2, spell("all")), true);
  b.units[0][1] = {};
  assert.equal(view.frontRow(b), 1);
  assert.equal(view.attackTarget(b, 0, 1), true);
  assert.equal(view.attackTarget(b, 2, 1), false);
  for (const col of [0, 1, 2]) {
    assert.equal(view.spellTarget(b, col, 1, spell("front_row")), true);
    assert.equal(view.spellTarget(b, col, 0, spell("front_row")), false);
    assert.equal(view.spellTarget(b, col, 1, spell("front_row"), {side:"own"}), false);
  }
  assert.deepEqual(view.areaCells(b, "front_row", 1, 1),
    [{col:0,row:1},{col:1,row:1},{col:2,row:1}]);
});

test("stealth blocks opposing single and additional targets even with taunt, pierce or global range", () => {
  const b = board();
  b.units[1][0] = {};
  b.units[1][2] = {...hidden, has_taunt:true, statuses:{引魔:1}};
  b.terrain[1][2] = wall;
  const global = {caster:{hero:{has_global_spell_range:true}}};
  assert.equal(view.spellTarget(b, 1, 2, spell()), false);
  assert.equal(view.spellTarget(b, 1, 2, spell("single", {has_pierce:true}), global), false);
  assert.equal(view.spellTarget(b, 1, 2, spell("column", {extra_target_ignore_range:true}), {extra:true}), false);
  assert.equal(view.spellTarget(b, 1, 2, spell("single", {allows_stealth_target:true})), true);
  assert.equal(view.spellTarget(b, 1, 2, spell("column")), false);
  assert.equal(view.spellTarget(b, 1, 2, spell("column"), global), true);
  assert.equal(view.spellTarget(b, 1, 2, spell(), {side:"own"}), true);
  b.units[1][2] = {statuses:{引魔:1}};
  assert.equal(view.spellTarget(b, 1, 2, spell()), true);
  assert.equal(view.spellTarget(b, 1, 2, spell("splash_cross")), true);
  assert.equal(view.spellTarget(b, 0, 2, spell("splash_cross")), false);
});

test("the selected area must contain a unit or destructible terrain, only the landing must be in range", () => {
  const b = board();
  b.units[2][0] = {};
  b.units[0][1] = hidden;
  for (const area of ["column", "square", "splash_cross", "all"]) {
    assert.equal(view.spellTarget(b, 0, 0, spell(area)), true, area);
    assert.equal(view.spellTarget(b, 0, 1, spell(area)), false, area);
    assert.equal(view.spellTarget(b, 0, 0, spell(area), {extra:true}), false, area);
  }
  assert.deepEqual(view.areaCells(b,"column",0,0), [{col:0,row:0},{col:0,row:1},{col:0,row:2}]);
  assert.deepEqual(view.areaCells(b,"splash_cross",0,0), [{col:0,row:0},{col:0,row:1},{col:1,row:0}]);
  b.units[0][1] = null;
  b.terrain[0][1] = {can_be_destroyed:false};
  for (const area of ["column", "square", "splash_cross"]) {
    assert.equal(view.spellTarget(b, 0, 0, spell(area)), false);
  }
  b.terrain[0][1] = wall;
  for (const area of ["column", "square", "splash_cross"]) {
    assert.equal(view.spellTarget(b, 0, 0, spell(area, {is_spell_scroll:true})), true, area);
  }
  assert.deepEqual(view.squareOptions(b.units, 0, 0, b.terrain).map(p => [p.col,p.row]), [[0,0]]);
  assert.equal(view.spellTarget(b, 0, 1, spell()), false);
  assert.equal(view.spellTarget(b, 0, 1, spell(), {boostPierce:true}), true);
  b.units[2][0] = null;
  assert.equal(view.spellTarget(b, 0, 1, spell()), true);
  assert.equal(view.spellTarget(b, 0, 1, spell(), {extra:true}), false);
  assert.equal(view.spellTarget(b, 0, 1, spell("single",{is_sorcery:true})), false);
  assert.equal(view.spellTarget(b, 0, 1, spell("single",{companion_target_only:true})), false);
  assert.equal(view.spellTarget(b, 0, 1, spell(), {side:"own"}), true);
  assert.equal(view.spellTarget(b, 0, 0, spell("column"), {side:"own"}), true);
  assert.equal(view.spellTarget(b, 0, 0, spell("column"), {side:"ally"}), false);
  assert.equal(view.spellTarget(b, 0, 0, spell("column",{allows_friendly_target:true}), {side:"ally"}), true);
});

test("screening limits innate, boosted and matching companion pierce on its own board", () => {
  const b = board();
  b.units[0][0] = {};
  b.units[0][2] = {is_companion:true, tag:"传奇-野兽"};
  const screen = {has_shielding:true};
  const tagged = spell("single",{pierce_companion_tag:"野兽"});
  const piercing = spell("single",{has_pierce:true});
  assert.equal(view.spellTarget(b, 0, 2, tagged), true);
  assert.equal(view.spellTarget(b, 0, 2, {...tagged,pierce_companion_tag:"龙"}), false);
  b.equipment = [screen];
  assert.equal(view.spellTarget(b, 0, 2, tagged), false);
  assert.equal(view.spellTarget(b, 0, 2, piercing), false);
  assert.equal(view.spellTarget(b, 0, 2, spell(), {boostPierce:true}), false);
  assert.equal(view.spellTarget(b, 0, 2, spell("single",{extra_target_ignore_range:true}), {extra:true}), true);
  const fan = {allow_open_lane_spell:true};
  const options = {caster:{equipment:[fan]}};
  assert.equal(view.spellTarget(b, 0, 2, spell("single",{category:"水"}), options), false);
  assert.equal(view.spellTarget(b, 0, 2, spell("single",{category:"气"}), options), true);
  fan.statuses = {石化:1};
  assert.equal(view.spellTarget(b, 0, 2, spell("single",{category:"火"}), options), false);
  fan.suppressed_statuses = ["石化"];
  b.units[0][1] = hidden;
  assert.equal(view.spellTarget(b, 0, 2, spell("single",{category:"火"}), options), false);
  screen.statuses = {石化:1};
  assert.equal(view.spellTarget(b, 0, 2, piercing), true);
  screen.suppressed_statuses = ["石化"];
  assert.equal(view.spellTarget(b, 0, 2, piercing), false);
});

test("each possible square landing offers exactly those orientations containing the hit", () => {
  const coords = [0,1,2];
  for (const layer of ["units","terrain"]) for (const col of coords) for (const row of coords) {
    const b = board();
    b[layer][col][row] = layer === "units" ? hidden : wall;
    for (const x of coords) for (const y of coords) {
      const expected = [];
      for (const c of [0,1]) for (const r of [0,1]) {
        const inside = (i,j) => i >= c && i <= c+1 && j >= r && j <= r+1;
        if (inside(x,y) && inside(col,row)) expected.push([c,r]);
      }
      const options = view.squareOptions(b.units, x, y, b.terrain);
      assert.deepEqual(options.map(p => [p.col,p.row]), expected);
      assert.equal(view.spellTarget(b,x,y,spell("square")), expected.length > 0);
      for (const origin of options) {
        const cells = view.areaCells(b,"square",x,y,origin);
        assert.equal(cells.length,4);
        assert.ok(cells.some(p => p.col === col && p.row === row));
        assert.ok(cells.some(p => p.col === x && p.row === y));
      }
    }
  }
});

test("area choices switch selection and preview without changing the original spell", () => {
  const b = board();
  b.units[0][1] = {};
  b.units[1][2] = hidden;
  const s = spell("front_row", {spell_area_choices:["front_row","column"]});
  assert.equal(view.spellTarget(b, 1, 0, s), false);
  assert.equal(view.spellTarget(b, 1, 0, s, {choice:"column"}), true);
  assert.equal(view.spellArea(s, "column"), "column");
  assert.equal(view.spellArea(s, "square"), "front_row");
  assert.equal(view.spellArea(s), "front_row");
  const ownOnly = spell("single", {allows_friendly_target:true,friendly_target_only:true});
  assert.equal(view.spellTarget(b, 0, 1, ownOnly), false);
  assert.equal(view.spellTarget(b, 0, 1, ownOnly, {side:"ally"}), false);
  assert.equal(view.spellTarget(b, 0, 1, ownOnly, {side:"own"}), true);
  assert.equal(view.spellTarget(b, 1, 2, {...ownOnly,requires_unstealthed_target:true}, {side:"own"}), false);
});
