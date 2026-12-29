/* Pure display helpers; gameplay eligibility remains engine-owned. */
(function (root) {
  const priority = [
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
    "orin_seen_skill_kind:创造": "创造已用",
    "orin_seen_skill_kind:幻变": "幻变已用",
    "orin_seen_skill_kind:灵媒": "灵媒已用",
  };
  function activeStatus(card, status) {
    return Number(card?.statuses?.[status]) > 0 && !card.suppressed_statuses?.includes(status);
  }
  function statuses(card, all = false, limit = 0) {
    if (!card || card.hidden || card.is_hidden) return [];
    const entries = all && card.is_horizontal ? [{ name: "横置", label: "横置" }] : [];
    for (const [key, raw] of Object.entries(card.statuses || {})) {
      if (/[A-Za-z_]/.test(key) && !aliases[key]) continue;
      const count = Number(raw),
        name = aliases[key] || key;
      if (all && key === "战狂 炎者标记物" && Number.isInteger(count) && count >= 0) {
        entries.push({ name, label: "剩余标记物 " + count });
        continue;
      }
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
      const used = cards.filter(Boolean).length;
      const total = Math.ceil(count / 5);
      for (let start = 0; start < count; start += 5) {
        pages.push({
          kind,
          start,
          label: title,
          number: start / 5 + 1,
          total,
          count: kind === "bound" ? String(used) : `${used}/${Number(capacity) || count}`,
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
  // Both declarations spend shared bonuses on the main, then skill boosts,
  // then scroll boosts. Only decrement the local copy of the use counts.
  function spellPower(side, main, boosts, modifiers, preparation, adventure, target) {
    if (!main || main.is_sorcery) return null;
    const attacking = side === "attack";
    const sources = [main, ...boosts];
    const scrollCount = sources.filter(card => card.is_spell_scroll).length;
    const left = (modifiers || []).map(m => m.remaining_uses || 0);
    const powers = {};
    let total = 0, pending = "";
    for (const card of sources) {
      const id = card.instance_id;
      if (card.copies_spell) {
        pending = "待选择复制法术";
        continue;
      }
      const solo = attacking && card === main && !boosts.length && adventure?.relics?.includes("scabbard") && !adventure.used?.includes("scabbard");
      const bonus = (preparation[id] || 0) + (solo ? 2 : 0);
      if (!pending && card.pending_stats) pending = card.pending_stats;
      if (!preparation[id] && !pending) {
        if (card.preparation === "fire_consume") pending = "待消耗伙伴";
        if (card.preparation === "companion_support") pending = "待选择支援";
      }
      const plan = card[side + "_power_plan"];
      let power;
      if (plan) {
        if (card === main && (plan.by_target || plan.outside_front) && !target && !pending) pending = "待选择目标";
        power = (card === main ? plan.by_target?.[target?.key] ?? plan.main : plan.by_main?.[main.instance_id] ?? plan.boost) + bonus;
        if (card === main && target?.outsideFront) power += plan.outside_front || 0;
        if (scrollCount) power += plan.scroll_delta?.[scrollCount - 1] || 0;
        for (const i of plan.charges || []) {
          // The quote already includes the charge. Remove it if an earlier
          // source used it, before applying rounding and weakening.
          if (left[i] > 0) left[i]--;
          else power -= modifiers[i]?.amount || 0;
        }
        for (const [num, den] of plan.scales || []) power = Math.ceil(power * num / den);
        if (activeStatus(card, "虚弱")) power -= card.statuses["虚弱"];
      } else {
        const key = "effective_" + side;
        const quoted = card === main
          ? card[key + "_power"] ?? (attacking ? card.next_attack_power : undefined)
          : card[key + "_boost_power_by_main"]?.[main.instance_id] ?? card[key + "_boost_power"];
        power = (quoted ?? card.next_use_power ?? card.power ?? 0) + bonus;
      }
      powers[id] = Math.max(0, power);
      total += powers[id];
    }
    const mainPower = powers[main.instance_id] ?? 0;
    return {total, main: mainPower, boost: total - mainPower, powers, pending};
  }
  function defensePower(main, boosts = [], modifiers = [], preparation = {}) {
    return spellPower("defense", main, boosts, modifiers, preparation);
  }
  function attackPower(main, boosts = [], modifiers = [], preparation = {}, adventure = null, target = null, markers = {}) {
    const rainbow = main?.rainbow;
    if (rainbow) {
      const full = ["火","水","地","气","光"].every(elem => markers[elem] > 0);
      const contribution = (rainbow.base + (markers.地 || 0) * rainbow.earth_power) * (full ? rainbow.full_scale : 1);
      preparation = {...preparation, [main.instance_id]: contribution - rainbow.base};
    }
    const quote = spellPower("attack", main, boosts, modifiers, preparation, adventure, target);
    if (!quote || !Number.isFinite(main.attack_before_boosts)) return quote;
    const board = target?.owner;
    if (main.attack_by_board && board == null && !quote.pending) quote.pending = "待选择目标";
    if (!quote.pending) {
      let attack = main.attack_by_board?.[board] ?? main.attack_before_boosts;
      if (rainbow) attack += (markers.火 || 0) * rainbow.fire_attack;
      if (main.attack_power_step > 0) attack += Math.floor(quote.total / main.attack_power_step);
      for (const boost of boosts) attack += boost.boost_attack_bonus || 0;
      quote.attack = target?.terrainOnly || main.non_damaging_targets?.includes(target?.key) ? 0 : Math.max(0, attack);
    }
    return quote;
  }
  function combatStats(card, declaredPower, pending, declaredAttack) {
    if (!card || card.hidden || card.is_hidden) return [];
    // A committed spell may have spent a one-use bonus already. Match the
    // exact source so a second copy never inherits this cast's contribution.
    const id = card.instance_id;
    const matches = source => source.instance_id === id &&
      (!source.card_number || !card.number || source.card_number === card.number);
    const source = id && pending?.power_sources?.find(matches);
    const main = id && pending?.skill?.instance_id === id &&
      (!pending.skill.number || !card.number || pending.skill.number === card.number);
    if (Number.isFinite(source?.power)) declaredPower = source.power;
    const attack = main && Number.isFinite(pending.attack) ? pending.attack : declaredAttack ?? card.current_attack ?? card.attack;
    const nextAttack = declaredPower == null && Number.isFinite(card.next_attack_power);
    const nextUse = declaredPower == null && Number.isFinite(card.next_use_power);
    const power = declaredPower ?? (nextAttack ? card.next_attack_power : nextUse ? card.next_use_power : card.power);
    const powerLabel = nextAttack ? "下次主攻威力" : nextUse ? "下次使用威力" : "威力";
    return [
      ["attack", "攻击", "攻", attack],
      ["power", powerLabel, "威", power],
    ].flatMap(([key, label, short, value]) => {
      const base = card[`base_${key}`] ?? card[key];
      // Older match snapshots could add a bonus to a sorcery's absent power.
      if (key === "power" && card.is_sorcery && base < 0) return [];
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
  // Keep the transport's rejection text intact for diagnostics.
  function decisionMessage(message) {
    switch (message) {
      case "invalid selection": return "这个选项已不可用，请重新选择。";
      case "duplicate selection": return "同一目标只能选一次。";
      case "no pending action": return "这次选择已结束。";
      case "not your pending action": return "请等待对方完成选择。";
      case "not your turn": return "还没轮到你。";
    }
    if (/^unknown action:/.test(message)) return "暂不支持这个操作，请刷新后再试。";
    const limit = /^(must select at least|can select at most) (\d+)$/.exec(message);
    if (limit) return (limit[1] === "must select at least" ? "至少" : "最多") + "选择 " + limit[2] + " 项。";
    return message;
  }
  const eventLabels = {
    game_setup:"对局准备", game_start:"对局开始", turn_start:"回合开始", turn_end:"回合结束", game_over:"对局结束",
    summon:"召唤", equip:"装备", learn_skill:"学习技能", counter_set:"盖放反制", set_counter:"盖放反制", counter_revealed:"揭示反制",
    spell_cast:"声明法术", spell_reaction:"法术响应", spell_hit:"法术命中", spell_miss:"法术未命中",
    spell_cancelled:"法术取消", spell_hit_cancelled:"取消命中", defense_success:"防御成功", defense_attempt:"尝试防御",
    defense_delegated:"移交防御", damage:"受到伤害", damage_prevented:"阻止伤害", unit_attack:"直接攻击",
    unit_destroyed:"单位死亡", unit_returned:"返回手牌", unit_moved:"单位移动", ability_used:"发动能力",
    place_terrain:"放置地形", terrain_destroyed:"地形摧毁", discard:"弃置", use_item:"使用道具", consume:"消耗", player_defeated:"败阵",
    draw_offer:"请求和局", draw_offer_declined:"拒绝和局", effect_trigger:"规则效果", load_loss:"失去负载",
    blood_rose_contract_bind:"绑定技能", blood_rose_curse_bind:"绑定技能", natural_communion_distribute:"分配负载",
    item_cancelled:"道具取消", boost_spell_cancelled:"取消强化", spell_power_reduced:"降低威力",
    life_gain:"增加生命", charge_change:"充能变化", unit_transformed:"变形", deck_reveal:"翻开牌库",
    cloud_top_trading_house_draw:"抽牌", skill_locked:"技能受限",
    scarlet_wings_red_moon_damage:"伤害来源", punishment_rune_damage:"伤害来源",
  };
  function visibleName(card) {
    if (!card || card.hidden || card.is_hidden || card.is_set_counter) return "";
    return card.name || card.card_name || "";
  }
  function spellSources(data, includeMain) {
    const names = (data.power_sources || [])
      .filter(source => source && (includeMain || !source.is_main))
      .map(visibleName).filter(Boolean);
    return names.join(" + ");
  }
  // Only public messages belong here. A spell's attack value is measured
  // before shields and prevention. Only a damage event confirms life loss.
  function publicEvent(evt, boardName, {coordinate, findCard, team} = {}) {
    const {type} = evt;
    const d = evt.data || {};
    if (evt.player !== -1 || ["phase_change", "state_sync", "room_update", "seat_presence", "legendary_vfx",
      "draw_card", "search_card", "initial_draw", "mulligan_redraw", "pending_action"].includes(type)) return null;
    const square = pos => Number.isInteger(pos?.col) && Number.isInteger(pos?.row)
      ? coordinate?.(pos.col, pos.row) : "";
    const join = (...parts) => parts.filter(Boolean).join(" · ");
    // A search notification is a printed face, never a live hand reference.
    // Ordinary draws and the private search_card event remain excluded above.
    if (type === "search_reveal") {
      if (!visibleName(d.card) || !d.card.number || !Number.isInteger(d.player)) return null;
      const text = join(boardName(d.player), visibleName(d.source));
      return {label:"检索", text, tone:"search", revealed:d.card};
    }
    const target = visibleName(d.target);
    let label = eventLabels[type] || "规则结算";
    let owner = d.player ?? d.attacker_player ?? d.cast_player ?? d.defender;
    let card = d.card || d.skill || d.source;
    let note = "", tone = "";
    if (type === "adventure") {
      label = ({
        warning:"预兆", relic:"遗物", aid:"援护", miss:"归剑",
        drum:"旅程能力", moon:"旅程能力", command:"军令", hazard:"关卡", tide:"轮末",
      })[d.kind] || "冒险";
      note = d.message;
      tone = d.kind === "aid" ? "shield" : "";
    } else if (type === "shield_block") {
      owner = d.owner;
      card = d.target;
      label = d.broken ? "护盾破裂" : "护盾吸收";
      note = `−${d.prevented}，剩余 ${d.shield}`;
      tone = "shield";
    } else if (type === "damage" || type === "damage_prevented") {
      card = d.target;
      owner = card?.owner ?? card?.owner_id;
      const loss = type === "damage";
      if (Number.isFinite(d.amount)) note = loss ? `生命 −${d.amount}` : `${d.amount} 点`;
      if (loss && Number.isFinite(d.remaining)) note += `，剩余 ${Math.max(0, d.remaining)}`;
      if (!loss) note = join(visibleName(d.source), note);
      tone = loss ? "loss" : "shield";
    } else if (type === "game_setup") {
      note = "选择初始手牌";
    } else if (type === "game_start") {
      if (!team && Number.isInteger(d.first_player)) note = boardName(d.first_player) + "先手";
    } else if (type === "timeout") {
      label = "操作超时";
      owner = d.seat;
      note = ({turn:"自动结束出牌",mulligan:"保留手牌",disconnect:"未能重新连接",choice:"选择超时",defense:"防御超时"})[d.kind];
    } else if (type === "game_over") {
      if (d.winner === -2) note = d.reason === "draw_agreement" ? "双方同意和局" : "平局";
      else if (d.winner >= 0) {
        const winner = team ? (d.winner === 0 ? "甲队" : "乙队") : boardName(d.winner);
        note = join(d.reason === "timeout" && d.timeout, d.reason === "surrender" && Number.isInteger(d.actor) && boardName(d.actor) + "投降", winner + "获胜");
      }
    } else if (type === "turn_start") {
      note = d.team == null ? boardName(d.current_player) : d.team === 0 ? "甲队" : "乙队";
      tone = "turn";
    } else if (type === "unit_attack") {
      card = d.attacker;
      note = join(target && "→ " + target, Number.isFinite(d.damage) && `攻击 ${d.damage}`);
    } else if (type === "spell_cast" || type === "spell_hit" || type === "spell_miss") {
      owner ??= d.attacker;
      const pos = d.target?.type === "hero" ? "人物" : d.target?.type === "unit" && square(d.target.position);
      const aim = pos && "→ " + pos;
      if (type === "spell_cast") {
        const boosts = spellSources(d, false);
        const sorcery = d.is_sorcery || d.skill?.is_sorcery;
        if (sorcery) label = "施放咒术";
        note = join(boosts ? "强化 " + boosts : d.boost_count > 0 && `强化 ×${d.boost_count}`,
          !sorcery && Number.isFinite(d.power) && `威力 ${d.power}`, aim);
      } else {
        note = join(aim, type === "spell_hit" && Number.isFinite(d.power) && `威力 ${d.power}`,
          Number.isFinite(d.damage) && `攻击 ${d.damage}`, d.reason === "target_lost" && "目标失效");
      }
    } else if (type === "defense_attempt") {
      note = join(spellSources(d, true), `防御 ${d.defense_power} / 来袭 ${d.attack_power}`,
        d.overexerted > 0 && `透支 ×${d.overexerted}`);
    } else if (type === "defense_delegated") {
      owner = d.target_player;
      note = `由${boardName(d.defender)}代防`;
    } else if (type === "consume") {
      card ??= findCard?.(d.instance_id);
      const amounts = {...d.gained};
      if (d.strict_arcane_gained > 0) amounts.无 = (amounts.无 || 0) + d.strict_arcane_gained;
      note = Object.entries(amounts).filter(([,n]) => n > 0)
        .map(([key,n]) => (key === "无" ? "奥术" : key) + " +" + n).join("  ");
    } else if (type === "summon" || type === "place_terrain" || type === "terrain_destroyed") {
      if (type === "terrain_destroyed") owner = d.owner_id ?? owner;
      note = square(d.position);
    } else if (type === "unit_moved") {
      note = [square(d.from), square(d.to)].filter(Boolean).join(" → ");
    } else if (["equip", "learn_skill", "set_counter", "counter_set"].includes(type)) {
      if (type === "counter_set" || type === "set_counter") card = null;
      if (Number.isInteger(d.slot) && d.slot >= 0) note = `${d.slot + 1} 号位`;
    } else if (type === "ability_used") {
      if (!card?.hidden && !card?.is_hidden && !card?.is_set_counter) note = abilityLabel(card, d.ability);
    } else if (type === "scarlet_wings_red_moon_damage" || type === "punishment_rune_damage") {
      note = target && "→ " + target;
    } else if (type === "effect_trigger") {
      owner ??= card?.owner;
      // The engine already publishes the exact delta and total via charge_change.
      if (d.effect === "charge") return null;
      if (d.effect === "prayer") label = "祈咒";
      else if (d.effect === "apply_status" || d.effect === "apply_status_self") {
        label = "附加标记";
        const status = aliases[d.status] || (!/[A-Za-z_]/.test(d.status) && d.status);
        note = join(target, status && `${status} +${d.amount}`);
      } else if (d.effect === "gain_element") {
        label = "获得元素";
        note = `${d.element === "无" ? "奥术" : d.element} +${d.amount}`;
      } else if (d.effect === "heal") {
        label = "治疗";
        note = join(target, Number.isFinite(d.target?.current_life) && `当前生命 ${d.target.current_life}`);
      } else if (d.effect === "damage") {
        label = "伤害来源";
        note = target && "→ " + target;
      }
    } else if (type === "spell_reaction" && d.effect === "ice_dissolve_boost") {
      label = d.defense_use ? "追加防御强化" : "追加攻击强化";
      note = join(`+${d.boost_power} 威`, `总威力 ${d.power}`);
    } else if (type === "load_loss") {
      note = join(target, `${d.element === "无" ? "奥术" : d.element} −${d.amount}`);
    } else if (type === "charge_change") {
      note = `${d.amount > 0 ? "+" : ""}${d.amount}，当前 ${d.total}`;
    } else if (type === "life_gain") {
      card = d.target;
      note = `生命 +${d.amount}`;
    } else if (type === "blood_rose_contract_bind" || type === "blood_rose_curse_bind") {
      note = join(visibleName(d.host), d.power_bonus > 0 && `威力 +${d.power_bonus}`);
    } else if (type === "natural_communion_distribute" || type === "deck_reveal") {
      note = (d.cards || []).map(visibleName).filter(Boolean).join("、");
    } else if (type === "cloud_top_trading_house_draw") {
      note = `从对手卡组抽取 ${d.count} 张`;
    } else if (Number.isFinite(d.power)) {
      note = `威力 ${d.power}`;
    }
    const seat = Number.isInteger(owner) && owner >= 0 ? boardName(owner) : "";
    return {label, text:join(seat, visibleName(card), note), tone};
  }
  const api = { lifePercent, activeStatus, statuses, slotPages, cardPage, needsTarget, attackPower, defensePower, combatStats, boundSkillEntries, consumeActionLabel, abilityLabel, publicEvent, decisionMessage };
  if (typeof module !== "undefined") module.exports = api;
  root.ArcaneBattlePresentation = api;
})(typeof window === "undefined" ? globalThis : window);
