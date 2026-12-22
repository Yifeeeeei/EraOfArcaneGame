const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const planner = require("./payment-choice.js");
const source = fs.readFileSync(require.resolve("./game.js"), "utf8");
const order = ["火", "水", "气", "地", "光", "暗", "无"];
const plain = (value) => JSON.parse(JSON.stringify(value));

function scope(elements = {}, flags = {}) {
  const context = {
    ELEMENT_ORDER: order,
    myState: { value: { elements, ...flags } },
    hasLightWildcardPayment: () => !!flags.light_wildcard,
    cloneElements: (input) =>
      Object.fromEntries(order.map((e) => [e, Number(input?.[e] || 0)])),
    ArcanePayments: planner,
    paymentRequest: { value: null },
    paymentSelection: { value: {} },
    calls: [],
  };
  context.sendAction = (...args) => {
    context.calls.push(args);
    return true;
  };
  vm.createContext(context);
  const start = source.indexOf("function calculatePaymentWithAvailable(");
  const end = source.indexOf("function isFireCompanion(", start);
  vm.runInContext(source.slice(start, end), context);
  const sendStart = source.indexOf("function sendPaidAction(");
  vm.runInContext(
    source.slice(
      sendStart,
      source.indexOf("function paymentAvailable(", sendStart),
    ),
    context,
  );
  return context;
}

function analyze(available, cost, flags) {
  return plain(
    planner.analyze(
      available,
      cost,
      scope(available, flags).calculatePaymentWithAvailable,
    ),
  );
}

test("specific costs auto-pay the exact amount despite surplus or irrelevant elements", () => {
  assert.deepEqual(analyze({ 火: 2 }, { 火: 1 }), {
    kind: "unique",
    payment: { 火: 1 },
  });
  assert.deepEqual(analyze({ 火: 4, 地: 1 }, { 火: 2, 地: 1 }), {
    kind: "unique",
    payment: { 火: 2, 地: 1 },
  });
  assert.deepEqual(analyze({ 火: 4, 地: 8 }, { 火: 1 }), {
    kind: "unique",
    payment: { 火: 1 },
  });
});

test("a flexible discount can save either element of Celtic Lion", () => {
  const cost = [{ 火: 2, 地: 1 }, { 火: 3 }];
  const choose = scope({ 火: 3, 地: 1 });
  choose.sendPaidAction("summon", { instance_id: "lion" }, cost, "召唤");
  assert.equal(choose.calls.length, 0);
  const req = choose.paymentRequest.value;
  assert.deepEqual(plain(req.cost), cost);
  assert.equal(choose.totalCost(req.cost), 3);
  for (const option of cost) assert.deepEqual(plain(req.solve(option, req.cost)), option);
  assert.equal(req.solve({ 火: 1, 地: 2 }, req.cost), null);

  for (const pool of [...cost, { 无: 3 }]) {
    const forced = scope(pool);
    forced.sendPaidAction("summon", { instance_id: "lion" }, cost, "召唤");
    assert.deepEqual(plain(forced.calls[0][1].payment), pool);
  }
});

test("each discounted cost respects restricted arcane and exact-cost cards", () => {
  const solve = scope().calculatePaymentWithAvailable;
  const cost = [{ 地: 2 }, { 地: 1, 无: 1 }];
  const quote = planner.context({ 地: 1 }, solve, 1);
  assert.deepEqual(plain(quote.solve(quote.available, cost)), { 地: 1, 无: 1 });
  assert.equal(quote.solve(quote.available, [{ 地: 2 }, { 火: 1, 地: 1 }]), null);
  const exact = { 地: 1, 无: 1, required:{ 地: 1, 无: 1 } };
  assert.deepEqual(plain(quote.solve(quote.available, exact)), { 地: 1, 无: 1 });
  assert.equal(planner.context({ 地: 2 }, solve).solve({ 地: 2 }, exact), null);
  const boost = planner.context({ 地: 1, 水: 1 }, solve, 1);
  assert.deepEqual(plain(boost.solve(boost.available, {...exact, 无: 2})), { 地: 1, 无: 1, 水: 1 });
});

test("arcane involvement asks only when a different payment is possible", () => {
  assert.equal(analyze({ 火: 1, 无: 1 }, { 火: 1 }).kind, "choice");
  assert.equal(analyze({ 火: 1, 地: 1 }, { 无: 1 }).kind, "choice");
  assert.deepEqual(analyze({ 无: 2 }, { 火: 1 }), {
    kind: "unique",
    payment: { 无: 1 },
  });
  assert.deepEqual(analyze({ 火: 2 }, { 无: 1 }), {
    kind: "unique",
    payment: { 火: 1 },
  });
  assert.deepEqual(analyze({ 火: 1, 地: 1 }, { 火: 1, 无: 1 }), {
    kind: "unique",
    payment: { 火: 1, 地: 1 },
  });
  assert.deepEqual(analyze({ 火: 1, 无: 1 }, { 火: 2 }), {
    kind: "unique",
    payment: { 火: 1, 无: 1 },
  });
});

test("active light-payment rules preserve alternatives in either direction", () => {
  assert.equal(
    analyze({ 火: 1, 光: 1 }, { 火: 1 }, { light_wildcard: true }).kind,
    "choice",
  );
  assert.deepEqual(analyze({ 光: 2 }, { 火: 1 }, { light_wildcard: true }), {
    kind: "unique",
    payment: { 光: 1 },
  });
  assert.equal(
    analyze({ 水: 1, 光: 1 }, { 光: 1 }, { light_cost_wildcard: true }).kind,
    "choice",
  );
  assert.deepEqual(
    analyze({ 水: 2 }, { 光: 1 }, { light_cost_wildcard: true }),
    { kind: "unique", payment: { 水: 1 } },
  );
});

test("unique payment uses the normal revision gate immediately, without another confirmation", () => {
  const c = scope({ 火: 2 });
  c.sendPaidAction(
    "summon",
    { instance_id: "unit", col: 0, row: 0 },
    { 火: 1 },
    "召唤",
  );
  assert.equal(c.calls.length, 1);
  assert.equal(c.calls[0][3], true);
  assert.deepEqual(plain(c.calls[0][1]), {
    instance_id: "unit",
    col: 0,
    row: 0,
    payment: { 火: 1 },
  });
  assert.equal(c.paymentRequest.value, null);
});

test("flexible light, matching colors and wildcard assignments agree with brute force", () => {
  // Independently enumerate the individual tokens, then compare distinct
  // payment vectors. In particular, 火+无 covers 光+暗 under flexible light.
  const keys = ["火","光","暗","无"];
  const cases = Array.from({length:81}, (_, n) =>
    Object.fromEntries(keys.map((k,i) => [k, Math.floor(n / (3**i)) % 3])));
  for (const light_wildcard of [false, true]) for (const light_cost_wildcard of [false, true]) {
    const flags = {light_wildcard, light_cost_wildcard};
    const solve = scope({},flags).calculatePaymentWithAvailable;
    for (const funds of cases) for (const cost of cases) {
      const valid = new Set(), left = {...funds};
      const needs = keys.flatMap(k => Array(cost[k]).fill(k));
      function assign(index) {
        if (valid.size > 1) return;
        if (index === needs.length) {
          valid.add(keys.map(k=>funds[k]-left[k]).join());
          return;
        }
        const need = needs[index];
        for (const k of keys) {
          if (!left[k] || !(need === k || need === "无" || k === "无" ||
            (k === "光" && light_wildcard) || (need === "光" && light_cost_wildcard))) continue;
          left[k]--;
          assign(index+1);
          left[k]++;
        }
      }
      assign(0);
      const result = planner.analyze(funds, cost, solve);
      assert.equal(result.kind, ["unavailable","unique","choice"][valid.size], JSON.stringify({flags, funds, cost}));
      if (result.payment) assert.ok(valid.has(keys.map(k => result.payment[k] || 0).join()));
    }
  }
});

test("defense separates strict arcane from normal overexert and pool resources", () => {
  const quote = planner.withOverexert({elements:{火:1}, strict_arcane:1},
    [{strict_arcane_only:true, elements_gain:{无:1}}, {elements_gain:{无:1}}], scope().calculatePaymentWithAvailable);
  assert.deepEqual(quote.available, {火:1, 无:3});
  assert.equal(quote.restricted, 2);
  assert.equal(quote.solve(quote.available, {水:2}), null);
  assert.deepEqual(quote.solve(quote.available, {火:1, 水:1, 无:2}), {火:1, 无:3});
  assert.equal(quote.solve({无:2}, {水:1, 无:2}), null);
});

test("paid ultimates retain their confirmation and never auto-pick an alternative", () => {
  const data = {instance_id:"lamp", ability_type:"ultimate"};
  const exact = scope({光:5});
  exact.sendPaidAction("use_ability", data, {光:5}, "绝技");
  assert.deepEqual(plain(exact.calls[0][1].payment), {光:5});
  assert.equal(exact.calls[0][3], false);
  const choice = scope({光:5, 无:1});
  choice.sendPaidAction("use_ability", data, {光:5}, "绝技");
  assert.equal(choice.calls.length, 0);
  assert.deepEqual(plain(choice.paymentRequest.value.data), data);
});

test("ambiguous or unaffordable payments never submit automatically", () => {
  for (const elements of [{ 火: 1, 无: 1 }, { 地: 1 }]) {
    const c = scope(elements);
    c.sendPaidAction("summon", { instance_id: "unit" }, { 火: 1 }, "召唤");
    assert.equal(c.calls.length, 0);
    assert.deepEqual(plain(c.paymentRequest.value.cost), { 火: 1 });
  }
  const c = scope({ 火: 1 }, { strict_arcane: 1 });
  c.sendPaidAction("summon", { instance_id: "unit" }, { 无: 1 }, "召唤");
  assert.equal(
    c.calls.length,
    0,
    "dedicated arcane resources must not be ignored by auto-pay",
  );
});

test("free and combined costs use the same path and preserve caller callbacks", () => {
  const c = scope({ 火: 4, 地: 1 });
  const done = () => {};
  c.sendPaidAction("learn_skill", { instance_id: "skill" }, {}, "学习", done);
  assert.equal(c.calls[0][3], true);
  assert.equal(c.calls[0][2].onSuccess, done);
  assert.equal(c.paymentRequest.value, null);
  c.sendPaidAction("summon", { instance_id: "unit" }, { 火: 2, 地: 1 }, "召唤");
  assert.deepEqual(plain(c.calls[1][1].payment), { 火: 2, 地: 1 });
});

test("dedicated arcane keeps its restriction and offers meaningful alternatives", () => {
  const solve = scope().calculatePaymentWithAvailable;
  function quote(pool, cost, strict) {
    const context = planner.context(pool, solve, strict);
    return plain(planner.analyze(context.available, cost, context.solve));
  }
  assert.deepEqual(quote({}, { 无: 1 }, 2), {
    kind: "unique",
    payment: { 无: 1 },
  });
  assert.equal(quote({}, { 火: 1 }, 2).kind, "unavailable");
  assert.equal(quote({ 火: 1 }, { 无: 1 }, 1).kind, "choice");
  assert.equal(quote({ 火: 2 }, { 火: 1, 无: 1 }, 1).kind, "choice");
  assert.deepEqual(quote({ 火: 1 }, { 火: 1, 无: 1 }, 1), {
    kind: "unique",
    payment: { 火: 1, 无: 1 },
  });
  assert.deepEqual(quote({ 无: 1 }, { 无: 1 }, 1), {
    kind: "unique",
    payment: { 无: 1 },
  });
});

test("unique dedicated-arcane payment auto-submits while an alternative remains selectable", () => {
  const forced = scope({}, { strict_arcane: 2 });
  forced.sendPaidAction("summon", { instance_id: "unit" }, { 无: 1 }, "召唤");
  assert.equal(forced.calls.length, 1);
  assert.deepEqual(plain(forced.calls[0][1].payment), { 无: 1 });
  const choice = scope({ 火: 1 }, { strict_arcane: 1 });
  choice.sendPaidAction("summon", { instance_id: "unit" }, { 无: 1 }, "召唤");
  assert.equal(choice.calls.length, 0);
  assert.deepEqual(plain(choice.paymentRequest.value.available), {
    火: 1,
    无: 1,
  });
});

test("uniqueness matches exhaustive independent payment enumeration for 729 small pools/costs", () => {
  const keys = ["火", "地", "无"];
  const possibilities = [];
  for (let f = 0; f <= 2; f++)
    for (let e = 0; e <= 2; e++)
      for (let a = 0; a <= 2; a++) possibilities.push({ 火: f, 地: e, 无: a });
  const solve = scope().calculatePaymentWithAvailable;
  for (const available of possibilities)
    for (const cost of possibilities) {
      const valid = [];
      const total = cost.火 + cost.地 + cost.无;
      for (let f = 0; f <= available.火; f++)
        for (let e = 0; e <= available.地; e++)
          for (let a = 0; a <= available.无; a++) {
            if (
              f + e + a === total &&
              Math.max(0, cost.火 - f) + Math.max(0, cost.地 - e) <= a
            )
              valid.push({ 火: f, 地: e, 无: a });
          }
      const before = { ...available };
      const result = planner.analyze(available, cost, solve);
      assert.equal(
        result.kind,
        valid.length === 0
          ? "unavailable"
          : valid.length === 1
            ? "unique"
            : "choice",
        JSON.stringify({ available, cost }),
      );
      if (valid.length === 1)
        for (const e of keys) assert.equal(result.payment[e] || 0, valid[0][e]);
      assert.deepEqual(available, before);
    }
});
