/* Only an authoritative server response can advance a journey.
   Fork previews and the loadout editor use a separate, disposable draft. */
(function () {
  "use strict";
  const { createApp, ref, shallowRef, computed, onMounted, nextTick } = Vue;
  const A = ArcaneAdventure, UI = ArcaneUI, L = ArcaneLoadout;
  const { places, endings, vows, company, pairings, packArt, relicArt, prologue, encounter } = ArcaneRiver;
  const groups = ArcaneDecks.groups;
  const numbers = ["零", "一", "二", "三", "四", "五", "六"];
  const paths = Object.entries(places).flatMap(([from, a]) =>
    Object.entries(places).filter(([, b]) => b.step === a.step + 1).map(([to, b]) => {
      const midY = (a.y + b.y) / 2;
      return { from, to, d: `M${a.x} ${a.y} C${a.x} ${midY} ${b.x} ${midY} ${b.x} ${b.y}` };
    }),
  );
  const sceneArt = Object.fromEntries(Object.keys(places).map(id => [id, id === "bridge" ? "shadow" : id]));
  const description = text => String(text || "").replace(/\\(火|水|气|地|光|暗|无|血|攻|威|持)/g, "$1");
  const play = (id, volume = 0.68) => window.ArcaneAudio?.play(id, { volume });
  function signal() {
    play("river-knock", 0.8);
  }
  const cards = shallowRef({});
  const Illustration = {
    props: ["number", "scene"],
    setup() {
      const missing = ref("");
      return { cards, missing, art: UI.artAttrs, imageError: UI.imageError };
    },
    template: `<span class="illustration" aria-hidden="true">
      <img v-if="scene && scene!==missing" :src="'assets/adventure/' + scene + '.webp'" @error="missing=scene" alt="">
      <img v-else-if="cards[number]" :key="number" v-bind="art(cards[number])" alt="" @error="imageError">
    </span>`,
  };

  createApp({
    components: { Illustration, KeywordNotes: ArcaneCardKeywords.component },
    setup() {
      const s = shallowRef(null), ready = ref(false), busy = ref(false);
      const nodes = shallowRef({}), packs = shallowRef({}), relics = shallowRef({});
      const error = ref(""), hard = ref(false), title = ref(null);
      const phase = computed(() => s.value?.stage || "intro");
      const ended = computed(() => ["failed", "won"].includes(phase.value));
      const book = computed(() => s.value?.book || {});
      const mapOpen = computed(() => ["map", "battle"].includes(phase.value));
      const spot = ref("shoal"), place = computed(() => encounter(spot.value, s.value));
      const current = computed(() => nodes.value[spot.value]);
      const choices = computed(() => phase.value === "battle" ? [s.value.node] : s.value?.choices || []);
      const last = computed(() => s.value?.last);
      const alternate = computed(() => choices.value.find(id => id !== spot.value));
      const oaths = shallowRef({}), oathID = ref("banner");
      function costLine(number) {
        const card = cards.value[number];
        const cost = UI.cost(card.elements_cost);
        return card.type === "技能" ? "学习 " + cost + " · 使用 " + UI.cost(card.elements_expense) : card.type + " · " + cost;
      }
      const oath = computed(() => oaths.value[oathID.value]);
      const rank = computed(() => s.value?.rank || 1);
      const sworn = computed(() => !!s.value?.oath);
      const lessons = computed(() => s.value ? A.lessons(s.value) : []);
      const lessonFor = id => packs.value[id].cards.find(num => cards.value[num].type === "技能");
      const matches = id => oath.value?.packs.includes(id);
      const battleNote = computed(() => {
        const battle = last.value;
        if (!battle) return "";
        const notes = [battle.turns + " 回合"];
        if (battle.life > 0) notes.push("余 " + battle.life + " 生命");
        if (sworn.value && battle.oath_uses != null) {
          notes.push(oath.value.name + (battle.oath_uses ? "触发 " + battle.oath_uses + " 次" : "未触发"));
        }
        if (battle.learned?.length) notes.push("研习了" + quantity(battle.learned));
        if (battle.aided) notes.push("艾尔文拦下了第 " + battle.aided + " 剑");
        return notes.join("　·　");
      });
      function chooseOath(id) {
        if (sworn.value || !editable.value) return;
        oathID.value = id;
        play("learn");
        dismiss("oaths");
      }
      function enter() {
        const entry = { node: spot.value };
        if (oath.value && !sworn.value) entry.oath = oathID.value;
        act("enter", entry);
      }
      const lamp = computed(() => ({
        lit: "引路灯 · 可重试一次", spent: "引路灯已熄灭", aid: "断桥留灯 · 骑士援护",
      })[s.value?.lamp]);
      const ending = computed(() => {
        if (s.value?.lamp === "aid") return last.value?.aided ? "aid" : "unused";
        return s.value?.lamp === "lit" ? "safe" : "spent";
      });
      const nodeStatus = id => {
        if (id === spot.value) return "chosen";
        if (choices.value.includes(id)) return "available";
        if (s.value.route.includes(id)) return "passed";
        return places[id].step <= s.value.route.length ? "skipped" : "future";
      };
      const stepName = id => "第" + numbers[places[id].step] + "战";
      function gift(id) {
        const relic = relics.value[nodes.value[id]?.gift];
        if (relic) return "誓约进阶 · 遗物含「" + relic.name + "」";
        if (id === "bridge") return s.value.lamp === "lit" ? "传奇卡包三选一 · 灯的去留" : "传奇卡包三选一";
        if (id === "altar") return "终章 · 晨光中的誓言";
        return "卡包三选一 · 两张主卡与一张技能";
      }
      function nodeLabel(id) {
        const status = { chosen: "当前", available: "可选", passed: "已通过", skipped: "已错过", future: "前方" };
        return [stepName(id), nodes.value[id].name, status[nodeStatus(id)]].join("，");
      }

      const inspected = ref(null), chart = ref(null), memory = ref(null);
      const recall = ref(false);
      const tacticalCards = computed(() => {
        if (!chart.value) return [];
        const info = places[chart.value];
        return s.value?.hard && nodes.value[chart.value].hardRule
          ? [...(info.hardCards || []), ...info.cards] : info.cards;
      });
      const offer = ref(""), consequence = ref(""), aid = ref(null), claiming = ref(false);
      const archiveTab = ref("journal");
      let fitAfterLight = "";
      const secret = ref(""), restoreCode = ref(""), reveal = ref(false), copyText = ref("");
      function dismiss(id) {
        document.getElementById(id)?.close();
      }
      function panel(id) {
        copyText.value = "";
        error.value = "";
        nextTick(() => {
          const el = document.getElementById(id);
          if (!el.open) el.showModal();
          el.scrollTop = 0;
          el.querySelector(".dialog-body")?.scrollTo(0, 0);
          if (id === "camp") {
            el.querySelector(".saddle")?.scrollTo(0, 0);
            el.querySelector("#roster")?.scrollTo(0, 0);
          }
        });
      }
      function inspect(id) {
        inspected.value = cards.value[id];
        panel("inspect");
      }
      function revealAdvice(event) {
        const block = event.currentTarget;
        if (block.open) block.scrollIntoView({ block: "nearest" });
      }
      function showRoute() {
        document.querySelector(".chart").scrollIntoView({ block: "center" });
      }
      function goTo(id) {
        play("draw", 0.4);
        if (choices.value.includes(id)) {
          spot.value = id;
          nextTick(() => {
            if (matchMedia("(max-width: 780px)").matches) {
              document.getElementById("encounter").scrollIntoView({ block: "start" });
            }
          });
        } else {
          detail(id, ink(id));
        }
      }
      function detail(id, journal = false) {
        recall.value = journal;
        chart.value = id;
        if (id === "altar") play("dark-cast", 0.44);
        panel("placeDetail");
      }
      function epilogue(id) {
        memory.value = endings[id];
        play("river-answer", 0.8);
        panel("epilogue");
      }
      const shownPack = computed(() => packs.value[offer.value]);
      const shownRelic = computed(() => relics.value[offer.value]);
      const rewardPacks = computed(() => !!packs.value[s.value?.offers?.[0]]);
      function preview(id, choose = false) {
        play("draw");
        offer.value = id;
        claiming.value = choose;
        panel("reward");
      }
      function openArchive() {
        archiveTab.value = "journal";
        panel("archive");
      }
      function openSave() {
        reveal.value = false;
        secret.value = A.code() || "";
        restoreCode.value = "";
        panel("save");
      }
      function confirm(id) {
        consequence.value = id;
        panel("confirm");
      }
      function apply(snapshot) {
        for (const el of document.querySelectorAll("dialog[open]")) el.close();
        inspected.value = chart.value = memory.value = team.value = null;
        history.value = [];
        fitAfterLight = "";
        s.value = snapshot;
        nodes.value = A.nodes;
        packs.value = A.packs;
        relics.value = A.relics;
        oaths.value = A.oaths;
        oathID.value = snapshot?.oath || "banner";
        hard.value = !!snapshot?.hard;
        ready.value = true;
        aid.value = null;
        offer.value = "";
        if (mapOpen.value) spot.value = choices.value[0];
        nextTick(() => {
          window.scrollTo(0, 0);
          title.value?.focus({ preventScroll: true });
        });
      }
      async function sync(fn, cue) {
        if (busy.value) return false;
        error.value = "";
        busy.value = true;
        try {
          const snapshot = await fn();
          if (snapshot !== undefined) apply(snapshot);
          if (phase.value === "light" || cue === "departure") signal();
          else if (cue) play(cue);
          return true;
        } catch (e) {
          if (e.state) apply(e.state);
          error.value = e.message || "无法同步冒险进度，请稍后重试";
          return false;
        } finally {
          busy.value = false;
        }
      }
      async function load() {
        await sync(async () => {
          const [catalog, current] = await Promise.all([UI.request("/api/cards"), A.load()]);
          cards.value = catalog;
          return current;
        });
      }
      async function restore() {
        await sync(async () => {
          if (!ready.value) cards.value = await UI.request("/api/cards");
          return A.restore(restoreCode.value.trim());
        }, "turn");
      }
      async function forget() {
        dismiss("confirm");
        dismiss("save");
        A.clear();
        s.value = null;
        ready.value = false;
        await load();
      }
      async function act(action, data = {}, cue) {
        return sync(() => A.act(s.value, action, data), cue);
      }
      // Picking a pack commits the reward. Applying its swaps only opens a draft.
      // At the bridge the lamp choice must precede all deck edits.
      async function claim(fit = false) {
        const id = offer.value;
        const picked = await act("pick", { id }, shownPack.value ? "shuffle" : "equip");
        if (!picked || !fit) return;
        if (phase.value === "light") fitAfterLight = id;
        else openCamp(id);
      }
      async function chooseLight() {
        if (aid.value === null) return;
        const pack = fitAfterLight;
        const chosen = await act("light", { aid: aid.value }, aid.value ? "river-answer" : "learn");
        if (chosen && pack) openCamp(pack);
      }
      async function equip() {
        const id = spot.value;
        const { main, skills } = team.value;
        if (await act("equip", { main, skills, order: lessonPreview.value }, "shuffle")) {
          if (choices.value.includes(id)) spot.value = id;
          UI.toast("已保存出战牌组与研习顺序");
        }
      }
      const deckCode = computed(() => s.value && ArcaneDecks.encode(s.value));
      async function copy(text, mode) {
        try {
          await navigator.clipboard.writeText(text);
          copyText.value = mode + "已复制";
        } catch {
          await nextTick();
          const input = document.getElementById(mode === "恢复码" ? "secret" : "deck-code");
          if (input) {
            input.focus();
            input.select();
          }
          copyText.value = "请手动复制选中的内容";
        }
      }
      onMounted(() => {
        window.history.scrollRestoration = "manual";
        load();
        window.addEventListener("pageshow", event => {
          if (event.persisted) load();
        });
      });
      // Camp edits remain reversible until the entire draft is saved.
      const team = shallowRef(null), history = ref([]), incoming = ref(""), zone = ref("main");
      // Keep temporarily unequipped skills in the draft's ordering. Bringing one
      // back restores its position. Only actually equipped skills go to the server.
      function draft() {
        const all = s.value.packs.map(lessonFor);
        return { ...L.draft(s.value), order: A.lessons({ ...s.value, skills: all }) };
      }
      const lessonPreview = computed(() => team.value
        ? team.value.order.filter(id => team.value.skills.includes(id)) : []);
      const inactive = computed(() => team.value
        ? team.value.order.filter(id => !team.value.skills.includes(id)) : []);
      const editable = computed(() => phase.value === "map");
      const swapped = computed(() => team.value && s.value
        ? L.difference(s.value.bag || [], team.value.bag) : []);
      const added = computed(() => team.value && s.value
        ? L.difference(team.value.bag, s.value.bag || []) : []);
      const orderChanged = computed(() => team.value && lessons.value.join() !== lessonPreview.value.join());
      const dirty = computed(() => swapped.value.length > 0 || orderChanged.value);
      function moveLesson(id, delta) {
        if (!editable.value || !team.value) return;
        const active = lessonPreview.value;
        const position = active.indexOf(id);
        const neighbor = active[position + delta];
        if (position === -1 || !neighbor) return;
        const order = [...team.value.order];
        const a = order.indexOf(id), b = order.indexOf(neighbor);
        [order[a], order[b]] = [order[b], order[a]];
        history.value.push(team.value);
        team.value = { ...team.value, order };
        play("draw", 0.4);
      }
      const suggestions = computed(() => {
        if (!team.value || !editable.value) return [];
        const ids = [...(s.value.packs || [])].reverse();
        const collected = ids.map(id => packs.value[id]);
        return ids.map(id => ({
          id, pairs: L.suggestions(team.value, cards.value, packs.value[id], collected),
        })).filter(({ pairs }) => pairs.length);
      });
      const sortedBag = computed(() => {
        if (!team.value) return [];
        const recent = packs.value[newest.value]?.cards || [];
        return groups(team.value.bag).sort((a, b) =>
          Number(recent.includes(b.number)) - Number(recent.includes(a.number)));
      });
      function openCamp(fit = "") {
        team.value = draft();
        history.value = [];
        incoming.value = "";
        zone.value = "main";
        const row = fit && suggestions.value.find(item => item.id === fit);
        if (row) {
          swap(row.pairs);
          zone.value = "skills";
        }
        panel("camp");
      }
      function closeCamp() {
        if (dirty.value) confirm("discard");
        else dismiss("camp");
      }
      function setZone(next) {
        if (incoming.value && L.zone(cards.value[incoming.value]) !== next) incoming.value = "";
        zone.value = next;
      }
      function select(id) {
        if (!editable.value) return inspect(id);
        setZone(L.zone(cards.value[id]));
        incoming.value = incoming.value === id ? "" : id;
        if (incoming.value && matchMedia("(max-width: 780px)").matches) {
          document.getElementById("roster").scrollIntoView({ block: "start" });
        }
      }
      function swapError(remove) {
        if (!incoming.value) return "";
        return L.problem(team.value, cards.value, incoming.value, remove);
      }
      function preferred(remove) {
        return suggestions.value.some(row =>
          row.pairs.some(pair => pair.add === incoming.value && pair.remove === remove));
      }
      function swap(pairs) {
        let next = team.value;
        for (const { add, remove } of pairs) {
          next = L.swap(next, cards.value, add, remove);
          if (!next) return;
        }
        history.value.push(team.value);
        team.value = { ...next, order: team.value.order };
        incoming.value = "";
        play("draw");
      }
      function undo(all) {
        team.value = all ? draft() : history.value.pop();
        if (all) history.value = [];
        incoming.value = "";
        play("discard");
      }
      const quantity = ids => groups(ids)
        .map(({ number, count }) => cards.value[number].name + (count > 1 ? " ×" + count : ""))
        .join("、");
      const lineup = computed(() => s.value?.route?.map(id => nodes.value[id].name).join(" · "));
      const ink = id => (book.value.visited || []).includes(id);
      const known = (list, id) => (book.value[list] || []).includes(id);
      const newest = computed(() => {
        const id = s.value?.packs?.at(-1);
        if (!s.value?.route.length || s.value.route.length % 2 === 0) return "";
        return id && s.value.bag?.some(card => packs.value[id].cards.includes(card)) ? id : "";
      });
      const extra = computed(() => editable.value && last.value?.node === spot.value ? ({
        draw: "上场平局，可重新整备。引路灯状态不变。",
        interrupted: "战斗中断，已回到战前。引路灯状态不变。",
        loss: "引路灯已熄灭。可重新整备后再战。",
      })[last.value.result] : "");
      return {
        s, phase, ready, busy, error, hard, title, ended, last, lamp, ending, book, numbers, choices,
        nodes, packs, relics, places, endings, paths, packArt, relicArt, sceneArt, cards, spot, place,
        current, mapOpen, nodeStatus, nodeLabel, stepName, gift, goTo, showRoute, revealAdvice, chart, extra, aid, chooseLight,
        inspected, inspect, preview, offer, shownPack, shownRelic, rewardPacks, claim, groups, quantity,
        load, act, panel, dismiss, consequence, confirm, openSave, restore, restoreCode, forget, secret,
        reveal, copyText, copy, deckCode, openArchive, archiveTab, ink, known, lineup, newest,
        detail, memory, epilogue, claiming, added, preferred, prologue, alternate, recall, tacticalCards, battleNote,
        costLine, oathID, oath, rank, oaths, sworn, vows, company, pairings, chooseOath, enter, lessons, lessonFor, lessonPreview, matches,
        moveLesson, inactive, dirty, orderChanged,
        team, history, editable, swapped, zone, incoming, suggestions, sortedBag, openCamp, closeCamp,
        setZone, select, swapError, swap, undo, equip, cost: UI.cost, elementIcon: UI.elementIcon,
        crest: UI.crest, description,
      };
    },
  }).mount("#campaign");
})();
