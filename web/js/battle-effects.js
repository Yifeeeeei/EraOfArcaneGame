/* Decorative event consumer. Never dispatches, queues or delays game actions. */
(function (root) {
  "use strict";
  const colors = {
    火: "#ee9857",
    水: "#8fcbd7",
    气: "#b4e0c4",
    地: "#b7a072",
    光: "#e9d59a",
    暗: "#bd9ab7",
    无: "#b8bedb",
  };
  const kinds = {
    火: "fire",
    水: "water",
    气: "air",
    地: "earth",
    光: "light",
    暗: "dark",
    无: "arcane",
  };
  const dawnNumber = "3511010";
  const mindSeaNumber = "3211101";
  const primalFlameNumber = "3111102";
  const statusMarks = Object.freeze(["点燃", "冻结", "隐蔽", "石化", "护盾"]);
  const timers = new Set();
  let previous = new Map();
  let redMoonActive = false;
  function later(fn, ms) {
    const t = setTimeout(() => {
      timers.delete(t);
      fn();
    }, ms);
    timers.add(t);
    return t;
  }
  function allowed() {
    return root.ArcaneUI?.preferences().effects !== "off" && !document.hidden;
  }
  function reduced() {
    return (
      root.ArcaneUI?.preferences().motion === "reduced" ||
      matchMedia("(prefers-reduced-motion:reduce)").matches
    );
  }
  function layer() {
    return document.querySelector(".vfx-layer");
  }
  function point(node) {
    if (!node) return null;
    const r = node.getBoundingClientRect();
    if (!r.width || !r.height) return null;
    return {
      x: r.left + r.width / 2,
      y: r.top + r.height / 2,
      width: r.width,
      height: r.height,
    };
  }
  function byID(id) {
    if (!id) return null;
    const escaped = CSS.escape(String(id));
    return (
      document.querySelector(
        '.unit-cell[data-instance-id="' + escaped + '"]',
      ) ||
      document.querySelector('.slot[data-instance-id="' + escaped + '"]') ||
      document.querySelector('.team-slot[data-instance-id="' + escaped + '"]') ||
      document.querySelector('[data-defense-card="' + escaped + '"]')
    );
  }
  function atPosition(owner, col, row) {
    return document.querySelector(
      '.unit-cell[data-owner-id="' +
        Number(owner) +
        '"][data-col="' +
        Number(col) +
        '"][data-row="' +
        Number(row) +
        '"]',
    );
  }
  function center() {
    const r = boardBounds();
    return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
  }
  function boardBounds() {
    return document.querySelector(".battlefield-center")?.getBoundingClientRect() ||
      layer()?.getBoundingClientRect() ||
      { left: 0, top: 0, width: innerWidth, height: innerHeight };
  }
  function visibleBoardBounds() {
    const grids = Array.from(document.querySelectorAll(".battlefield-center .board-grid, .team-unit-grid"))
      .map((node) => node.getBoundingClientRect())
      .filter((rect) => rect.width && rect.height);
    let board = boardBounds();
    if (grids.length) {
      const left = Math.min(...grids.map((rect) => rect.left));
      const top = Math.min(...grids.map((rect) => rect.top));
      board = {
        left, top,
        width: Math.max(...grids.map((rect) => rect.right)) - left,
        height: Math.max(...grids.map((rect) => rect.bottom)) - top,
      };
    }
    const stage = layer()?.getBoundingClientRect();
    if (!stage) return board;
    const left = Math.max(board.left, stage.left);
    const top = Math.max(board.top, stage.top);
    const width = Math.min(board.left + board.width, stage.right) - left;
    const height = Math.min(board.top + board.height, stage.bottom) - top;
    return width >= 180 && height >= 180 ? { left, top, width, height } : stage;
  }
  function cardPoint(card) {
    if (!card) return null;
    const dom = point(byID(card.instance_id));
    if (dom) return dom;
    const old = previous.get(card.instance_id);
    if (old?.point) return old.point;
    return card.position
      ? point(atPosition(card.owner ?? card.owner_id, card.position.col, card.position.row))
      : null;
  }
  function anchor(card) {
    return cardPoint(card) || center();
  }
  function add(className, p, color, text, ms = 850) {
    if (!allowed()) return;
    const parent = layer();
    if (!parent) return;
    const stage = parent.getBoundingClientRect();
    const overlays = parent.querySelectorAll(".arcane-vfx");
    if (overlays.length >= 24) overlays[0].remove();
    const n = document.createElement("div");
    n.className = "arcane-vfx " + className + (reduced() ? " vfx-static" : "");
    n.setAttribute("aria-hidden", "true");
    n.style.left = p.x - stage.left + "px";
    n.style.top = p.y - stage.top + "px";
    n.style.setProperty("--fx", color || colors["无"]);
    if (text) n.textContent = text;
    parent.append(n);
    later(() => n.remove(), reduced() ? 450 : ms);
    return n;
  }
  function pulse(card, kind = "arcane", label = "") {
    const p = anchor(card);
    add(
      "vfx-ring vfx-" + kind,
      p,
      colors[Object.keys(kinds).find((k) => kinds[k] === kind)],
    );
    if (label) add("vfx-label", p, null, label, 1000);
  }
  function placeInSlot(data, zone, slot, spectator) {
    const owner = data.player ?? data.card?.owner;
    const side = owner === (spectator ? 0 : slot) ? "my" : "opponent";
    const lane = document.querySelector(`[data-slot-lane$="-${zone}"][data-owner-id="${Number(owner)}"]`) ||
      document.querySelector(`[data-slot-lane="${side}-${zone}"]:not([data-owner-id])`);
    if (!lane) return;

    const index = data.slot;
    const identified = Number.isInteger(index) && index >= 0;
    const destination = identified
      ? lane.querySelector(`[data-slot-index="${index}"]`)
      : byID(data.card?.instance_id);
    const position = point(destination);
    const color = colors[data.card?.category];
    if (position) {
      const marker = add("vfx-slot-placement", position, color, null, 800);
      if (marker) {
        marker.style.width = position.width + "px";
        marker.style.height = position.height + "px";
      }
    } else if (identified) {
      const heading = point(lane.querySelector(".slot-heading"));
      const label = zone === "skills" ? "技能" : "装备";
      if (heading) add("vfx-slot-notice", heading, color, `${label} ${index + 1}`, 900);
    }
  }
  function spellScene() {
    return {
      layer: layer(),
      reduced: reduced(),
      low: root.ArcaneUI?.preferences().effects === "low",
    };
  }
  function fadeLegendaryCasts() {
    for (const canvas of layer()?.querySelectorAll(".vfx-mind-sea-cast, .vfx-primal-cast") || []) {
      canvas.classList.add("vfx-cast-out");
    }
  }
  function trail(from, to, element) {
    root.ArcaneSpellVFX.cast(spellScene(), from, to, element, kinds[element] || "arcane");
  }
  function playerBoard(state, player, slot, spectator) {
    if (state?.mode === "2v2") return state.players?.find(board => board.player_id === Number(player));
    return (spectator ? player === 0 : player === slot) ? state?.you : state?.opponent;
  }
  function targetPoint(target, attacker, state, slot, spectator) {
    if (!target || target.type === "none") return null;
    const caster = playerBoard(state, attacker, slot, spectator);
    const enemy = state?.mode === "2v2"
      ? state.players?.find(board => board.team !== caster?.team && !board.defeated)?.player_id
      : 1 - Number(attacker);
    const owner = target.owner_id ?? (target.type === "hero" ? attacker : enemy);
    if (target.type === "hero") {
      return cardPoint(playerBoard(state, owner, slot, spectator)?.hero);
    }
    const pos = target.type === "unit" ? target.position : target.area_origin;
    if (pos) return point(atPosition(owner, pos.col, pos.row));
    return cardPoint(target);
  }
  function hitPoints(data, state, slot, spectator) {
    if (!Array.isArray(data.affected_positions)) {
      return [targetPoint(data.target, data.attacker, state, slot, spectator)].filter(Boolean);
    }
    const seen = new Set();
    return data.affected_positions.flatMap(({ owner_id, col, row }) => {
      const key = [owner_id, col, row].join(":");
      if (seen.has(key)) return [];
      seen.add(key);
      const p = point(atPosition(owner_id, col, row));
      return p ? [p] : [];
    });
  }
  function isLegendary(card) {
    return String(card?.tag || "").split(/[-,，、\s]+/).includes("传奇");
  }
  function legendary(card) {
    const parent = layer();
    if (!parent || !allowed() || !card?.name) return;
    parent.querySelector(".legendary-arrival")?.remove();
    const banner = document.createElement("div");
    banner.className =
      "legendary-arrival" + (reduced() ? " legend-static" : "");
    banner.setAttribute("role", "status");
    const halo = document.createElement("div");
    halo.className = "legendary-halo";
    halo.innerHTML = ArcaneUI.crest;
    halo.setAttribute("aria-hidden", "true");
    const label = document.createElement("span");
    label.className = "legendary-kicker";
    label.textContent = "LEGEND AWAKENS";
    const art = document.createElement("div");
    art.className = "legendary-art";
    const img = document.createElement("img");
    // This temporary DOM node has a fixed viewport and no Vue unmount lifecycle.
    const attrs = ArcaneUI.artAttrs(card, false);
    for (const [key, value] of Object.entries(attrs)) {
      if (key === "onLoad") img.onload = value;
      else if (value !== null) img.setAttribute(key, value);
    }
    img.alt = "";
    img.onerror = ArcaneUI.imageError;
    art.append(img);
    const name = document.createElement("strong");
    name.textContent = card.name;
    const skip = document.createElement("button");
    skip.className = "mini-btn";
    skip.textContent = "跳过";
    skip.setAttribute("aria-label", "跳过登场特效");
    skip.onclick = () => banner.remove();
    const identity = document.createElement("span");
    identity.className = "legendary-identity";
    identity.textContent = [
      card.category === "无" ? "奥术" : card.category,
      card.type,
    ]
      .filter(Boolean)
      .join(" · ");
    banner.append(halo, label, art, name, identity, skip);
    parent.append(banner);
    later(() => banner.remove(), reduced() ? 1200 : 1600);
  }
  function cardsIn(state, slot, spectator) {
    const result = new Map();
    const boards = state?.mode === "2v2" ? (state.players || []).map(p => [p.player_id, p]) :
      [[spectator ? 0 : slot, state?.you], [spectator ? 1 : 1 - slot, state?.opponent]];
    for (const [owner, p] of boards) {
      if (!p) continue;
      const push = (card, pos) => {
        if (card && !card.is_hidden && !card.hidden && card.instance_id)
          result.set(card.instance_id, {
            card,
            owner,
            point:
              point(byID(card.instance_id)) ||
              (pos ? point(atPosition(owner, pos.col, pos.row)) : null),
          });
      };
      for (let c = 0; c < 3; c++)
        for (let r = 0; r < 3; r++) push(p.units?.[c]?.[r], { col: c, row: r });
      for (const card of [...(p.skills || []), ...(p.equipment || [])])
        push(card);
    }
    return result;
  }
  function moonActive(state, field) {
    if (typeof state?.red_moon_active === "boolean") return state.red_moon_active;
    return [...field.values()].some(({ card }) =>
      card.number === "3611101" && Number(card.statuses?.["异能持续"]) > 0 &&
      !(Number(card.statuses?.["石化"]) > 0)
    );
  }
  function syncMoonScene() {
    document.documentElement.classList.toggle("red-moon-table", redMoonActive && allowed());
    if (!redMoonActive) layer()?.querySelector(".vfx-red-moon")?.remove();
  }
  function snapshot(next, old, slot, spectator) {
    const now = cardsIn(next, slot, spectator),
      oldMap = cardsIn(old, slot, spectator);
    redMoonActive = moonActive(next, now);
    syncMoonScene();
    if (redMoonActive && old && !moonActive(old, oldMap) && allowed()) {
      add("vfx-red-moon", center(), "#d18077", null, 1380);
    }
    if (old && next.revision !== old.revision && allowed())
      for (const [id, entry] of now) {
        const before = oldMap.get(id)?.card,
          card = entry.card;
        if (!before) continue;
        const delta = Number(card.current_life) - Number(before.current_life);
        if (delta && Number.isFinite(delta)) {
          add(
            "vfx-number " + (delta < 0 ? "vfx-loss" : "vfx-gain"),
            entry.point || center(),
            null,
            (delta > 0 ? "+" : "") + delta,
            1050,
          );
        }
        if (!before.is_horizontal && card.is_horizontal) {
          const element = byID(id);
          if (element && !reduced()) {
            element.classList.add("card-tapped");
            later(() => element.classList.remove("card-tapped"), 400);
          }
        }
        for (const [status, count] of Object.entries(card.statuses || {})) {
          if (
            Number(count) > Number(before.statuses?.[status] || 0) &&
            statusMarks.includes(status)
          )
            add(
              "vfx-state",
              entry.point || center(),
              status === "点燃" ? colors["火"] : colors["水"],
              status + " " + count,
              900,
            );
        }
      }
    previous = new Map([...oldMap, ...now]);
  }
  function event(evt, state, slot, spectator) {
    if (!evt || !allowed()) return;
    const d = evt.data || {};
    switch (evt.type) {
      case "summon": {
        const p =
          point(atPosition(d.player, d.position?.col, d.position?.row)) ||
          anchor(d.card);
        add("vfx-ring vfx-summon", p, colors[d.card?.category]);
        if (isLegendary(d.card)) legendary(d.card);
        break;
      }
      case "equip":
        placeInSlot(d, "equipment", slot, spectator);
        break;
      case "learn_skill":
        placeInSlot(d, "skills", slot, spectator);
        break;
      case "counter_revealed":
        pulse(d.card, "arcane", d.card?.name);
        break;
      case "spell_cast":
      case "spell_hit": {
        const skill = d.skill;
        if (!skill || d.is_sorcery || skill.is_sorcery) break;
        const vfx = root.ArcaneSpellVFX;
        const scene = spellScene();
        const element = skill.category;
        if (evt.type === "spell_cast") {
          const attacker = d.attacker ?? d.cast_player;
          if (skill.number === dawnNumber) {
            vfx.dawnCast(scene, visibleBoardBounds());
          } else if (skill.number === mindSeaNumber) {
            vfx.mindSeaCast(scene, visibleBoardBounds());
          } else if (skill.number === primalFlameNumber) {
            const source = cardPoint(skill) || cardPoint(playerBoard(state, attacker, slot, spectator)?.hero);
            vfx.primalCast(scene, visibleBoardBounds(), source, skill.attack);
          } else {
            const source = cardPoint(skill) || cardPoint(playerBoard(state, attacker, slot, spectator)?.hero);
            const target = targetPoint(d.target, attacker, state, slot, spectator);
            if (target) vfx.cast(scene, source, target, element, kinds[element] || "arcane");
          }
        } else {
          const targets = hitPoints(d, state, slot, spectator);
          if (skill.number === dawnNumber) {
            scene.layer?.querySelector(".vfx-dawn-cast")?.classList.add("vfx-dawn-out");
            vfx.dawnHit(scene, visibleBoardBounds(), targets);
          } else if (skill.number === mindSeaNumber) {
            scene.layer?.querySelector(".vfx-mind-sea-cast")?.classList.add("vfx-cast-out");
            vfx.mindSeaHit(scene, targets);
          } else if (skill.number === primalFlameNumber) {
            scene.layer?.querySelector(".vfx-primal-cast")?.classList.add("vfx-cast-out");
            vfx.primalHit(scene, targets, skill.attack);
          } else {
            vfx.hit(scene, targets, element, kinds[element] || "arcane");
          }
        }
        break;
      }
      case "unit_attack":
        trail(anchor(d.attacker), anchor(d.target), d.attacker?.category);
        break;
      case "consume": {
        const card = previous.get(d.instance_id)?.card || {
          instance_id: d.instance_id,
        };
        const own = spectator ? d.player === 0 : d.player === slot;
        const pool = document.querySelector(
          own
            ? ".player-panel.is-active .elem-grid"
            : ".player-panel.is-opponent .elem-grid",
        );
        trail(
          anchor(card),
          point(pool),
          Object.keys(d.gained || d.elements || {})[0] || "无",
        );
        pulse(card, "arcane", "消耗");
        break;
      }
      case "defense_attempt":
        if (Number(d.overexerted) > 0)
          add(
            "vfx-state",
            center(),
            colors["水"],
            "透支 ×" + d.overexerted,
            850,
          );
        break;
      case "defense_success": {
        fadeLegendaryCasts();
        const spell = state?.pending_spell;
        const defended = targetPoint(spell?.target, spell?.attacker_id ?? spell?.attacker, state, slot, spectator);
        add("vfx-shield", defended || center(), colors["水"], "防御", 850);
        break;
      }
      case "spell_cancelled":
      case "spell_miss":
        fadeLegendaryCasts();
        break;
      case "damage_prevented":
        pulse(d.target, "water", "阻止伤害");
        break;
      case "unit_destroyed": {
        const p = anchor(d.card);
        add("vfx-departure", p, colors[d.card?.category], d.card?.name, 800);
        break;
      }
      case "unit_returned":
        pulse(d.card, "air", "返回手牌");
        break;
      case "spell_reaction":
        pulse(d.card, "arcane", isLegendary(d.card) ? "" : d.card?.name);
        break;
      case "turn_start":
        add(
          "vfx-turn",
          center(),
          colors["光"],
          "第 " + d.turn_number + " 回合",
          1000,
        );
        break;
      case "effect_trigger":
        if (d.effect === "gain_shield")
          pulse(d.source, "water", "护盾 +" + d.amount);
        if (d.effect === "mind_sea_maze_reform")
          root.ArcaneSpellVFX.mindSeaReform(spellScene(), anchor(d.source), d.area);
        break;
      case "primal_divine_flame_growth":
        root.ArcaneSpellVFX.primalGrowth(spellScene(), anchor(d.source), cardPoint({ instance_id: d.exiled }));
        break;
    }
  }
  function clearTransients() {
    for (const t of timers) clearTimeout(t);
    timers.clear();
    root.ArcaneSpellVFX?.clear();
    layer()?.replaceChildren();
    document
      .querySelectorAll(".card-tapped")
      .forEach((n) => n.classList.remove("card-tapped"));
  }
  function clear() {
    redMoonActive = false;
    clearTransients();
    syncMoonScene();
  }
  function hasFinishingImpact() {
    return allowed() && !reduced() &&
      !!layer()?.querySelector(".vfx-spell-hit, .vfx-dawn-hit, .vfx-departure");
  }
  root.ArcaneEffects = { event, snapshot, clear, statusMarks, hasFinishingImpact };
  root.addEventListener("arcane-preferences", () => {
    clearTransients();
    syncMoonScene();
  });
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) clearTransients();
    syncMoonScene();
  });
})(window);
