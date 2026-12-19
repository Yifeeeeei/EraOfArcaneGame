/* Inventory belongs to the journey. Draft changes never touch a regular deck. */
(function (root) {
  "use strict";

  function draft(saved) {
    return {
      main: [...saved.main], skills: [...saved.skills], bag: [...(saved.bag || [])],
    };
  }

  function zone(card) {
    return card.type === "技能" ? "skills" : "main";
  }
  function legendary(card) {
    return card.tag?.split("-").includes("传奇");
  }

  function unavailable(deck, cards, add) {
    const card = cards[add];
    if (!card || !deck.bag.includes(add)) return "请先选一张行囊里的牌";
    const group = zone(card);
    const team = deck[group];
    const count = team.filter(id => id === add).length;
    return count >= (group === "skills" || legendary(card) ? 1 : 2) ? "已达同名上限" : "";
  }

  // A replacement always exchanges two physical cards, including duplicates.
  function problem(deck, cards, add, remove) {
    const reason = unavailable(deck, cards, add);
    if (reason) return reason;
    const card = cards[add];
    const group = zone(card);
    const team = deck[group];
    if (!team.includes(remove)) return group === "skills" ? "请选择一张出战技能" : "请选择一张主卡";
    if (add === remove) return "同名";
    if (group === "skills" && legendary(card) && !legendary(cards[remove]) &&
        team.some(id => legendary(cards[id]))) return "传奇上限";
    return "";
  }

  function swap(deck, cards, add, remove) {
    if (problem(deck, cards, add, remove)) return null;
    const next = draft(deck);
    const team = next[zone(cards[add])];
    team[team.indexOf(remove)] = add;
    next.bag[next.bag.indexOf(add)] = remove;
    return next;
  }

  // Return newly added copies without collapsing duplicate card numbers.
  function difference(before, after) {
    const remaining = new Map();
    for (const id of before) remaining.set(id, (remaining.get(id) || 0) + 1);
    return after.filter(id => {
      if (!remaining.get(id)) return true;
      remaining.set(id, remaining.get(id) - 1);
      return false;
    });
  }

  const api = { draft, zone, legendary, unavailable, problem, swap, difference };
  if (typeof module !== "undefined") module.exports = api;
  else root.ArcaneLoadout = api;
})(typeof window === "undefined" ? globalThis : window);
