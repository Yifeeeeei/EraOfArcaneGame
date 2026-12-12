/* Pure display helpers; gameplay eligibility remains engine-owned. */
(function (root) {
  const priority = [
    "横置",
    "石化",
    "眩晕",
    "冻结",
    "封印",
    "点燃",
    "虚弱",
    "冷却",
    "精通",
    "技能受限",
    "水纹",
  ];
  const aliases = {
    winter_bow_water_mark: "水纹",
    cannot_use_skill_until_turn: "技能受限",
  };
  function activeStatus(card, status) {
    return Number(card?.statuses?.[status]) > 0 && !card.suppressed_statuses?.includes(status);
  }
  function statuses(card, all = false, limit = 0) {
    if (!card || card.hidden || card.is_hidden) return [];
    const entries = card.is_horizontal ? [{ name: "横置", label: "横置" }] : [];
    for (const [key, raw] of Object.entries(card.statuses || {})) {
      if (/[A-Za-z_]/.test(key) && !aliases[key]) continue;
      const count = Number(raw),
        name = aliases[key] || key;
      if (
        count <= 0 ||
        !Number.isFinite(count) ||
        (!all && !priority.includes(name))
      )
        continue;
      const suppressed = !!card.suppressed_statuses?.includes(key);
      entries.push({
        name, suppressed,
        label:
          name +
          (count > 1 && key !== "cannot_use_skill_until_turn" ? count : "") +
          (suppressed && all ? "（暂不生效）" : ""),
      });
    }
    if (!all)
      entries.sort(
        (a, b) => priority.indexOf(a.name) - priority.indexOf(b.name),
      );
    return limit > 0 ? entries.slice(0, limit) : entries;
  }
  function slotPages(slots, capacity, bound = [], label = "技能") {
    const pages = [];
    function add(cards, count, kind, title) {
      for (let start = 0; start < count; start += 5) {
        pages.push({
          kind,
          start,
          label: `${title} ${start + 1}–${Math.min(start + 5, count)}`,
          entries: Array.from({ length: 5 }, (_, offset) => ({
            card: cards[start + offset] || null,
            index: start + offset,
            kind,
          })),
        });
      }
    }
    add(
      slots || [],
      Math.max(5, Number(capacity) || 5, slots?.length || 0),
      "normal",
      label,
    );
    if (bound.length) add(bound, bound.length, "bound", "绑定技能");
    return pages;
  }
  function cardPage(pages, id) {
    return pages.findIndex((page) =>
      page.entries.some((entry) => entry.card?.instance_id === id),
    );
  }
  function needsTarget(spell) {
    return !!spell?.needs_target;
  }
  function combatStats(card, declaredPower) {
    if (!card || card.hidden || card.is_hidden) return [];
    const nextAttack = declaredPower == null && Number.isFinite(card.next_attack_power);
    const power = declaredPower ?? (nextAttack ? card.next_attack_power : card.power);
    return [
      ["attack", "攻击", "攻", card.current_attack ?? card.attack],
      ["power", nextAttack ? "下次主攻威力" : "威力", "威", power],
    ].flatMap(([key, label, short, value]) => {
      const base = card[`base_${key}`] ?? card[key];
      if (!Number.isFinite(value) || value < 0 || (!(base >= 0) && value === 0 && key === "attack")) return [];
      const change = Number.isFinite(base) ? value - Math.max(base, 0) : 0;
      return [{ key, label, short, value, change, title: `${label} ${value}${change ? `（${change > 0 ? "+" : ""}${change}）` : ""}` }];
    });
  }
  // A hero appears both in the portrait and on the grid. Two copies of the
  // same spell, however, must stay separately selectable by instance ID.
  function boundSkillEntries(board) {
    if (!board || board.defeated) return [];
    const hosts = [board.hero, ...(board.units || []).flat(), ...(board.skills || []),
      ...(board.terrain || []).flat(), ...(board.equipment || [])];
    const seen = new Set(), entries = [];
    for (const host of hosts) {
      if (!host || host.is_hidden || host.hidden) continue;
      for (const card of host.bound_skills || []) {
        if (!card?.instance_id || card.is_hidden || card.hidden || seen.has(card.instance_id)) continue;
        entries.push({card, host});
        seen.add(card.instance_id);
        if (card.bound_skills?.length) hosts.push(card);
      }
    }
    return entries;
  }
  function consumeActionLabel(card) {
    const hasTapAbility =
      (card?.has_per_turn && card.per_turn_requires_tap) ||
      (card?.has_ultimate && card.ultimate_requires_tap);
    if (!hasTapAbility) return "消耗";
    return Object.values(card.elements_gain || {}).some((amount) => amount > 0)
      ? "消耗取元素"
      : "消耗（无负载）";
  }
  function abilityLabel(card, abilityType) {
    if (abilityType === "ultimate")
      return card?.ultimate_requires_tap ? "消耗发动绝技" : "绝技";
    const label = card?.per_turn_label;
    if (label && label !== "回合技" && label !== "消耗") return label;
    return card?.per_turn_requires_tap || label === "消耗" ? "消耗发动" : "回合技";
  }
  function lifePercent(hero) {
    const max = Number(hero.max_life ?? hero.life);
    const ratio = max > 0 ? Number(hero.current_life) / max : 0;
    return Math.min(100, Math.max(0, (ratio || 0) * 100)) + "%";
  }
  const eventLabels = {
    game_setup:"对局准备", game_start:"对局开始", turn_start:"回合开始", turn_end:"回合结束", game_over:"对局结束",
    summon:"召唤", equip:"装备", learn_skill:"学习技能", counter_set:"盖放反制", counter_revealed:"揭示反制",
    spell_cast:"声明法术", spell_reaction:"法术响应", spell_hit:"法术命中", spell_miss:"法术未命中",
    spell_cancelled:"法术取消", spell_hit_cancelled:"取消命中", defense_success:"防御成功", defense_attempt:"尝试防御",
    defense_delegated:"移交防御", damage:"受到伤害", damage_prevented:"阻止伤害", unit_attack:"直接攻击",
    unit_destroyed:"单位死亡", unit_returned:"返回手牌", unit_moved:"单位移动", ability_used:"发动能力",
    place_terrain:"放置地形", discard:"弃置", use_item:"使用道具", consume:"消耗", player_defeated:"败阵",
    draw_offer:"请求和局", draw_offer_declined:"拒绝和局", effect_trigger:"规则效果", load_loss:"失去负载",
    blood_rose_contract_bind:"绑定技能", natural_communion_distribute:"分配卡牌",
  };
  // Only public messages belong here. A spell's attack value is measured
  // before shields and prevention. Only a damage event confirms life loss.
  function publicEvent(evt, boardName) {
    const {type, data: d = {}} = evt;
    if (evt.player !== -1 || ["phase_change", "state_sync", "room_update", "seat_presence", "legendary_vfx"].includes(type)) return null;
    let label = eventLabels[type] || "规则结算";
    let owner = d.player ?? d.attacker_player ?? d.cast_player ?? d.defender;
    let card = d.card || d.skill || d.source;
    let note = "", tone = "";
    if (type === "shield_block") {
      owner = d.owner;
      label = d.broken ? "护盾破裂" : "护盾吸收";
      note = `−${d.prevented}，剩余 ${d.shield}`;
      tone = "shield";
    } else if (type === "damage" || type === "damage_prevented") {
      card = d.target;
      owner = card?.owner ?? card?.owner_id;
      const loss = type === "damage";
      if (Number.isFinite(d.amount)) note = loss ? `生命 −${d.amount}` : `${d.amount} 点`;
      if (loss && Number.isFinite(d.remaining)) note += `，剩余 ${Math.max(0, d.remaining)}`;
      tone = loss ? "loss" : "shield";
    } else if (type === "turn_start") {
      note = d.team == null ? boardName(d.current_player) : d.team === 0 ? "甲队" : "乙队";
      tone = "turn";
    } else if (type === "unit_attack" || type === "spell_hit") {
      if (type === "unit_attack") card = d.attacker;
      else owner = d.attacker;
      if (Number.isFinite(d.damage)) note = `攻击 ${d.damage}`;
    } else if (type === "defense_attempt") {
      note = `防御 ${d.defense_power} / 来袭 ${d.attack_power}`;
    } else if (type === "defense_delegated") {
      owner = d.target_player;
      note = `由${boardName(d.defender)}代防`;
    } else if (type === "consume") {
      const amounts = {...d.gained};
      if (d.strict_arcane_gained > 0) amounts.无 = (amounts.无 || 0) + d.strict_arcane_gained;
      note = Object.entries(amounts).filter(([,n]) => n > 0)
        .map(([key,n]) => (key === "无" ? "奥术" : key) + " +" + n).join("  ");
    } else if (Number.isFinite(d.power)) {
      note = `威力 ${d.power}`;
    }
    const name = card && !card.is_hidden && !card.hidden && !card.is_set_counter && type !== "counter_set" ? card.name : "";
    const seat = Number.isInteger(owner) && owner >= 0 ? boardName(owner) : "";
    return {label, text:[seat, name, note].filter(Boolean).join(" · "), tone};
  }
  const api = { lifePercent, activeStatus, statuses, slotPages, cardPage, needsTarget, combatStats, boundSkillEntries, consumeActionLabel, abilityLabel, publicEvent };
  if (typeof module !== "undefined") module.exports = api;
  root.ArcaneBattlePresentation = api;
})(typeof window === "undefined" ? globalThis : window);
