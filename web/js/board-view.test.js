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
