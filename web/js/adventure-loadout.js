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

  // A replacement always exchanges two physical cards, including duplicates.
  function problem(deck, cards, add, remove) {
    const card = cards[add];
    if (!card || !deck.bag.includes(add)) return "请先选一张行囊里的牌";
    const group = zone(card);
    const team = deck[group];
    if (!team.includes(remove)) return group === "skills" ? "请选择一张出战技能" : "请选择一张主卡";
    if (add === remove) return "两张牌相同";
    const count = team.filter(id => id === add).length;
    if (count >= (group === "skills" || legendary(card) ? 1 : 2)) return "已达同名上限";
    if (group === "skills" && legendary(card) && !legendary(cards[remove]) &&
        team.some(id => legendary(cards[id]))) return "请换下原传奇技能";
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

  function suggestions(deck, cards, pack, collected = [pack]) {
    let next = deck;
    const pairs = [];
    const demand = collected.flatMap(p => p.out);
    const progress = id => deck.bag.filter(card => card === id).length /
      Math.max(1, demand.filter(card => card === id).length);
    for (const add of new Set(pack.cards)) {
      // Two copies of the same reward may replace different starters. After a
      // manual swap, prefer the least fulfilled replacement across packs.
      // E.g. pursuit and cleanse can each replace one copy of the same guard.
      const options = pack.out.filter((_, i) => pack.cards[i] === add);
      options.sort((a, b) => progress(a) - progress(b));
      for (const remove of options) {
        const candidate = swap(next, cards, add, remove);
        if (!candidate) continue;
        pairs.push({ add, remove });
        next = candidate;
      }
    }
    return pairs;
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

  const api = { draft, zone, legendary, problem, swap, suggestions, difference };
  if (typeof module !== "undefined") module.exports = api;
  else root.ArcaneLoadout = api;
})(typeof window === "undefined" ? globalThis : window);
