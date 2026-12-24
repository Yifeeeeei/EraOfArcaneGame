/* Public battle cues. Playback never participates in game timing or choices. */
(function (root) {
  "use strict";

  const elements = {
    火: "fire", 水: "water", 气: "air", 地: "earth",
    光: "light", 暗: "dark", 无: "arcane",
  };
  // Attack recordings contain both parts. Split just ahead of the transient
  // so the release is heard only after the authoritative spell_hit event.
  const attacks = {
    "3511010": ["legend-dawn", 1.13],
    "3211101": ["legend-mind-sea", 1.13],
    "3111102": ["legend-primal", 1.13],
    "3411102": ["legend-blood-sand", 1.13],
    "3011101": ["legend-oneness", 0.96],
    "3111101": ["legend-inferno", 0.96],
    "3511101": ["legend-skyward", 0.96],
    "3511102": ["legend-last-stand", 0.96],
    "3611102": ["legend-erebos", 0.96],
  };
  const weather = {
    "3611101": "legend-moon", "3211102": "legend-snowfield", "3411101": "legend-time",
  };
  const table = {
    draw_card: "draw", search_card: "draw", discard: "discard", turn_start: "turn", consume: "consume",
    learn_skill: "learn", equip: "equip", summon: "summon", unit_destroyed: "depart",
    counter_revealed: "counter", spell_reaction: "sorcery",
  };
  const recent = new Map();
  let lastWindow, swingTarget;

  function play(id, options = {}) {
    // Draw chains, group healing and simultaneous deaths share one cue.
    // Keep cast and hit separate even when both use the same recording.
    const key = options.group === "battle-cast" ? id + ":cast" : id;
    const now = performance.now();
    if (now - recent.get(key) < 145) return;
    recent.set(key, now);
    root.ArcaneAudio?.play(id, { group: "battle", ...options });
  }
  function finishCast() {
    root.ArcaneAudio?.cancel("battle-cast");
    root.ArcaneAudio?.cancel("battle-prompt");
  }
  function reset() {
    recent.clear();
    lastWindow = swingTarget = undefined;
    finishCast();
    root.ArcaneAudio?.cancel("battle-swing");
    root.ArcaneAudio?.cancel("battle");
  }
  function visible(card) {
    return card && !card.is_hidden && !card.hidden && !card.is_set_counter;
  }
  function spell(d, cast) {
    const skill = d.skill;
    if (!visible(skill) || weather[skill.number]) return;
    if (skill.number === "3311102") {
      if (cast) play("legend-silverleaf");
      return;
    }
    if (d.is_sorcery || skill.is_sorcery) {
      if (cast) play("sorcery");
      return;
    }
    if (!cast && d.affected_positions?.length === 0) return;
    const legend = attacks[skill.number];
    if (legend) {
      const [id, impact] = legend;
      const cut = impact - 0.03;
      play(id, cast ? { group: "battle-cast", duration: cut } : { offset: cut });
    } else {
      const element = elements[skill.category] || "arcane";
      if (cast) play(element + "-cast", { group: "battle-cast" });
      else play(element + "-hit");
    }
  }
  function event(evt, state, slot, spectator) {
    if (!evt || document.hidden || state?.phase === "game_over") return;
    if (evt.player >= 0 && (spectator || evt.player !== slot)) return;
    const d = evt.data || {};
    if (Object.hasOwn(table, evt.type)) {
      play(table[evt.type]);
      return;
    }
    switch (evt.type) {
      case "adventure":
        if (d.kind === "warning") play("river-knock");
        else if (d.kind === "aid") play("river-answer");
        else if (d.kind === "drum") play("fire-hit", { volume: .78 });
        else if (d.kind === "moon") play("dark-cast", { volume: .75 });
        else if (d.kind === "hazard") play("counter", { volume: .65 });
        else if (d.kind === "relic") play("equip", { volume: .65 });
        else if (d.kind === "tide" || d.kind === "miss") play("water-hit", { volume: .72 });
        break;
      case "opponent_draw":
        if (d.count > 0) play("draw");
        break;
      case "unit_attack":
        play("slash");
        // The announced attack value precedes shields and prevention.
        swingTarget = d.damage > 0 ? d.target?.instance_id : undefined;
        break;
      case "damage":
        if (swingTarget && swingTarget === d.target?.instance_id && d.amount > 0) {
          play("hit", { delay: 140, group: "battle-swing" });
          swingTarget = undefined;
        }
        break;
      case "shield_block":
        if (d.prevented > 0) play(d.broken ? "shield-break" : "shield-absorb");
        break;
      case "defense_window":
        if (spectator || evt.player !== slot || (d.window_id != null && d.window_id === lastWindow)) break;
        lastWindow = d.window_id;
        play("prompt", { group: "battle-prompt", delay: 180 });
        break;
      case "defense_attempt":
        root.ArcaneAudio?.cancel("battle-prompt");
        break;
      case "defense_success":
        finishCast();
        play("block");
        break;
      case "spell_cancelled":
      case "spell_hit_cancelled":
      case "spell_miss":
        finishCast();
        break;
      case "legendary_vfx":
        // A copied spell has its own cast and resolution. Only borrow the
        // page-turning introduction, never the preview's example fireball.
        if (d.scene === "learned_spell_copy") play("legend-phantasm", { duration: 0.54 });
        break;
      case "spell_cast":
        spell(d, true);
        break;
      case "spell_hit":
        finishCast();
        spell(d, false);
        break;
    }
  }

  // Read only the public battlefield. Hands, pending choices and face-down
  // cards cannot trigger weather or healing cues on another player's client.
  function field(state) {
    const boards = state.mode === "2v2" ? state.players || [] : [state.you, state.opponent];
    const life = new Map(), shields = new Map(), active = new Set();
    function inspect(card) {
      if (!visible(card)) return;
      const id = weather[card.number];
      if (id && card.statuses?.["异能持续"] > 0 && !(card.statuses?.["石化"] > 0)) active.add(id);
      for (const bound of card.bound_skills || []) inspect(bound);
    }
    boards.forEach((board, index) => {
      if (!board) return;
      shields.set(board.player_id ?? index, board.shield || 0);
      for (const column of board.units || []) {
        for (const unit of column || []) {
          if (!visible(unit)) continue;
          if (unit.instance_id) life.set(unit.instance_id, unit.current_life);
          inspect(unit);
        }
      }
      for (const column of board.terrain || []) for (const card of column || []) inspect(card);
      for (const card of board.skills || []) inspect(card);
      for (const card of board.equipment || []) inspect(card);
    });
    if (state.red_moon_active === true) active.add("legend-moon");
    if (state.red_moon_active === false) active.delete("legend-moon");
    return { life, shields, active };
  }
  function snapshot(next, old, slot, spectator) {
    const target = swingTarget;
    swingTarget = undefined;
    if (!next || !old || next.revision <= old.revision || document.hidden) return;
    if (next.phase === "game_over") {
      finishCast();
      return;
    }
    const before = field(old), after = field(next);
    // Spectators only receive unit_attack. A visible life loss can confirm
    // the strike without disclosing any private damage or prevention event.
    if (spectator && target && after.life.get(target) < before.life.get(target)) {
      play("hit", { delay: 140, group: "battle-swing" });
    }
    for (const id of after.active) if (!before.active.has(id)) play(id);
    for (const [seat, value] of after.shields) {
      if (value > before.shields.get(seat)) {
        play("shield-gain");
        break;
      }
    }
    for (const [id, value] of after.life) {
      if (value > before.life.get(id)) {
        play("heal");
        break;
      }
    }
  }

  root.ArcaneBattleAudio = { event, snapshot, reset };
})(window);
