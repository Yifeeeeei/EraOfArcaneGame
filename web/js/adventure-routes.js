/* The save supplies the only legal destinations. Draw the travelled road and
   the currently open branches over the routes still ahead. */
(function (root) {
  "use strict";
  function chart(j, nodes, run, spot) {
    const m = root.ArcaneI18n?.message || ((source, args) =>
      source.replace(/\{(\w+)\}/g, (_, key) => args[key]));
    const route = run.route || [], choices = run.choices || [];
    const siege = run.variant === "siege", banquet = run.variant === "banquet";
    const districts = siege ? j.districts : [], detours = banquet ? j.detours : [];
    const taken = districts.filter(id => route.includes(id)).length;
    const debts = route.filter(id => detours.includes(id));
    const closed = route.includes("m_grave") || choices.length === 1 && choices[0] === "m_grave";
    const visited = id => route.includes(id);
    function status(id) {
      if (choices.includes(id)) return id === spot ? "chosen" : "available";
      if (visited(id)) return "passed";
      let skipped = nodes[id].step <= route.length;
      if (siege) skipped = districts.includes(id) && taken === 2;
      if (banquet) skipped = detours.includes(id) ? closed : nodes[id].step === 2 && route.length >= 2;
      return skipped ? "skipped" : "future";
    }
    function title(id) {
      let step = route.indexOf(id) + 1;
      if (!step && choices.includes(id)) step = route.length + 1;
      if (!step && siege) {
        if (districts.includes(id)) return m("城区");
        if (id === "c_bell") step = 4;
      }
      if (!step && banquet) {
        if (detours.includes(id)) return m("绕行");
        if (id === "m_grave") return m("赴约");
        if (id === "m_cup") return m("终战");
      }
      return m("第" + "零一二三四五六七"[step || nodes[id].step] + "战");
    }
    function gifts(id) {
      if (["skipped","passed"].includes(status(id))) return [];
      const n = nodes[id];
      if (districts.includes(id)) return n.gifts.slice(taken);
      return n.gift && !run.relics?.includes(n.gift) ? [n.gift] : [];
    }
    function consequence(id) {
      const n = nodes[id];
      if (districts.includes(id)) {
        if (visited(id)) return m("已攻下，王座失去这处支援。");
        return m(taken < 2 ? "若未攻下，{support}" : "支援王座 · {support}", {support:m(n.support)});
      }
      if (detours.includes(id)) {
        if (status(id) === "skipped") return m("已绕过此处，终战不受这枚印记影响。");
        return m(visited(id) ? "已留下印记。{support}" : "多得一件遗物。{support}", {support:m(n.support)});
      }
      if (siege && id === "c_throne") {
        if (taken < 2) return m("未攻下的两处城区将支援王座。");
        return m(run.hard ? "每回合同时支援" : "从敌方第一回合起轮流支援") + " · " +
          districts.filter(k => !visited(k)).map(k => m("{name}，{support}", {name:m(nodes[k].name),support:m(nodes[k].support)})).join(" ");
      }
      if (banquet && ["m_grave","m_cup"].includes(id)) {
        if (id === "m_grave" && !closed) return m("继续前行，放弃余下的绕行机会。");
        if (!closed) return m("每多绕行一处，终战每次月蚀便多结算一个印记。");
        return debts.length ? debts.map(k => m(nodes[k].name) + " · " + m(nodes[k].support.replace("终战每次月蚀前，",""))).join(" ") : m("没有绕行印记。");
      }
      return "";
    }
    const roads = new Map();
    function connect(from, to, active = "") {
      if (!from || !to) return;
      const a = nodes[from], b = nodes[to], mid = (a.y + b.y) / 2;
      let d = `M${a.x} ${a.y} C${a.x} ${mid} ${b.x} ${mid} ${b.x} ${b.y}`;
      // Bend the diagonal between opposite districts around the clock tower.
      if (districts.includes(from) && districts.includes(to) && Math.abs(a.x-b.x)>40 && Math.abs(a.y-b.y)>15) {
        d = `M${a.x} ${a.y} Q50 83 ${b.x} ${b.y}`;
      }
      const key = [from,to].sort().join("-");
      roads.set(key, {key, d, active});
    }
    function link(groups) {
      for (let i = 1; i < groups.length; i++) {
        for (const a of groups[i-1]) for (const b of groups[i]) connect(a,b);
      }
    }
    if (siege) {
      if (!taken) link([["c_gate"],districts]);
      if (taken === 1) link([districts.filter(id => !visited(id)),["c_bell"]]);
      link([["c_bell"],["c_stairs"],["c_throne"]]);
    } else if (banquet) {
      link(j.path.slice(0,3));
      if (!closed) {
        if (!debts.length) {
          link([["m_feast"],detours]);
          connect("m_feast","m_grave");
        }
        link([detours.filter(id => !visited(id)),["m_grave"]]);
        connect(...detours);
      }
      connect("m_grave","m_cup");
    } else link(j.path);
    route.forEach((id,i) => connect(route[i-1],id,"crossed"));
    for (const id of choices) connect(route.at(-1),id,id === spot ? "crossed" : "open");
    let progress = m("胜 {wins} / 6", {wins:route.length});
    if (siege) progress = m("攻城 {taken} / 2", {taken});
    if (banquet) progress = m("胜 {wins} 场　印记 {marks}", {wins:route.length,marks:debts.length});
    return {paths:[...roads.values()], progress, status, title, gifts, consequence};
  }
  if (typeof module !== "undefined") module.exports = chart;
  else root.ArcaneRouteChart = chart;
})(typeof window === "undefined" ? globalThis : window);
