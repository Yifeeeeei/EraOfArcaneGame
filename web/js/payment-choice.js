/* Payment vectors, not individual identical element tokens, are choices. */
(function (root, factory) {
  const planner = factory();
  if (typeof module === "object" && module.exports) module.exports = planner;
  else root.ArcanePayments = planner;
})(typeof window === "undefined" ? globalThis : window, function () {
  // Keep payment precedence aligned with model.AllElements. The order of
  // element icons on the board may differ from the payment order.
  const order = ["火", "水", "地", "气", "光", "暗", "无"];
  function allocate(pool, cost, lightWildcard, lightCostWildcard) {
    const available = {}, missing = {}, payment = {};
    for (const e of order) {
      available[e] = Math.max(0, Number(pool?.[e]) || 0);
      missing[e] = Math.max(0, Number(cost?.[e]) || 0);
    }
    function use(source, required) {
      const amount = Math.min(available[source], missing[required]);
      if (!amount) return;
      payment[source] = (payment[source] || 0) + amount;
      available[source] -= amount;
      missing[required] -= amount;
    }
    const fixed = order.filter(e => e !== "无" && !(lightCostWildcard && e === "光"));
    for (const e of fixed) use(e, e);
    for (const e of fixed) {
      use("无", e);
      if (lightWildcard && e !== "光") use("光", e);
    }
    // A flexible light cost must not consume the only wildcard that can
    // cover a fixed element. Prefer light itself after those costs are met.
    if (lightCostWildcard) {
      use("光", "光");
      use("无", "光");
      for (const e of fixed) use(e, "光");
    }
    use("无", "无");
    for (const e of order) use(e, "无");
    return {missing, payment: order.some(e => missing[e] > 0) ? null : payment};
  }
  function withOverexert(player, cards, solve, pool = player.elements, strict = player.strict_arcane) {
    const normal = {...pool};
    let restricted = Number(strict || 0);
    for (const card of cards) {
      for (const [e, raw] of Object.entries(card.elements_gain || {})) {
        if (e === "无" && card.strict_arcane_only) restricted += Number(raw);
        else normal[e] = Number(normal[e] || 0) + Number(raw);
      }
    }
    return {...context(normal, solve, restricted), restricted};
  }
  function analyze(available, cost, solve) {
    const payment = solve(available, cost);
    if (!payment) return { kind: "unavailable", payment: null };
    // Every different exact payment must spend less of at least one element.
    // Cap each used element below this plan to find a witness, in <= 8 solves.
    for (const [element, amount] of Object.entries(payment)) {
      if (amount <= 0) continue;
      const capped = { ...available, [element]: amount - 1 };
      if (solve(capped, cost)) return { kind: "choice", payment: null };
    }
    return { kind: "unique", payment };
  }
  // A discount can leave several legal costs with the same total. Search
  // these *inside* each solve, including the capped solves used by analyze:
  // two costs paid by the same wildcard vector are still a single payment.
  function withCostOptions(solve) {
    return (pool, cost) => {
      if (!Array.isArray(cost)) return solve(pool, cost);
      for (const option of cost) {
        const payment = solve(pool, option);
        if (payment) return payment;
      }
      return null;
    };
  }
  // Reserve each single-element spell separately. Only its discounted share
  // of the generic cost is restricted, even when boosts are paid together.
  function paymentOptions(cost) {
    if (!cost?.sameElement?.length) return [cost];
    const {sameElement, ...base} = cost;
    let options = [base];
    for (const amount of sameElement) {
      // Two spells paid in opposite orders can produce the same preset.
      const unique = new Map();
      for (const option of options) {
        for (const elem of order) {
          const next = {...option, 无:option.无 - amount, required:{...option.required}};
          next[elem] = (next[elem] || 0) + amount;
          next.required[elem] = (next.required[elem] || 0) + amount;
          unique.set(order.map(e => next.required[e] || 0).join(","), next);
        }
      }
      options = [...unique.values()];
    }
    return options;
  }
  function context(normalAvailable, solve, strictArcane = 0) {
    const normalArcane = Number(normalAvailable["无"] || 0);
    const available = { ...normalAvailable };
    if (strictArcane > 0) available.无 = normalArcane + strictArcane;
    function constrainedSolve(limits, cost) {
      if (cost?.sameElement?.length) {
        for (const option of paymentOptions(cost)) {
          const payment = constrainedSolve(limits, option);
          if (payment) return payment;
        }
        return null;
      }
      const required = cost?.required;
      if (!required && !strictArcane) return solve(limits, cost);
      const pool = {...limits}, remaining = {...cost};
      delete remaining.required;
      for (const [elem, n] of Object.entries(required || {})) {
        if (!n) continue;
        if ((pool[elem] || 0) < n) return null;
        pool[elem] -= n;
        remaining[elem] -= n;
      }
      // Dedicated arcane pays generic costs only. An arcane limit caps the
      // combined spend, so uniqueness compares the actual wire payment vector.
      const maximum = Math.min(
        Math.max(0, strictArcane - (required?.无 || 0)),
        remaining.无 || 0,
        pool.无 || 0,
      );
      for (let used = maximum; used >= 0; used--) {
        const payment = solve(
          {...pool, 无: Math.min(normalArcane, (pool.无 || 0) - used)},
          {...remaining, 无: (remaining.无 || 0) - used},
        );
        if (!payment) continue;
        if (used) payment.无 = (payment.无 || 0) + used;
        for (const [elem, n] of Object.entries(required || {})) {
          if (n) payment[elem] = (payment[elem] || 0) + n;
        }
        return payment;
      }
      return null;
    }
    return { available, solve: withCostOptions(constrainedSolve) };
  }
  return { analyze, context, allocate, withOverexert, paymentOptions };
});
