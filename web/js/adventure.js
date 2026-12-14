/* Only an authoritative server response can advance a journey.
   Fork previews and the loadout editor use a separate, disposable draft. */
(function () {
  "use strict";
  const { createApp, ref, shallowRef, computed, onMounted, nextTick } = Vue;
  const A = ArcaneAdventure, UI = ArcaneUI, L = ArcaneLoadout;
  const { places, endings, packArt, relicArt } = ArcaneRiver;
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
      const spot = ref("shoal"), place = computed(() => places[spot.value]);
      const current = computed(() => nodes.value[spot.value]);
      const choices = computed(() => phase.value === "battle" ? [s.value.node] : s.value?.choices || []);
      const last = computed(() => s.value?.last);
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
        if (relic) return "遗物三选一 · 必有「" + relic.name + "」";
        if (id === "bridge") return s.value.lamp === "lit" ? "传奇卡包三选一 · 灯的去留" : "传奇卡包三选一";
        if (id === "altar") return "终章 · 晨光中的誓言";
        return "卡包三选一 · 两张主卡与一张技能";
      }
      function nodeLabel(id) {
        const status = { chosen: "当前", available: "可选", passed: "已通过", skipped: "已错过", future: "前方" };
        return [stepName(id), nodes.value[id].name, status[nodeStatus(id)]].join("，");
      }

      const inspected = ref(null), chart = ref(null), memory = ref(null);
      const offer = ref(""), consequence = ref(""), aid = ref(null), claiming = ref(false);
      const archiveTab = ref("journal");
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
          detail(id);
        }
      }
      function detail(id) {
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
        s.value = snapshot;
        nodes.value = A.nodes;
        packs.value = A.packs;
        relics.value = A.relics;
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
      async function claim() {
        await act("pick", { id: offer.value }, shownPack.value ? "shuffle" : "equip");
      }
      function chooseLight() {
        if (aid.value === null) return;
        act("light", { aid: aid.value }, aid.value ? "river-answer" : "learn");
      }
      async function equip() {
        const id = spot.value;
        if (await act("equip", { main: team.value.main, skills: team.value.skills }, "shuffle")) {
          if (choices.value.includes(id)) spot.value = id;
          UI.toast("已保存出战牌组");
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
      const editable = computed(() => phase.value === "map");
      const swapped = computed(() => team.value && s.value
        ? L.difference(s.value.bag || [], team.value.bag) : []);
      const added = computed(() => team.value && s.value
        ? L.difference(team.value.bag, s.value.bag || []) : []);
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
      function openCamp() {
        team.value = L.draft(s.value);
        history.value = [];
        incoming.value = "";
        zone.value = "main";
        panel("camp");
      }
      function closeCamp() {
        if (swapped.value.length) confirm("discard");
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
        team.value = next;
        incoming.value = "";
        play("draw");
      }
      function undo(all) {
        team.value = all ? L.draft(s.value) : history.value.pop();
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
      const extra = computed(() => last.value && s.value?.node === spot.value ? ({
        draw: "上场平局。未消耗引路灯，整备后可以再战。",
        interrupted: "战斗中断，已回到战前。没有消耗引路灯。",
        loss: "灯焰替你点亮来路。再次出发前，可以重新整备。",
      })[last.value.result] : "");
      return {
        s, phase, ready, busy, error, hard, title, ended, last, lamp, ending, book, numbers, choices,
        nodes, packs, relics, places, endings, paths, packArt, relicArt, sceneArt, cards, spot, place,
        current, mapOpen, nodeStatus, nodeLabel, stepName, gift, goTo, chart, extra, aid, chooseLight,
        inspected, inspect, preview, offer, shownPack, shownRelic, rewardPacks, claim, groups, quantity,
        load, act, panel, dismiss, consequence, confirm, openSave, restore, restoreCode, forget, secret,
        reveal, copyText, copy, deckCode, openArchive, archiveTab, ink, known, lineup, newest,
        detail, memory, epilogue, claiming, added, preferred,
        team, history, editable, swapped, zone, incoming, suggestions, sortedBag, openCamp, closeCamp,
        setZone, select, swapError, swap, undo, equip, cost: UI.cost, elementIcon: UI.elementIcon,
        crest: UI.crest, description,
      };
    },
  }).mount("#campaign");
})();
