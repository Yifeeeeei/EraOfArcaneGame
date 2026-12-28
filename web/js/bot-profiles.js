const ArcaneBotProfiles = Object.freeze([
  {
    id: "royal-fire-aggro-v1",
    recipe: "王权纷争/快攻火",
    name: "快攻火 · 维兰德",
    heroNumber: "4111002",
    description: "前期积累负载，随后以火焰法术连续进攻。",
  },
  {
    id: "royal-thunderlight-midrange-v1",
    recipe: "王权纷争/雷光气",
    name: "雷光气 · 索兰德",
    heroNumber: "4311101",
    description: "发展气光负载与雷光组件，保护关键伙伴，以大气法术控制战场。",
  },
  {
    id: "royal-dawn-light-v1",
    recipe: "王权纷争/破晓光",
    name: "破晓光 · 蕾曦娅",
    heroNumber: "4511003",
    description: "先学破晓，再召唤光辉伙伴提高威力。铺满战场后，用归心和团结压制敌阵，再让日轮法师重置破晓。",
  },
  {
    id: "royal-dream-water-v1",
    recipe: "王权纷争/幻梦水",
    name: "幻梦水 · 沃尔波特（强化）",
    heroNumber: "4211002",
    description: "积蓄水纹负载，以「心海迷离」压制密集站位。",
    enhancement: "学习「心海迷离」少花费 1 水，每局首次施放即可选择范围。",
  },
  {
    id: "royal-corrosion-earth-v1",
    recipe: "王权纷争/腐蚀地",
    name: "腐蚀地 · 杰德（强化）",
    heroNumber: "4411101",
    description: "用「自然交感」集中负载，反复重置伙伴再消耗。",
    enhancement: "学习「蔽天阵 血沙」少花费 1 地、1 暗。",
  },
  {
    id: "royal-red-moon-v1",
    recipe: "王权纷争/红月暗",
    name: "红月暗 · 休伯特（强化）",
    heroNumber: "4611101",
    description: "前期用自伤积累暗影负载，再趁红月连续施法。",
    enhancement: "「红月」学习费用减少 1 暗，冷却减少 1。",
  },
  {
    id: "royal-air-aggro-v1",
    recipe: "王权纷争/快攻气",
    name: "快攻气 · 肃",
    heroNumber: "4311001",
    description: "用驭风师弃牌换取大气元素，再召唤斯帕罗，按本回合弃牌数打出额外伤害。",
  },
  {
    id: "royal-big-earth-v1",
    recipe: "王权纷争/大哥地",
    name: "大哥地 · 麦吉教授",
    heroNumber: "4411003",
    description: "借麦吉教授的减费提前召唤大型伙伴。伙伴身上的地脉负载越多，石破天惊的威力就越高。",
  },
  {
    id: "tournament-fire-v1",
    recipe: "冠军卡组/第二届巫师大会冠军-超科-原火焚天",
    name: "原火焚天 · 梵天",
    heroNumber: "4111003",
    title: "第二届巫师大会冠军 · 超科",
    description: "学会激情之火，等法术和卷轴备齐再发动梵天的绝技。这一回合每次火焰法术命中，既能抽牌，又能永久增加负载。",
  },
]);

// Keep the AI builds pinned. Only the displayed strength follows the catalog.
const ArcaneBotGuide = (() => {
  let pending;
  async function ratedProfiles() {
    pending ??= ArcaneUI.request("/assets/preconstructed-decks.json", {cache: "no-cache"})
      .then(({decks}) => {
        const ratings = new Map(decks.map(d => [d.id, d.stars]));
        return ArcaneBotProfiles.map(p => ({...p, stars: ratings.get(p.recipe)}));
      }).catch(() => {
        pending = null;
        return ArcaneBotProfiles;
      });
    return pending;
  }
  // Standalone LAN games have no accounts. Store one flag per opponent to
  // avoid losing a win when two tabs finish at the same time.
  function key(name, id) {
    return "eraofarcane.solo.win." + JSON.stringify([name.trim(), id]);
  }
  function localWins(name) {
    try {
      return ArcaneBotProfiles.filter(p => localStorage.getItem(key(name, p.id)) === "1").map(p => p.id);
    } catch { return []; }
  }
  function recordLocalWin(name, state, slot) {
    if (!name || !state?.local_bot_match || !state.bot_opponent || state.mode === "2v2" ||
        state.phase !== "game_over" || slot < 0 || state.winner !== slot ||
        !ArcaneBotProfiles.some(p => p.id === state.bot_profile)) return;
    try { localStorage.setItem(key(name, state.bot_profile), "1"); }
    catch { /* Allow play without local storage. */ }
  }
  return {ratedProfiles, localWins, recordLocalWin};
})();
