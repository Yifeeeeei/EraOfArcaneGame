/* Decorative event consumer. Never dispatches, queues or delays game actions. */
(function (root) {
  "use strict";
  const colors = {
    火: "#ee9857",
    水: "#8fcbd7",
    气: "#b4e0c4",
    地: "#b7a072",
    光: "#e9d59a",
    暗: "#ed9495",
    无: "#cfb6ef",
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
  const starfallNumber = "3311102";
  const bloodSandNumber = "3411102";
  const bloodSandMark = "蔽天阵 血沙标记物";
  const legendaryCombat = {
    "3011101": "oneness", "3111101": "inferno", "3511101": "skyward",
    "3511102": "lastStand", "3611102": "erebos",
  };
  const legendaryWeather = { "3211102": "snowfield", "3411101": "time" };
  const attackCasts = [".vfx-trail", ...["dawn", "mind-sea", "primal", "blood-sand", "river",
    ...Object.values(legendaryCombat)].map(kind => ".vfx-" + kind + "-cast")].join(", ");
  const weatherClasses = { snowfield: "snowfield-table", time: "time-cycle-table" };
  const markElements = { 点燃: "火", 冻结: "水", 隐蔽: "暗", 石化: "地", 护盾: "光" };
  const statusMarks = Object.freeze(Object.keys(markElements));
  // These short-lived overlays are outside Vue. Only update their text when
  // the language changes, keeping the animation's original timing and target.
  const liveText = new Map();
  function renderText(node, render) {
    render();
    liveText.set(node, render);
  }
  root.ArcaneI18n?.subscribe(() => {
    for (const render of liveText.values()) render();
  });
  function tr(source, args) {
    if (root.ArcaneI18n) return root.ArcaneI18n.message(source, args);
    return args ? source.replace(/\{(\w+)\}/g, (_, key) => args[key]) : source;
  }
  function faceName(card) {
    if (!card || card.hidden || card.is_hidden || card.is_set_counter || !card.name) return "";
    const {name, number} = card;
    return () => {
      const i18n = root.ArcaneI18n;
      if (!i18n) return name;
      return number ? i18n.field({number, name}) : i18n.cardReference(name);
    };
  }
  const timers = new Set();
  const copyPrelude = new Map();
  const arrivals = [];
  let previous = new Map();
  let redMoonActive = false;
  let activeWeather = new Set();
  let waitingCast = null;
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
    if (r.bottom <= 0 || r.right <= 0 || r.left >= root.innerWidth || r.top >= root.innerHeight) return null;
    // A scrolled-out team slot has a valid rectangle above or below the
    // visible lane. A fixed overlay there would light up a different card.
    for (const selector of [".team-slot-list", ".team-racks"]) {
      const lane = node.closest(selector);
      if (!lane || lane === node) continue;
      const box = lane.getBoundingClientRect();
      const y = r.top + r.height / 2;
      if (y < box.top || y > box.bottom) return null;
    }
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
  function visibleBoardBounds(owner) {
    const grids = Array.from(document.querySelectorAll(".battlefield-center .board-grid, .team-unit-grid"))
      .filter((node) => owner == null || node.querySelector(`.unit-cell[data-owner-id="${Number(owner)}"]`))
      .map((node) => node.getBoundingClientRect())
      .filter((rect) => rect.width && rect.height);
    if (owner != null && !grids.length) return null;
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
    const minimum = owner == null ? 180 : 1;
    return width >= minimum && height >= minimum ? { left, top, width, height } : owner == null ? stage : null;
  }
  function cardPoint(card) {
    if (!card) return null;
    const node = byID(card.instance_id);
    if (node) return point(node);
    const old = previous.get(card.instance_id);
    if (old) return old.point;
    return card.position
      ? point(atPosition(card.owner ?? card.owner_id, card.position.col, card.position.row))
      : null;
  }
  function anchor(card) {
    return cardPoint(card) || center();
  }
  function add(className, p, color, text, ms = 850) {
    if (!p || !allowed()) return;
    const parent = layer();
    if (!parent) return;
    const stage = parent.getBoundingClientRect();
    const overlays = parent.querySelectorAll(".arcane-vfx");
    if (overlays.length >= 24) {
      liveText.delete(overlays[0]);
      overlays[0].remove();
    }
    const n = document.createElement("div");
    const still = reduced();
    n.className = "arcane-vfx " + className + (still ? " vfx-static" : "");
    n.setAttribute("aria-hidden", "true");
    n.style.left = p.x - stage.left + "px";
    n.style.top = p.y - stage.top + "px";
    n.style.setProperty("--fx", color || colors["无"]);
    if (text) renderText(n, () => {
      n.textContent = typeof text === "function" ? text() : tr(text);
    });
    parent.append(n);
    later(() => {
      liveText.delete(n);
      n.remove();
    }, still ? 450 : ms);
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
  function placeInSlot(data, zone, slot, spectator, afterSync = false) {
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
    const rack = lane.closest(".team-rack");
    if (rack && !afterSync && !position) {
      // Team slots are hidden until Vue commits the equipment/skill snapshot.
      later(() => placeInSlot(data, zone, slot, spectator, true), 85);
      return;
    }
    if (position && (!rack || !data.card?.instance_id || destination.dataset.instanceId === data.card.instance_id)) {
      edgeGlint(position, color);
    } else if (identified) {
      const heading = point(rack?.querySelector(".slot-label") || lane.querySelector(".slot-heading")) ||
        (rack ? teamTab(owner) : null);
      const label = zone === "skills" ? "技能" : "装备";
      if (heading) add("vfx-slot-notice", heading, color, `${label} ${index + 1}`, 900);
    }
  }
  function edgeGlint(position, color) {
    const marker = add("vfx-slot-placement", position, color, null, 800);
    if (marker) {
      marker.style.width = position.width + "px";
      marker.style.height = position.height + "px";
    }
  }
  function spellScene() {
    return {
      layer: layer(),
      reduced: reduced(),
      low: root.ArcaneUI?.preferences().effects === "low",
    };
  }
  function fadeCasts() {
    for (const canvas of layer()?.querySelectorAll(attackCasts) || []) {
      if (canvas.classList.contains("vfx-cast-out")) continue;
      canvas.classList.add("vfx-cast-out");
      canvas.addEventListener("animationend", () => canvas.remove(), { once: true });
    }
  }
  function retryCast(play) {
    // Mobile switches boards on the state sync following a spell declaration.
    // A fast defense or counter must not be followed by a stale effect.
    waitingCast = play;
    later(() => {
      if (waitingCast !== play) return;
      waitingCast = null;
      if (allowed()) play();
    }, 95);
  }
  function showBloodSandField(owner, defending = false) {
    const play = () => {
      const bounds = visibleBoardBounds(owner);
      if (bounds && allowed()) root.ArcaneSpellVFX.bloodSandField(spellScene(), bounds, defending);
      return !!bounds;
    };
    // On mobile the 2v2 target board may only become visible after the defense state arrives.
    if (!play() && !defending) retryCast(() => {
      if (document.querySelector(`.unit-cell.pending-spell-affected[data-owner-id="${Number(owner)}"]`)) play();
    });
  }
  function consume(d, state, slot, spectator) {
    const source = cardPoint({ instance_id: d.instance_id });
    if (!source) return;
    // "elements" is the entire pool. Only the positive payment deltas
    // belong in this animation, including strict arcane loads.
    const gained = { ...d.gained };
    if (d.strict_arcane_gained > 0) gained.无 = (gained.无 || 0) + d.strict_arcane_gained;
    const entries = Object.entries(gained).filter(([, n]) => n > 0);
    const side = d.player === (spectator ? 0 : slot) ? "is-active" : "is-opponent";
    const pool = state?.mode === "2v2"
      ? document.querySelector(`.team-board[data-seat="${Number(d.player)}"] .team-elements`)
      : document.querySelector(`.player-panel.${side} .elem-grid`);
    const gains = [];
    for (const [element, amount] of entries) {
      const icon = element === "无" ? "none" : kinds[element];
      const to = point(pool?.querySelector(`img[src$="/${icon}.png"]`)) || point(pool);
      if (to) gains.push({ element, amount, to });
    }
    if (gains.length) root.ArcaneSpellVFX.collect(spellScene(), source, gains);
    const color = colors[entries[0]?.[0]] || colors.无;
    const label = () => entries.map(([key, amount]) =>
      tr("+{amount}{element}", {amount, element:tr(key === "无" ? "奥术" : key)})).join(" ");
    add("vfx-label vfx-consume", source, color, entries.length ? label : "消耗", 770);
  }
  function playerBoard(state, player, slot, spectator) {
    if (state?.mode === "2v2") return state.players?.find(board => board.player_id === Number(player));
    return (spectator ? player === 0 : player === slot) ? state?.you : state?.opponent;
  }
  function teamTab(owner) {
    return point(document.querySelector(`.team-board-tabs button[data-owner-id="${Number(owner)}"]`));
  }
  function shieldFeedback(state, slot, spectator, owner, mode, amount, target) {
    const hero = playerBoard(state, owner, slot, spectator)?.hero;
    const p = cardPoint(hero) || cardPoint(target);
    const anchor = p || teamTab(owner);
    if (!anchor || !(amount > 0)) return;
    if (p) root.ArcaneSpellVFX.shield(spellScene(), p, mode);
    const label = { gain:"护盾 +{amount}", block:"护盾 −{amount}", break:"破盾 −{amount}" }[mode];
    const lift = p ? Math.min(68, Math.max(37, anchor.height * 0.67)) : 29;
    const y = p && anchor.y > lift + 20 ? anchor.y - lift : anchor.y + lift;
    add("vfx-shield vfx-shield-" + mode, {x:anchor.x, y}, colors.水, () => tr(label, {amount}), 980);
  }
  function declaredTarget(data) {
    const target = data?.target;
    if (target?.type !== "unit" || target.owner_id != null) return target;
    // Older friendly-target declarations can omit the seat. The resolved
    // scope already identifies the board even if the origin cell is empty.
    const owner = data.target_player ?? data.affected_positions?.[0]?.owner_id;
    return owner == null ? target : { ...target, owner_id: owner };
  }
  function spellTargetOwner(target, attacker, state, slot, spectator) {
    const caster = playerBoard(state, attacker, slot, spectator);
    const enemy = state?.mode === "2v2"
      ? state.players?.find(board => board.team !== caster?.team && !board.defeated)?.player_id
      : 1 - Number(attacker);
    return target?.owner_id ?? (target?.type === "hero" ? attacker : enemy);
  }
  function targetPoint(target, attacker, state, slot, spectator) {
    if (!target || target.type === "none") return null;
    const owner = spellTargetOwner(target, attacker, state, slot, spectator);
    if (target.type === "hero") {
      return cardPoint(playerBoard(state, owner, slot, spectator)?.hero);
    }
    const pos = target.type === "unit" ? target.position : target.area_origin;
    if (pos) return point(atPosition(owner, pos.col, pos.row));
    return cardPoint(target);
  }
  function impactPoints(data, state, slot, spectator) {
    const origin = targetPoint(declaredTarget(data), data.attacker ?? data.cast_player, state, slot, spectator);
    if (!Array.isArray(data.affected_positions)) {
      return { origin, targets: origin ? [origin] : [] };
    }
    const seen = new Set();
    const targets = data.affected_positions.flatMap(({ owner_id, col, row }) => {
      const key = [owner_id, col, row].join(":");
      if (seen.has(key)) return [];
      seen.add(key);
      const p = point(atPosition(owner_id, col, row));
      return p ? [p] : [];
    });
    // A square is enumerated from its corner, which need not be the
    // selected cell. Keep an empty origin out of the actual hit list.
    if (origin && targets.length > 1) {
      const distance = p => Math.hypot((p.x - origin.x) / origin.width, (p.y - origin.y) / origin.height);
      targets.sort((a, b) => distance(a) - distance(b));
    }
    return { origin, targets };
  }
  function playCast(d, state, slot, spectator) {
    const attacker = d.attacker ?? d.cast_player;
    const play = () => {
      const target = targetPoint(declaredTarget(d), attacker, state, slot, spectator);
      if (!target) return false;
      if (d.skill.number === "adventure-blade") {
        root.ArcaneSpellVFX.riverBlade(spellScene(), target, "cast", d.power);
        return true;
      }
      const source = cardPoint(d.skill) || cardPoint(playerBoard(state, attacker, slot, spectator)?.hero) ||
        (state?.mode === "2v2" ? teamTab(attacker) : null);
      const element = d.skill.category;
      if (source) root.ArcaneSpellVFX.cast(spellScene(), source, target, element, kinds[element] || "arcane");
      return true;
    };
    if (!play() && state?.mode === "2v2") retryCast(play);
  }
  function playLegendaryCombat(kind, cast, d, state, slot, spectator) {
    const vfx = root.ArcaneSpellVFX;
    if (!cast) {
      const { origin, targets } = impactPoints(d, state, slot, spectator);
      vfx.legendaryImpact(spellScene(), kind, targets, { origin });
      return;
    }
    const attacker = d.attacker ?? d.cast_player;
    const owner = spellTargetOwner(declaredTarget(d), attacker, state, slot, spectator);
    const play = () => {
      const target = targetPoint(declaredTarget(d), attacker, state, slot, spectator);
      if (kind === "erebos") {
        if (!target) return false;
        vfx.clawDrop(spellScene(), target);
      } else if (kind === "skyward" || kind === "lastStand") {
        const { targets } = impactPoints(d, state, slot, spectator);
        if (!targets.length) return false;
        vfx.areaCast(spellScene(), kind, targets, target);
      } else {
        const bounds = visibleBoardBounds(owner);
        if (!bounds) return false;
        vfx.legendaryField(spellScene(), kind, bounds, { power: d.power });
      }
      return true;
    };
    if (!play() && state?.mode === "2v2") retryCast(play);
  }

  function playClawContributions(sources, includeMain) {
    for (const source of sources || []) {
      if (source.card_number !== "3611102" || (!includeMain && source.is_main)) continue;
      const location = cardPoint({ instance_id: source.instance_id });
      if (location) root.ArcaneSpellVFX.legendaryImpact(spellScene(), "erebosUse", [location]);
    }
  }

  function playLegendaryResult(d, state, slot, spectator) {
    const vfx = root.ArcaneSpellVFX;
    const scene = spellScene();
    const locate = (id) => cardPoint({ instance_id: id });
    const source = locate(d.source_id);
    switch (d.scene) {
      case "oneness_count":
        if (source) vfx.arcaneCount(scene, source, d.count);
        break;
      case "inferno_burn":
        // When a defense lets ignition through, show the shield first.
        if (d.defended && !scene.reduced) {
          later(() => {
            if (allowed()) vfx.legendaryImpact(spellScene(), "burn", d.target_ids.map(locate).filter(Boolean), d);
          }, 245);
        } else vfx.legendaryImpact(scene, "burn", d.target_ids.map(locate).filter(Boolean), d);
        break;
      case "snowfield_freeze": {
        const target = locate(d.target_id);
        if (target) vfx.legendaryImpact(scene, "freeze", [target]);
        break;
      }
      case "snowfield_dragon": {
        const target = point(atPosition(d.player, d.position.col, d.position.row));
        if (target) vfx.frostDragon(scene, target);
        break;
      }
      case "learned_spell_copy":
        vfx.skyCopy(scene, locate(d.donor_id), source);
        if (source && !scene.reduced) {
          const cue = performance.now() + 265;
          copyPrelude.set(d.source_id, cue);
          later(() => { if (copyPrelude.get(d.source_id) === cue) copyPrelude.delete(d.source_id); }, 750);
        }
        break;
      case "skyward_hand": {
        const self = !spectator && d.player === slot;
        const board = visibleBoardBounds(d.player);
        const target = (self && point(document.getElementById("hand"))) ||
          cardPoint(playerBoard(state, d.player, slot, spectator)?.hero) ||
          (board && { x: board.left + board.width / 2, y: board.top + board.height * 0.42 });
        if (target) vfx.skywardHand(scene, target, d.discarded, d.drawn);
        break;
      }
      case "erebos_weaken":
        vfx.legendaryImpact(scene, "weaken", d.target_ids.map(locate).filter(Boolean));
        break;
    }
  }
  function isLegendary(card) {
    return String(card?.tag || "").split(/[-,，、\s]+/).includes("传奇");
  }
  function legendary(card) {
    if (!card || card.hidden || card.is_hidden || card.is_set_counter || !isLegendary(card) || !card.name) return;
    arrivals.push(card);
    showNextArrival();
  }
  function showNextArrival() {
    const parent = layer();
    if (!parent || !allowed() || parent.querySelector(".legendary-arrival")) return;
    const card = arrivals.shift();
    if (!card) return;
    const banner = document.createElement("div");
    const staticMotion = reduced();
    banner.className =
      "legendary-arrival" + (staticMotion ? " legend-static" : "");
    banner.hidden = true;
    banner.setAttribute("role", "status");
    const halo = document.createElement("div");
    halo.className = "legendary-halo";
    halo.innerHTML = ArcaneUI.crest;
    halo.setAttribute("aria-hidden", "true");
    const label = document.createElement("span");
    label.className = "legendary-kicker";
    label.textContent = "LEGEND AWAKENS";
    const img = document.createElement("img");
    img.className = "legendary-art";
    img.alt = "";
    const artwork = ArcaneUI.artwork(card);
    img.onerror = ArcaneUI.imageError;
    const name = document.createElement("strong");
    const title = faceName(card);
    const skip = document.createElement("button");
    skip.className = "mini-btn";
    renderText(banner, () => {
      name.textContent = title ? title() : "";
      skip.textContent = tr("跳过");
      skip.setAttribute("aria-label", tr("跳过登场特效"));
    });
    function dismiss() {
      if (!banner.isConnected) return;
      liveText.delete(banner);
      banner.remove();
      showNextArrival();
    }
    skip.onclick = dismiss;
    banner.append(halo, label, img, name, skip);
    parent.append(banner);
    function show() {
      if (!banner.isConnected || !banner.hidden) return;
      banner.hidden = false;
      later(dismiss, staticMotion ? 1200 : 1600);
    }
    img.addEventListener("load", () => {
      const ratio = Math.max(3 / 4, Math.min(3 / 2, img.naturalWidth / img.naturalHeight));
      img.style.setProperty("--arrival-art-width", img.naturalWidth + "px");
      img.style.setProperty("--arrival-art-ratio", ratio);
      const focus = img.getAttribute("src").includes("/drawings/") &&
        root.ArcaneArtworkFocusIndex?.[card.number];
      if (focus) {
        img.style.objectPosition = ArcaneUI.artFocusPosition(focus, img.naturalWidth, img.naturalHeight, ratio * 100, 100);
      }
      show();
    }, { once: true });
    img.src = artwork;
    // This banner lasts less than the normal card image timeout.
    later(() => {
      if (banner.isConnected && !img.complete && img.getAttribute("src") === artwork &&
          ArcaneUI.preferences().cardPreviews)
        ArcaneUI.imageError({ target: img });
    }, 650);
    later(show, 950);
  }
  function cardsIn(state, slot, spectator) {
    const result = new Map();
    const boards = state?.mode === "2v2" ? (state.players || []).map(p => [p.player_id, p]) :
      [[spectator ? 0 : slot, state?.you], [spectator ? 1 : 1 - slot, state?.opponent]];
    for (const [owner, p] of boards) {
      if (!p) continue;
      const push = (card, pos, host) => {
        if (!card || card.is_hidden || card.hidden || !card.instance_id) return;
        // The Vue patch, mobile board switch and slot scrolling can all happen
        // after snapshot(). Resolve coordinates only when an effect uses them.
        const entry = {
          card, owner,
          get point() {
            return point(byID(card.instance_id)) || host?.point ||
              (pos ? point(atPosition(owner, pos.col, pos.row)) : null);
          },
        };
        result.set(card.instance_id, entry);
        for (const bound of card.bound_skills || []) push(bound, null, entry);
      };
      for (let c = 0; c < 3; c++)
        for (let r = 0; r < 3; r++) {
          push(p.units?.[c]?.[r], { col: c, row: r });
          push(p.terrain?.[c]?.[r], { col: c, row: r });
        }
      for (const card of [...(p.skills || []), ...(p.equipment || [])])
        push(card);
    }
    return result;
  }
  function moonActive(state, field) {
    if (state?.phase === "game_over") return false;
    if (typeof state?.red_moon_active === "boolean") return state.red_moon_active;
    return [...field.values()].some(({ card }) =>
      card.number === "3611101" && Number(card.statuses?.["异能持续"]) > 0 &&
      !(Number(card.statuses?.["石化"]) > 0)
    );
  }
  function weatherIn(state, field) {
    const result = new Set();
    if (state?.phase === "game_over") return result;
    for (const { card } of field.values()) {
      if (legendaryWeather[card.number] && Number(card.statuses?.["异能持续"]) > 0 &&
          !(Number(card.statuses?.["石化"]) > 0)) result.add(legendaryWeather[card.number]);
    }
    return result;
  }
  function syncPersistentScenes() {
    document.documentElement.classList.toggle("red-moon-table", redMoonActive && allowed());
    if (!redMoonActive) layer()?.querySelector(".vfx-red-moon")?.remove();
    for (const [kind, theme] of Object.entries(weatherClasses)) {
      document.documentElement.classList.toggle(theme, activeWeather.has(kind) && allowed());
    }
  }
  function showLegendarySkillChanges(entry, before) {
    const { card } = entry;
    if (card.number === starfallNumber) {
      const difference = (card.under_cards?.length || 0) - (before.under_cards?.length || 0);
      if (difference) root.ArcaneSpellVFX.starfallLeaf(spellScene(), entry.point || center(), difference > 0 ? "store" : "recycle");
    } else if (card.number === bloodSandNumber) {
      const gained = (card.statuses?.[bloodSandMark] || 0) - (before.statuses?.[bloodSandMark] || 0);
      if (gained > 0) root.ArcaneSpellVFX.bloodSandCharge(spellScene(), entry.point || center(), gained);
    }
  }
  function snapshot(next, old, slot, spectator) {
    const now = cardsIn(next, slot, spectator),
      oldMap = cardsIn(old, slot, spectator);
    redMoonActive = moonActive(next, now);
    activeWeather = weatherIn(next, now);
    syncPersistentScenes();
    if (old && allowed()) {
      const priorWeather = weatherIn(old, oldMap);
      for (const kind of Object.keys(weatherClasses)) {
        if (priorWeather.has(kind) !== activeWeather.has(kind)) {
          root.ArcaneSpellVFX.legendaryField(spellScene(), kind, visibleBoardBounds(), { retiring: !activeWeather.has(kind) });
        }
      }
    }
    if (redMoonActive && old && !moonActive(old, oldMap) && allowed()) {
      add("vfx-red-moon", center(), "#d18077", null, 1380);
    }
    if (old && next.revision !== old.revision && allowed()) {
      // Shield gain events are private and may omit the source. The public
      // board delta gives all clients the correct recipient, exactly once.
      const owners = next.mode === "2v2" ? (next.players || []).map(p => p.player_id) : [0, 1];
      for (const owner of owners) {
        const before = playerBoard(old, owner, slot, spectator);
        const after = playerBoard(next, owner, slot, spectator);
        if (before && after?.shield > (before.shield || 0)) {
          shieldFeedback(next, slot, spectator, owner, "gain", after.shield - (before.shield || 0));
        }
      }
      for (const [id, entry] of now) {
        const before = oldMap.get(id)?.card,
          card = entry.card;
        if (!before) continue;
        showLegendarySkillChanges(entry, before);
        const delta = Number(card.current_life) - Number(before.current_life);
        if (delta && Number.isFinite(delta)) {
          const target = entry.point;
          if (target && delta > 0) root.ArcaneSpellVFX.restoreLife(spellScene(), target);
          add(
            "vfx-number " + (delta < 0 ? "vfx-loss" : "vfx-gain"),
            target,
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
        const gained = statusMarks.filter(mark =>
          Number(card.statuses?.[mark]) > Number(before.statuses?.[mark] || 0));
        if (gained.length) {
          const p = entry.point;
          const values = gained.map(mark => [mark, card.statuses[mark]]);
          const text = () => values.map(([mark, amount]) => tr(mark) + " " + amount).join(" · ");
          if (p && delta) p.y += Math.min(32, p.height * 0.39);
          add("vfx-state", p, colors[markElements[gained[0]]], text, 900);
        }
      }
    }
    previous = new Map([...oldMap, ...now]);
  }
  function event(evt, state, slot, spectator) {
    if (!evt || !allowed()) return;
    const d = evt.data || {};
    switch (evt.type) {
      case "adventure":
        if (d.kind === "drum" || d.kind === "moon") {
          const hero = playerBoard(state, 0, slot, spectator)?.hero;
          const drum = d.kind === "drum";
          if (hero) {
            root.ArcaneSpellVFX.summon(spellScene(), cardPoint(hero), drum ? "火" : "暗");
            pulse(hero, drum ? "fire" : "dark", drum ? "擂鼓" : "借月");
          }
        } else if (d.kind === "aid") {
          const cell = byID(state?.adventure?.target_id) || atPosition(0, 1, 1);
          root.ArcaneSpellVFX.riverBlade(spellScene(), point(cell), "aid", d.power);
        }
        break;
      case "summon": {
        const p = point(atPosition(d.player, d.position?.col, d.position?.row)) || cardPoint(d.card);
        root.ArcaneSpellVFX.summon(spellScene(), p, d.card?.category);
        legendary(d.card);
        break;
      }
      case "equip":
        placeInSlot(d, "equipment", slot, spectator);
        legendary(d.card);
        break;
      case "learn_skill":
        placeInSlot(d, "skills", slot, spectator);
        break;
      case "ability_used": {
        const name = faceName(d.card);
        if (!name) break;
        const p = cardPoint(d.card);
        const color = colors[d.card.category] || "#e8c982";
        const label = d.ability === "ultimate" ? "绝技" : d.card.per_turn_label || "回合技";
        if (p) edgeGlint(p, color);
        add("vfx-label", p || center(), color, () => name() + " · " + tr(label), 900);
        break;
      }
      case "counter_revealed":
        pulse(d.card, "arcane", faceName(d.card));
        break;
      case "spell_cast":
      case "spell_hit": {
        waitingCast = null;
        const skill = d.skill;
        if (!skill) break;
        if (evt.type === "spell_hit") copyPrelude.delete(skill.instance_id);
        const prelude = copyPrelude.get(skill.instance_id);
        const delay = prelude - performance.now();
        if (delay > 0) {
          later(() => {
            if (copyPrelude.get(skill.instance_id) !== prelude) return;
            copyPrelude.delete(skill.instance_id);
            event(evt, state, slot, spectator);
          }, delay);
          break;
        }
        const vfx = root.ArcaneSpellVFX;
        const scene = spellScene();
        const attacker = d.attacker ?? d.cast_player;
        if (skill.number === starfallNumber && evt.type === "spell_cast") {
          vfx.starfallLeaf(scene, anchor(skill), "cast");
          break;
        }
        if (d.is_sorcery || skill.is_sorcery) break;
        const cast = evt.type === "spell_cast";
        const kind = legendaryCombat[skill.number];
        if (cast) playClawContributions(d.power_sources, false);
        else fadeCasts();
        if (kind) {
          playLegendaryCombat(kind, cast, d, state, slot, spectator);
          break;
        }
        const element = skill.category;
        if (cast) {
          if (skill.number === dawnNumber) {
            vfx.dawnCast(scene, visibleBoardBounds());
          } else if (skill.number === mindSeaNumber) {
            vfx.mindSeaCast(scene, visibleBoardBounds());
          } else if (skill.number === primalFlameNumber) {
            const source = cardPoint(skill) || cardPoint(playerBoard(state, attacker, slot, spectator)?.hero);
            vfx.primalCast(scene, visibleBoardBounds(), source, skill.attack);
          } else if (skill.number === bloodSandNumber) {
            const owner = spellTargetOwner(declaredTarget(d), attacker, state, slot, spectator);
            showBloodSandField(owner);
          } else {
            playCast(d, state, slot, spectator);
          }
        } else {
          const { origin, targets } = impactPoints(d, state, slot, spectator);
          if (skill.number === "adventure-blade") {
            vfx.riverBlade(scene, targets[0], "hit", skill.base_power);
          } else if (skill.number === dawnNumber) {
            vfx.dawnHit(scene, visibleBoardBounds(), targets);
          } else if (skill.number === mindSeaNumber) {
            vfx.mindSeaHit(scene, targets);
          } else if (skill.number === primalFlameNumber) {
            vfx.primalHit(scene, targets, skill.attack);
          } else if (skill.number === bloodSandNumber) {
            vfx.bloodSandHit(scene, targets);
          } else {
            vfx.hit(scene, targets, element, kinds[element] || "arcane", origin);
          }
        }
        break;
      }
      case "unit_attack":
        root.ArcaneSpellVFX.strike(spellScene(), cardPoint(d.attacker) || teamTab(d.attacker_player),
          cardPoint(d.target), d.attacker?.category);
        break;
      case "consume":
        consume(d, state, slot, spectator);
        break;
      case "defense_attempt":
        playClawContributions(d.power_sources, true);
        if (d.power_sources?.some((source) => source.is_main && source.card_number === bloodSandNumber)) {
          showBloodSandField(d.target_player ?? d.defender, true);
        }
        if (Number(d.overexerted) > 0)
          add(
            "vfx-state",
            center(),
            colors["水"],
            () => tr("透支 ×{count}", {count:d.overexerted}),
            850,
          );
        break;
      case "defense_success": {
        waitingCast = null;
        copyPrelude.clear();
        fadeCasts();
        const spell = d.target ? d : state?.pending_spell;
        const target = declaredTarget(spell);
        const attacker = spell?.attacker_id ?? spell?.attacker;
        // Defense resolves once, even on an empty cell. Never substitute
        // a neighbouring unit or the defending teammate's board.
        const defended = targetPoint(target, attacker, state, slot, spectator);
        if (defended) root.ArcaneSpellVFX.ward(spellScene(), [defended]);
        const owner = target?.owner_id ?? spell?.target_player ?? d.defender;
        const p = defended || (state?.mode === "2v2" && teamTab(owner)) || center();
        add("vfx-shield", { x: p.x, y: p.y + Math.min(37, (p.height || 70) * 0.39) }, colors["水"], "防御", 790);
        break;
      }
      case "spell_cancelled":
      case "spell_hit_cancelled":
      case "spell_miss":
        waitingCast = null;
        copyPrelude.clear();
        fadeCasts();
        break;
      case "shield_block": {
        shieldFeedback(state, slot, spectator, d.owner, d.broken ? "break" : "block", d.prevented, d.target);
        break;
      }
      case "damage_prevented":
        pulse(d.target, "water", "阻止伤害");
        break;
      case "unit_destroyed": {
        const p = cardPoint(d.card);
        root.ArcaneSpellVFX.departure(spellScene(), p, d.card?.category);
        if (p) p.y += Math.min(27, p.height * 0.34);
        add("vfx-departure", p, colors[d.card?.category], faceName(d.card), 800);
        break;
      }
      case "unit_returned":
        pulse(d.card, "air", "返回手牌");
        break;
      case "spell_reaction":
        pulse(d.card, "arcane", isLegendary(d.card) ? "" : faceName(d.card));
        break;
      case "turn_start":
        add(
          "vfx-turn",
          center(),
          colors["光"],
          () => tr("第 {turn} 回合", {turn:d.turn_number}),
          1000,
        );
        break;
      case "effect_trigger":
        if (d.effect === "mind_sea_maze_reform")
          root.ArcaneSpellVFX.mindSeaReform(spellScene(), anchor(d.source), d.area);
        break;
      case "primal_divine_flame_growth":
        root.ArcaneSpellVFX.primalGrowth(spellScene(), anchor(d.source), cardPoint({ instance_id: d.exiled }));
        break;
      case "legendary_vfx":
        playLegendaryResult(d, state, slot, spectator);
        break;
    }
  }
  function clearTransients() {
    for (const t of timers) clearTimeout(t);
    timers.clear();
    liveText.clear();
    waitingCast = null;
    copyPrelude.clear();
    arrivals.length = 0;
    root.ArcaneSpellVFX?.clear();
    layer()?.replaceChildren();
    document
      .querySelectorAll(".card-tapped")
      .forEach((n) => n.classList.remove("card-tapped"));
  }
  function clear() {
    previous.clear();
    redMoonActive = false;
    activeWeather.clear();
    clearTransients();
    syncPersistentScenes();
  }
  function hasFinishingImpact() {
    return allowed() && !reduced() &&
      !!layer()?.querySelector(".vfx-spell-hit, .vfx-dawn-hit, .vfx-legendary-hit, .vfx-strike, .vfx-departure");
  }
  root.ArcaneEffects = { event, snapshot, clear, statusMarks, hasFinishingImpact };
  root.addEventListener("arcane-preferences", (event) => {
    if (event.audioOnly) return;
    clearTransients();
    syncPersistentScenes();
  });
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) clearTransients();
    syncPersistentScenes();
  });
})(window);
