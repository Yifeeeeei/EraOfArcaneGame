(function () {
  "use strict";
  const byID = (id) => document.getElementById(id);
  const iconNames = { 火: "fire", 水: "water", 气: "air", 地: "earth", 光: "light", 暗: "dark", 无: "none" };
  const icon = (element) => "../../web/assets/elements/" + iconNames[element] + ".png";
  const spells = [
    { number: "3511010", name: "破晓", element: "光", description: "日轮升起 · 同属性单位落光", legendary: true },
    { number: "3611101", name: "红月", element: "暗", description: "月轮显现 · 持续映照战区", legendary: true },
    { number: "3211101", name: "心海迷离", element: "水", description: "水镜绽莲 · 晶瓣涟漪 · 使用后重构范围", legendary: true, followup: "仅变阵" },
    { number: "3111102", name: "原初神炎 洛普修斯", element: "火", description: "火线吸收 · 冠冕显形 · 神火迸发", legendary: true, followup: "仅祈咒" },
    { number: "3311102", name: "星落之银叶", element: "气", description: "银叶随星尘落入技能槽，回收时从原处升起", legendary: true, followup: "仅收存" },
    { number: "3411102", name: "蔽天阵 血沙", element: "地", description: "沙粒汇聚积威，赤褐法阵横扫所选战区", legendary: true, followup: "仅积威" },
    { number: "3011101", name: "绝对纯净 奥能一心", element: "无", description: "紫银术式逐层聚合，技能槽显示本次奥术增威", legendary: true, scene: "oneness", followup: "仅奥术增威" },
    { number: "3111101", name: "火炎炼狱", element: "火", description: "熔岩裂隙卷过战区，防御可留下余火", legendary: true, scene: "inferno", followup: "仅点燃" },
    { number: "3211102", name: "龙吟雪域", element: "水", description: "风雪覆盖战区，结算单体冻结，第五次可召唤冰龙", legendary: true, scene: "snowfield", weather: true, followup: "仅冻结", hitLabel: "仅召唤冰龙" },
    { number: "3311101", name: "苍穹幻韵", element: "气", description: "技能槽之间流动风纹，随后施放被复制的法术", legendary: true, scene: "phantasm", followup: "仅复制风纹" },
    { number: "3411101", name: "时岁轮转", element: "地", description: "玉色与古铜刻盘锁定，异能结束后向内收拢", legendary: true, scene: "time", weather: true, followup: "仅结束持续" },
    { number: "3511101", name: "神辉驭空", element: "光", description: "金色光绸沿前排或纵列落下，换手时光牌收拢再展开", legendary: true, scene: "skyward", followup: "仅替换手牌" },
    { number: "3511102", name: "绝境之光 孤星闪耀", element: "光", description: "一点孤星穿过实选溅射中心，光线沿十字形展开", legendary: true, scene: "lastStand" },
    { number: "3611102", name: "厄瑞波斯之爪", element: "暗", description: "炭红爪痕掠过落点；实际削弱的技能槽留下刻痕", legendary: true, scene: "erebos", followup: "仅虚弱" },
    { name: "火焰", element: "火", description: "火团迸裂，余烬四散" },
    { name: "水纹", element: "水", description: "水浪卷起，涟漪相叠" },
    { name: "大气", element: "气", description: "旋风掠过，气刃回旋" },
    { name: "地脉", element: "地", description: "岩石崩裂，碎屑飞溅" },
    { name: "光辉", element: "光", description: "金光与星芒" },
    { name: "暗影", element: "暗", description: "暗雾与涡流" },
    { name: "奥术", element: "无", description: "紫银色奥术印记" },
  ];
  const cards = [
    { number: "1121008", name: "炎狱使者", category: "火", owner_id: 1, col: 0, row: 0, life: 4 },
    { number: "1221006", name: "水栖狸猫", category: "水", owner_id: 1, col: 1, row: 0, life: 1 },
    { number: "1121005", name: "熔岩傀儡", category: "火", owner_id: 1, col: 2, row: 0, life: 2 },
    { number: "1611101", name: "红月魔巫 瑟薇安娜", category: "暗", owner_id: 1, col: 1, row: 2, life: 3 },
    { number: "1521011", name: "日轮法师", category: "光", owner_id: 0, col: 0, row: 0, life: 3 },
    { number: "1511002", name: "大法师 伦德萨尔", category: "光", owner_id: 0, col: 2, row: 0, life: 2 },
    { number: "4511003", name: "骑士团长 蕾曦娅", category: "光", owner_id: 0, col: 1, row: 1, life: 6 },
  ].map((card) => {
    const type = card.number[0] === "4" ? "人物" : "伙伴";
    const pack = card.number === "1611101" ? "王权纷争" : "基础包";
    return {
      ...card, type,
      output_path: `output/${pack}/${type}/${card.category}/${card.number}.jpg`,
      current_life: card.life,
      position: { col: card.col, row: card.row },
      instance_id: "preview-" + card.number,
    };
  });
  const quality = byID("play-quality");
  const part = byID("play-part");
  const group = byID("group-targets");
  const mazeArea = byID("maze-area");
  const skywardArea = byID("skyward-area");
  const followup = byID("followup-option");
  const status = byID("play-status");
  const stopButton = byID("stop");
  const loopButton = byID("loop");
  const effects = window.ArcaneEffects;
  const pool = byID("preview-pool");
  const graveyard = byID("preview-graveyard");
  const source = document.querySelector(".cast-source");
  const tribute = document.querySelector(".preview-tribute");
  const banks = byID("preview-slot-banks");
  const [, , , , sunwheel, archmage, hero] = cards;
  const slots = {
    equipment: { name: "雷之链", number: "2321101", category: "气", type: "道具" },
    legendaryEquipment: { name: "火龙之心", number: "2111001", category: "火", type: "道具", tag: "传奇-装备-神器",
      output_path: "output/基础包/道具/火/2111001.jpg" },
    learn: { name: "光铸飞弹", number: "3521103", category: "光", type: "技能" },
    counter: { name: "庇护符文", number: "2521002", category: "光", type: "道具" },
    reaction: { name: "风洞", number: "3321008", category: "气", type: "技能" },
  };
  const tones = { 点燃: "火", 冻结: "水", 隐蔽: "暗", 石化: "地", 护盾: "光" };
  const galleries = {
    spell: spells,
    action: [
      { name: "普通召唤", element: "光", description: "伙伴入场的符阵",
        run: ({ fire }) => fire("summon", { player: 0, card: sunwheel, position: sunwheel.position }) },
      { name: "传奇伙伴入场", element: "光", description: "完整原画与登场光环", length: 2700,
        run: ({ fire }) => fire("summon", { player: 0, card: { ...archmage, tag: "传奇-巫师" }, position: archmage.position }) },
      { name: "传奇伙伴复活", element: "暗", description: "从弃牌堆返回时仍播放完整原画", length: 2700,
        run: ({ fire }) => fire("summon", { player: 0, position: { col: 1, row: 0 }, card: {
          name: "蔷薇花园的血荆棘", number: "1611102", type: "伙伴", category: "暗", tag: "传奇-植物",
          output_path: "output/王权纷争/伙伴/暗/1611102.jpg",
        } }) },
      { name: "单位攻击", element: "光", description: "从攻击者指向目标", targeted: true,
        run: ({ fire, target }) => fire("unit_attack", { attacker: archmage, target, damage: 2 }) },
      { name: "消耗", element: "光", description: "流向元素池的负载", pool: true,
        run: ({ fire }) => fire("consume", { player: 0, instance_id: hero.instance_id, gained: { 光: 4 } }) },
      { name: "装备", element: "气", description: "装备落槽时的描边", slot: slots.equipment, placement: { zone: "equipment", index: 1 },
        run: ({ fire, card, slotIndex }) => fire("equip", { player: 0, card, slot: slotIndex }) },
      { name: "传奇道具入场", element: "火", description: "装备落槽，播放完整原画与登场光环", slot: slots.legendaryEquipment,
        placement: { zone: "equipment", index: 1 }, length: 2700,
        run: ({ fire, card, slotIndex }) => fire("equip", { player: 0, card, slot: slotIndex }) },
      { name: "学习技能", element: "光", description: "技能落槽时的描边", slot: slots.learn, placement: { zone: "skills", index: 0 },
        run: ({ fire, card, slotIndex }) => fire("learn_skill", { player: 0, card, slot: slotIndex }) },
      { name: "揭示反制", element: "光", description: "反制道具翻开时提示", slot: slots.counter,
        run: ({ fire, card }) => fire("counter_revealed", { player: 0, card }) },
      { name: "法术响应", element: "气", description: "响应卡上的法阵与提示", slot: slots.reaction,
        run: ({ fire, card }) => fire("spell_reaction", { player: 0, card }) },
    ],
    resolution: [
      { name: "防御成功", element: "水", description: "来袭目标前显现盾面", targeted: true,
        run: ({ fire }) => fire("defense_success", { defender: 1 }) },
      { name: "透支", element: "水", description: "防御透支数量",
        run: ({ fire }) => fire("defense_attempt", { defender: 1, overexerted: 2 }) },
      { name: "阻止伤害", element: "水", description: "目标周围出现水纹", targeted: true,
        run: ({ fire, target }) => fire("damage_prevented", { target }) },
      { name: "伤害", element: "火", description: "生命减少的浮动数值", targeted: true,
        run: ({ changeCard, target }) => changeCard(target, { current_life: target.life - 1 }) },
      { name: "回复", element: "光", description: "金叶与青光旋升 · 实际回复量",
        run: ({ changeCard }) => changeCard(hero, { current_life: hero.life }, { current_life: hero.life - 2 }) },
      { name: "获得护盾", element: "水", description: "晶片向内合拢 · 护盾增加 2",
        run: ({ state }) => effects.snapshot({ ...state, revision: 2, you: { ...state.you, shield: 2 } }, state, 0, false) },
      { name: "护盾吸收", element: "水", description: "盾面承受冲击 · 剩余 1 点",
        run: ({ fire }) => fire("shield_block", { owner:0, prevented:1, shield:1, broken:false, target:hero }) },
      { name: "护盾破裂", element: "水", description: "最后一层护盾破裂 · 晶片散落",
        run: ({ fire }) => fire("shield_block", { owner:0, prevented:2, shield:0, broken:true, target:hero }) },
      { name: "单位死亡", element: "暗", description: "退场时虚化淡出", targeted: true,
        run: ({ fire, target }) => fire("unit_destroyed", { card: target }) },
      { name: "返回手牌", element: "气", description: "回手时流过气旋", targeted: true,
        run: ({ fire, target }) => fire("unit_returned", { card: target }) },
      { name: "进入弃牌堆", element: "无", description: "牌堆边短暂显示卡面", graveyard: true, length: 1370,
        run: () => flashGraveyard(sunwheel) },
    ],
    status: [
      { name: "横置", element: "光", description: "翻转时的格子闪光",
        run: ({ changeCard }) => changeCard(sunwheel, { is_horizontal: true }) },
      ...effects.statusMarks.map((mark) => ({
        name: mark, element: tones[mark], description: "状态标记增加时的提示", targeted: true,
        run: ({ changeCard, target }) => changeCard(target, { statuses: { [mark]: 1 } }),
      })),
      { name: "回合开始", element: "光", description: "战区中线的回合提示",
        run: ({ fire }) => fire("turn_start", { turn_number: 4 }) },
    ],
  };
  const timers = new Set();
  const buttons = new Map();
  let clip = spells[0];
  let target = cards[0];
  let looping = false;
  let endWeather = null;
  const tiles = Array.from({ length: 9 }, (_, i) => ({
    owner_id: 1, col: i % 3, row: Math.floor(i / 3),
  }));

  // This page has its own review preferences, separate from match settings.
  window.ArcaneUI.preferences = () => ({
    effects: quality.value === "reduced" ? "normal" : quality.value,
    motion: quality.value === "reduced" ? "reduced" : "full",
  });
  window.ArcaneUI.crest = '<img class="brand-mark" src="../../web/assets/brand/arcane-emblem.png" alt="">';
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) quality.value = "reduced";
  function applyQuality() {
    document.documentElement.dataset.effects = window.ArcaneUI.preferences().effects;
    document.documentElement.classList.toggle("reduce-motion", quality.value === "reduced");
    loopButton.disabled = quality.value === "off";
  }
  applyQuality();

  // File previews use the neighbouring artwork checkout, without a CDN or server.
  const back = "../../web/images/card-back.svg";
  if (location.protocol === "file:") {
    const localImage = (path) => path ? "../../../ArcaneImages/" + path : back;
    window.ArcaneUI.image = (card) => localImage(card.output_path);
    window.ArcaneUI.artwork = (card) => localImage(window.ArcaneArtworkIndex[card.number] || card.output_path);
  }
  window.ArcaneUI.imageError = ({ target: image }) => {
    image.onerror = null;
    image.src = back;
  };

  function after(ms, task) {
    const timer = setTimeout(() => {
      timers.delete(timer);
      task();
    }, ms);
    timers.add(timer);
  }
  function setStatus(label, active = false) {
    status.textContent = label;
    status.dataset.active = active;
    stopButton.disabled = !active;
  }
  function clearTimers() {
    for (const timer of timers) clearTimeout(timer);
    timers.clear();
  }
  function stop() {
    clearTimers();
    endWeather = null;
    effects.clear();
    tribute.hidden = !primal() && clip.scene !== "phantasm";
    graveyard.querySelector(".graveyard-flash-card")?.remove();
    for (const card of cards) showLife(card, card.life);
    setStatus("待播放");
  }
  function spellParts() {
    return !clip.run && !moon();
  }
  function canChooseTarget() {
    return (spellParts() && clip.scene !== "time" && !silverleaf() && part.value !== "defend" &&
      (part.value !== "followup" || clip.scene === "snowfield")) || clip.targeted;
  }
  function positions(footprint = false) {
    if (clip.scene === "oneness" || clip.scene === "inferno") return footprint ? tiles : cards.filter((card) => card.owner_id === 1);
    if (clip.scene === "skyward" || clip.scene === "lastStand") {
      const fits = clip.scene === "lastStand"
        ? (card) => Math.abs(card.col - target.col) + Math.abs(card.row - target.row) <= 1
        : skywardArea.value === "front_row" ? (card) => card.row === 0 : (card) => card.col === target.col;
      return (footprint ? tiles : cards).filter((card) => card.owner_id === 1 && fits(card));
    }
    if (clip.scene) return [target];
    if (bloodSand()) return footprint ? tiles : cards.filter((card) => card.owner_id === 1);
    if (primal()) return [target];
    if (mindSea()) {
      const col = target.col;
      const row = target.row;
      const fits = {
        single: (card) => card.col === col && card.row === row,
        front_row: (card) => card.row === 0,
        column: (card) => card.col === col,
        square: (card) => card.col >= Math.min(col, 1) && card.col <= Math.min(col, 1) + 1 &&
          card.row >= Math.min(row, 1) && card.row <= Math.min(row, 1) + 1,
        splash_cross: (card) => Math.abs(card.col - col) + Math.abs(card.row - row) <= 1,
      };
      return (footprint ? tiles : cards).filter((card) => card.owner_id === 1 && fits[mazeArea.value](card));
    }
    if (!spellParts() || !group.checked) return [target];
    return cards.filter((card) => card.owner_id === 1 &&
      (clip.number === "3511010" ? card.category === target.category : card.row === target.row));
  }
  function updateTargets() {
    const choose = canChooseTarget();
    const frontOnly = (mindSea() && mazeArea.value === "front_row") ||
      (clip.scene === "skyward" && skywardArea.value === "front_row");
    if (frontOnly && target.row !== 0) target = cards.find(card => card.owner_id === 1 && card.row === 0 && card.col === target.col);
    const hits = choose ? positions(true) : [];
    for (const cell of byID("enemy-grid").children) {
      const col = Number(cell.dataset.col), row = Number(cell.dataset.row);
      const primary = target.col === col && target.row === row;
      if (hits.some(hit => hit.col === col && hit.row === row))
        cell.dataset.target = primary ? "primary" : "secondary";
      else delete cell.dataset.target;
      cell.disabled = !choose || (frontOnly && row !== 0) || (!cell.dataset.instanceId && clip.scene !== "lastStand");
      cell.setAttribute("aria-pressed", !cell.disabled && primary);
    }
    byID("target-hint").hidden = !choose;
    byID("target-hint").textContent = clip.scene === "lastStand" ? "可选空格为溅射中心" :
      frontOnly ? "点击前排单位切换落点" : "点击占用格切换目标";
    const landing = `${target.col + 1}列${target.row + 1}排`;
    const scope = hits.length === 9 ? "敌方全场" : `范围 ${hits.length} 格`;
    const result = part.value === "block" ? "仅落点防御" : `命中 ${positions().length} 个单位`;
    byID("target-summary").textContent = hits.length > 1 ? `${landing} · ${scope} · ${result}` :
      hits.length ? `目标 ${target.name} · ${landing}` :
      moon() || clip.weather ? "点「结束持续」查看退场" : "";
  }
  function moon() {
    return clip.number === "3611101";
  }
  function mindSea() {
    return clip.number === "3211101";
  }
  function primal() {
    return clip.number === "3111102";
  }
  function silverleaf() {
    return clip.number === "3311102";
  }
  function bloodSand() {
    return clip.number === "3411102";
  }
  function unitCell(card) {
    const cell = document.createElement(card.owner_id === 1 ? "button" : "div");
    cell.className = "unit-cell preview-unit";
    cell.id = card.instance_id;
    cell.dataset.instanceId = card.instance_id;
    cell.dataset.element = card.category;
    const image = new Image();
    image.className = "unit-art";
    image.alt = "";
    const focus = window.ArcaneArtworkFocusIndex?.[card.number];
    if (focus) {
      image.dataset.artwork = "true";
      [image.dataset.artFocusX, image.dataset.artFocusY] = focus;
      image.addEventListener("load", window.ArcaneUI.artworkLoaded);
    }
    image.onerror = window.ArcaneUI.imageError;
    image.src = window.ArcaneUI.artwork(card);
    const caption = document.createElement("div");
    caption.className = "unit-caption";
    const element = new Image(16, 16);
    element.className = "element";
    element.src = icon(card.category);
    element.alt = "";
    const name = document.createElement("b");
    name.textContent = card.name;
    const life = document.createElement("span");
    life.className = "preview-life";
    life.textContent = card.life;
    life.setAttribute("aria-label", card.life + " 生命");
    caption.append(element, name, life);
    cell.append(image, caption);
    if (card.owner_id === 1) {
      cell.type = "button";
      cell.addEventListener("click", () => {
        target = card;
        updateTargets();
        if (status.dataset.active === "true") play();
      });
    }
    return cell;
  }
  function showLife(card, amount) {
    const badge = byID(card.instance_id)?.querySelector(".preview-life");
    if (!badge) return;
    badge.textContent = amount;
    badge.setAttribute("aria-label", amount + " 生命");
  }
  function makeBoard(parent, owner, rows) {
    for (const row of rows) {
      for (let col = 0; col < 3; col++) {
        const card = cards.find((c) => c.owner_id === owner && c.row === row && c.col === col);
        const cell = card ? unitCell(card) : document.createElement(owner === 1 ? "button" : "div");
        if (!card && owner === 1) {
          cell.type = "button";
          cell.setAttribute("aria-label", `空格 ${col + 1},${row + 1}`);
          cell.addEventListener("click", () => {
            target = { owner_id: owner, col, row, name: "空格" };
            updateTargets();
            if (status.dataset.active === "true") play();
          });
        }
        cell.classList.add("unit-cell");
        cell.dataset.ownerId = owner;
        cell.dataset.col = col;
        cell.dataset.row = row;
        parent.append(cell);
      }
    }
  }
  function clipButton(item) {
    const button = document.createElement("button");
    button.className = "clip-choice";
    button.type = "button";
    const element = new Image(21, 21);
    element.src = icon(item.element);
    element.alt = "";
    const name = document.createElement("strong");
    name.textContent = item.name;
    const description = document.createElement("small");
    description.textContent = item.description;
    button.append(element, name, description);
    button.addEventListener("click", () => {
      if (matchMedia("(max-width: 840px)").matches) {
        document.querySelector(".preview-stage").scrollIntoView({ block: "nearest" });
      }
      select(item);
    });
    buttons.set(item, button);
    return button;
  }
  function select(item) {
    const wasPlaying = status.dataset.active === "true";
    stop();
    clip = item;
    if (!target.instance_id && clip.scene !== "lastStand") target = cards[0];
    if ((!clip.followup && part.value === "followup") ||
        (!bloodSand() && clip.scene !== "erebos" && part.value === "defend") ||
        ((silverleaf() || clip.weather) && part.value === "block") ||
        (clip.scene === "time" && part.value === "hit")) part.value = "full";
    followup.hidden = !clip.followup;
    followup.textContent = clip.followup || "后续效果";
    byID("hit-option").textContent = clip.hitLabel || (silverleaf() ? "仅回收" : "仅命中");
    byID("hit-option").hidden = clip.scene === "time";
    byID("block-option").hidden = silverleaf() || !!clip.weather;
    byID("sand-defense-option").hidden = !bloodSand() && clip.scene !== "erebos";
    byID("sand-defense-option").textContent = clip.scene === "erebos" ? "用爪强化防御" : "使用血沙阵防御";
    tribute.hidden = !primal() && clip.scene !== "phantasm";
    tribute.classList.toggle("preview-copy-source", clip.scene === "phantasm");
    tribute.querySelector("span").textContent = "火球术";
    byID("preview-spell-targets").hidden = clip.scene !== "erebos";
    for (const [option, button] of buttons) button.setAttribute("aria-pressed", option === clip);
    byID("clip-title").textContent = clip.name;
    byID("clip-description").textContent = clip.description;
    const sourceCard = clip.slot;
    byID("source-name").textContent = sourceCard?.name || clip.name;
    byID("clip-icon").src = icon(clip.element);
    byID("source-icon").src = icon(sourceCard?.category || clip.element);
    source.hidden = !!clip.placement || (!spellParts() && !moon() && !sourceCard);
    banks.hidden = !clip.placement;
    for (const slot of banks.querySelectorAll(".slot")) {
      slot.replaceChildren();
    }
    if (clip.placement) {
      const { zone, index } = clip.placement;
      const destination = banks.querySelector(`[data-slot-lane="my-${zone}"] [data-slot-index="${index}"]`);
      const image = new Image(18, 18);
      image.src = icon(clip.element);
      image.alt = sourceCard.name;
      destination.append(image);
    }
    pool.hidden = !clip.pool;
    graveyard.hidden = !clip.graveyard;
    byID("group-option").hidden = !spellParts() || mindSea() || primal() || silverleaf() || bloodSand() || !!clip.scene;
    byID("maze-area-option").hidden = !mindSea();
    byID("skyward-area-option").hidden = clip.scene !== "skyward";
    byID("part-option").hidden = !spellParts();
    stopButton.textContent = moon() || clip.weather ? "结束持续" : "停止";
    updateTargets();
    if (wasPlaying) play();
  }
  function selectGallery(name) {
    for (const button of document.querySelectorAll("[data-gallery]")) {
      button.setAttribute("aria-pressed", button.dataset.gallery === name);
    }
    for (const panel of document.querySelectorAll("[data-gallery-panel]")) {
      panel.hidden = panel.dataset.galleryPanel !== name;
    }
    if (!galleries[name].includes(clip)) select(galleries[name][0]);
  }
  function flashGraveyard(card) {
    const image = new Image();
    image.className = "graveyard-flash-card";
    image.alt = card.name;
    image.onerror = window.ArcaneUI.imageError;
    image.src = window.ArcaneUI.image(card);
    graveyard.prepend(image);
    after(1300, () => image.remove());
  }
  function makeSnapshot(revision, spellTarget, changed, changes, skill) {
    const players = [0, 1].map(() => ({
      units: Array.from({ length: 3 }, () => Array(3).fill(null)),
    }));
    for (const card of cards) {
      const view = card === changed ? { ...card, ...changes } : card;
      players[card.owner_id].units[card.col][card.row] = view;
      if (card.type === "人物") players[card.owner_id].hero = view;
    }
    if (skill) players[0].skills = [skill];
    return {
      revision, red_moon_active: false, you: players[0], opponent: players[1],
      pending_spell: { attacker: 0, target: spellTarget },
    };
  }
  function finish() {
    if (looping) {
      setStatus("循环间隔", true);
      after(400, () => {
        if (looping) play();
        else finish();
      });
    } else {
      stop();
      setStatus("播放完毕");
    }
  }
  function playLegendaryClip(stage, state, skill, spellTarget, fire) {
    const result = (scene, data) => fire("legendary_vfx", { scene, ...data });
    const cast = (form = skill) => {
      setStatus("施放", true);
      fire("spell_cast", { ...state.pending_spell, skill: form, power: 17 });
    };
    const hit = (form = skill) => {
      setStatus("命中", true);
      fire("spell_hit", { attacker: 0, skill: form, target: spellTarget, affected_positions: positions() });
    };
    const copy = () => result("learned_spell_copy", { source_id: skill.instance_id, donor_id: "preview-exile" });
    const freeze = () => result("snowfield_freeze", { target_id: target.instance_id });
    const summon = () => {
      const position = { col: 1, row: 0 };
      fire("summon", { player: 0, position, card: { number: "1201101", category: "水" } });
      result("snowfield_dragon", { player: 0, position });
    };
    const infernoBurn = (defended) => result("inferno_burn", {
      target_ids: positions().map(card => card.instance_id), amount: defended ? 1 : 2, defended,
    });
    const followups = {
      oneness: () => result("oneness_count", { source_id: skill.instance_id, count: 5 }),
      inferno: () => infernoBurn(false),
      snowfield: freeze,
      phantasm: copy,
      skyward: () => result("skyward_hand", { player: 1, discarded: 4, drawn: 6 }),
      erebos: () => result("erebos_weaken", { target_ids: ["preview-enemy-skill-1", "preview-enemy-skill-2"] }),
    };
    const followup = followups[clip.scene];
    if (clip.weather) {
      const active = makeSnapshot(2, spellTarget, null, null, { ...skill, statuses: { "异能持续": 1 } });
      if (stage === "hit" || (stage === "followup" && clip.scene === "snowfield")) {
        effects.snapshot(active, null, 0, false);
        setStatus(stage === "hit" ? "召唤凛冰之龙" : "目标冻结", true);
        if (stage === "hit") summon();
        else freeze();
        after(1710, finish);
        return;
      }
      setStatus("持续生效", true);
      effects.snapshot(active, stage === "followup" ? null : state, 0, false);
      endWeather = () => {
        clearTimers();
        endWeather = null;
        effects.snapshot({ ...state, revision: 3 }, active, 0, false);
        setStatus("持续结束", true);
        after(1010, finish);
      };
      if (stage === "followup") after(380, endWeather);
      else if (clip.scene === "snowfield" && stage === "full") {
        after(1280, () => {
          setStatus("法术命中后冻结", true);
          freeze();
        });
        after(2450, () => {
          setStatus("第五次触发后召唤", true);
          summon();
        });
        after(4100, () => setStatus("持续生效", true));
      }
      if (looping) after(clip.scene === "snowfield" && stage === "full" ? 4800 : 2400, endWeather);
      return;
    }
    if (stage === "followup") {
      setStatus(clip.followup, true);
      followup();
      after(1590, finish);
      return;
    }
    if (stage === "defend") {
      setStatus("强化防御", true);
      fire("defense_attempt", { defender: 0, power_sources: [{ card_number: skill.number, instance_id: skill.instance_id, is_main: false }] });
      after(950, followup);
      after(2150, finish);
      return;
    }
    const copied = clip.scene === "phantasm";
    const fireball = copied ? { ...skill, name: "火球术", number: "3121001", category: "火" } : skill;
    const castDelay = copied ? 570 : 0;
    if (stage === "hit") {
      hit(fireball);
      after(940, finish);
      return;
    }
    if (copied) {
      setStatus("复制火球术", true);
      copy();
    }
    after(castDelay, () => {
      cast(fireball);
      if (clip.scene === "oneness") followup();
    });
    if (stage === "cast") {
      after(castDelay + 1550, finish);
      return;
    }
    const resolve = castDelay + 960;
    if (stage === "block") {
      after(resolve, () => {
        setStatus("落点防御", true);
        if (clip.scene === "inferno") infernoBurn(true);
        fire("defense_success", { defender: 1 });
      });
    } else after(resolve, () => hit(fireball));
    if (followup && clip.scene !== "oneness" && !copied &&
        (stage !== "block" || clip.scene === "erebos")) {
      after(resolve + (clip.scene === "inferno" ? 340 : 815), followup);
      after(resolve + 2500, finish);
    } else after(resolve + 1400, finish);
  }

  function play() {
    stop();
    if (quality.value === "off") {
      setStatus("动效已关闭");
      return;
    }
    const stage = part.value;
    const skill = { instance_id: "preview-slot", name: clip.name, number: clip.number, category: clip.element, attack: primal() ? 3 : 1, is_sorcery: silverleaf() };
    const spellTarget = silverleaf() ? { type: "none" } : {
      type: "unit", owner_id: target.owner_id, position: { col: target.col, row: target.row },
    };
    const state = makeSnapshot(1, spellTarget);
    state.pending_spell.affected_positions = positions(true).map(({ owner_id, col, row }) => ({ owner_id, col, row }));
    const fire = (type, data) => {
      if (type === "defense_success") data = { ...data, attacker: 0, target_player: 1, target: spellTarget };
      effects.event({ type, data }, state, 0, false);
    };
    if (clip.scene) {
      playLegendaryClip(stage, state, skill, spellTarget, fire);
      return;
    }
    const changeCard = (changed, updates, original = {}) => {
      effects.snapshot(
        makeSnapshot(2, spellTarget, changed, updates),
        makeSnapshot(1, spellTarget, changed, original),
        0, false,
      );
      if (updates.current_life !== undefined) showLife(changed, updates.current_life);
    };
    const cast = () => {
      setStatus("施放", true);
      fire("spell_cast", { ...state.pending_spell, skill });
    };
    const reform = (area) => {
      setStatus("范围重构", true);
      fire("effect_trigger", { effect: "mind_sea_maze_reform", source: skill, area });
    };
    const growth = () => {
      setStatus("祈咒成长", true);
      fire("primal_divine_flame_growth", { player: 0, source: skill, exiled: "preview-exile" });
      after(390, () => { tribute.hidden = true; });
    };
    const skillChange = (oldFields, nextFields) => {
      effects.snapshot(
        makeSnapshot(2, spellTarget, null, null, { ...skill, ...nextFields }),
        makeSnapshot(1, spellTarget, null, null, { ...skill, ...oldFields }),
        0, false,
      );
    };
    const underCard = [cards[0]];
    const storeLeaf = () => {
      setStatus("收存弃牌", true);
      skillChange({}, { under_cards: underCard });
    };
    const recycleLeaf = () => {
      setStatus("回收并抽牌", true);
      skillChange({ under_cards: underCard }, {});
    };
    const chargeSand = () => {
      setStatus("积威", true);
      skillChange({}, { statuses: { "蔽天阵 血沙标记物": 3 } });
    };
    const hit = () => {
      if (stage === "block") {
        setStatus("落点防御", true);
        fire("defense_success", { defender: 1 });
      } else {
        setStatus("命中", true);
        const affected = positions().map(({ owner_id, col, row }) => ({ owner_id, col, row }));
        fire("spell_hit", { attacker: 0, skill, target: spellTarget, affected_positions: affected });
      }
    };

    if (moon()) {
      const active = { ...state, revision: 2, red_moon_active: true };
      setStatus("持续生效", true);
      effects.snapshot(active, state, 0, false);
      if (looping) after(3200, () => {
        if (!looping) return;
        effects.snapshot({ ...state, revision: 3 }, active, 0, false);
        finish();
      });
    } else if (clip.run) {
      setStatus("播放中", true);
      const card = { instance_id: "preview-slot", owner: 0, ...clip.slot };
      clip.run({ fire, changeCard, state, target, card, slotIndex: clip.placement?.index });
      after(clip.length || 1120, finish);
    } else if (stage === "followup") {
      if (mindSea()) reform(mazeArea.value === "single" ? "front_row" : mazeArea.value);
      else if (silverleaf()) storeLeaf();
      else if (bloodSand()) chargeSand();
      else growth();
      after(1200, finish);
    } else if (stage === "defend") {
      setStatus("布阵防御", true);
      fire("defense_attempt", { defender: 0, target_player: 0, power_sources: [{ card_number: skill.number, is_main: true }] });
      after(950, finish);
    } else if (stage === "hit") {
      if (silverleaf()) recycleLeaf();
      else hit();
      after(880, finish);
    } else {
      let prelude = 0;
      if (stage === "full" && (primal() || silverleaf() || bloodSand())) {
        prelude = primal() ? 1160 : 860;
        if (primal()) growth();
        else if (silverleaf()) storeLeaf();
        else chargeSand();
        after(prelude, cast);
      } else cast();
      const castLength = prelude + (clip.legendary ? 1130 : 448);
      if (stage === "cast") {
        after(clip.legendary ? 1350 : 560, finish);
      } else {
        after(castLength, silverleaf() ? recycleLeaf : hit);
        if (mindSea()) {
          const next = mazeArea.options[(mazeArea.selectedIndex % 4) + 1].value;
          after(castLength + 790, () => reform(next));
          after(castLength + 1780, finish);
        } else after(castLength + 890, finish);
      }
    }
  }

  makeBoard(byID("enemy-grid"), 1, [2, 1, 0]);
  makeBoard(byID("own-grid"), 0, [0, 1, 2]);
  for (const [category, items] of Object.entries(galleries)) {
    for (const item of items) {
      const list = category === "spell" ? item.legendary ? "legendary-list" : "element-list" : category + "-list";
      byID(list).append(clipButton(item));
    }
  }
  for (const button of document.querySelectorAll("[data-gallery]")) {
    button.addEventListener("click", () => selectGallery(button.dataset.gallery));
  }
  byID("play").addEventListener("click", play);
  loopButton.addEventListener("click", () => {
    looping = !looping;
    loopButton.setAttribute("aria-pressed", looping);
    if (looping && (moon() || status.dataset.active !== "true")) play();
  });
  stopButton.addEventListener("click", () => {
    looping = false;
    loopButton.setAttribute("aria-pressed", false);
    if (endWeather) {
      endWeather();
      return;
    }
    const endedMoon = moon() && status.dataset.active === "true";
    stop();
    if (endedMoon) setStatus("持续结束");
  });
  for (const control of [part, quality, group, mazeArea, skywardArea]) {
    control.addEventListener("change", () => {
      applyQuality();
      if (control === quality && quality.value === "off") {
        looping = false;
        loopButton.setAttribute("aria-pressed", false);
      }
      updateTargets();
      if (status.dataset.active === "true" || control === quality) play();
    });
  }
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) return;
    looping = false;
    loopButton.setAttribute("aria-pressed", false);
    if (moon() && status.dataset.active === "true") clearTimers();
    else stop();
  });
  select(clip);
})();
