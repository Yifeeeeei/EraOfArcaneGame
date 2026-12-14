/* Only an authoritative server response can advance a journey.
   Fork previews and the loadout editor use a separate, disposable draft. */
(function () {
  "use strict";
  const { createApp, ref, shallowRef, computed, onMounted, onUnmounted, nextTick } = Vue;
  const A = ArcaneAdventure, UI = ArcaneUI, L = ArcaneLoadout;
  const journeyId = A.id, river = journeyId === "river";
  const groups = ArcaneDecks.groups;
  const numbers = ["零", "一", "二", "三", "四", "五", "六"];
  const routePaths = points => points.flatMap(([from, a]) =>
    points.filter(([, b]) => b.step === a.step + 1).map(([to, b]) => {
      const midY = (a.y + b.y) / 2;
      return { from, to, d: `M${a.x} ${a.y} C${a.x} ${midY} ${b.x} ${midY} ${b.x} ${b.y}` };
    }),
  );
  const backdrop = scene => `url("/assets/adventure/${scene}.webp")`;
  const relicScene = id => river ? id : "";
  // The API returns maps keyed by id. The path and reward tiers set their reading order.
  function ordered(groups, entries) {
    return Object.fromEntries(groups.flat().map(id => [id, entries[id]]));
  }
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
      const library = shallowRef([]), journey = shallowRef({});
      const nodes = shallowRef({}), packs = shallowRef({}), relics = shallowRef({});
      const paths = computed(() => routePaths(Object.entries(nodes.value)));
      const endings = computed(() => journey.value.endings);
      const packArt = id => river ? ArcaneRiver.packArt[id] : packs.value[id].art;
      const relicArt = id => river ? ArcaneRiver.relicArt[id] : relics.value[id].art;
      const error = ref(""), difficulty = ref("normal"), title = ref(null);
      const phase = computed(() => journeyId ? s.value?.stage || "intro" : "library");
      const ended = computed(() => ["failed", "won"].includes(phase.value));
      const book = computed(() => s.value?.book || {});
      const hard = computed(() => phase.value === "intro"
        ? book.value.wins > 0 && difficulty.value === "ember"
        : !!s.value?.hard);
      const mapOpen = computed(() => ["map", "battle"].includes(phase.value));
      const spot = ref("");
      const current = computed(() => nodes.value[spot.value]);
      const enemyLoad = node => (node.load || 4) + (hard.value ? node.emberLoad || 0 : 0);
      const hazard = node => `敌方第 ${node.from} 回合起，每 ${node.every} 回合触发一次。${node.hazardText}`;
      const choices = computed(() => phase.value === "battle" ? [s.value.node] : s.value?.choices || []);
      const last = computed(() => s.value?.last);
      const lamp = computed(() => ({
        lit: journey.value.token + " · 可重试一次",
        spent: journey.value.token + "已用尽",
        aid: river ? "断桥留灯 · 骑士援护" : journey.value.aidTitle,
      })[s.value?.lamp]);
      const ending = computed(() => {
        if (s.value?.lamp === "aid") return last.value?.aided ? "aid" : "unused";
        return s.value?.lamp === "lit" ? "safe" : "spent";
      });
      const scene = computed(() => {
        const { cover, map } = journey.value;
        if (phase.value === "intro") return cover;
        if (phase.value === "light") return river ? "bridge" : nodes.value[s.value.node].scene || cover;
        if (phase.value === "won") return river ? "dawn" : endings.value[ending.value].scene || cover;
        return map;
      });
      const scenery = computed(() => scene.value && {
        "--river": backdrop(journey.value.map), "--view": backdrop(scene.value),
      });
      const portraitView = computed(() => !river && !!scene.value && journey.value.cover === scene.value);
      const nodeStatus = id => {
        if (id === spot.value) return "chosen";
        if (choices.value.includes(id)) return "available";
        if (s.value.route.includes(id)) return "passed";
        return nodes.value[id].step <= s.value.route.length ? "skipped" : "future";
      };
      const stepName = id => "第" + numbers[nodes.value[id].step] + "战";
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
        if (nodes.value[id].step === 6) play("dark-cast", 0.44);
        panel("placeDetail");
      }
      function epilogue(id) {
        memory.value = endings.value[id];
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
        if (!journey.value.id) {
          journey.value = river ? { ...ArcaneRiver.journey, ...A.journey } : A.journey;
          document.title = journey.value.title + " · 奥术纪元";
          const route = ordered(A.journey.path, A.nodes);
          if (river) {
            for (const id in route) {
              route[id] = { ...ArcaneRiver.places[id], ...route[id], scene: id === "bridge" ? "shadow" : id };
            }
          }
          nodes.value = route;
          packs.value = ordered(A.journey.packGroups, A.packs);
          relics.value = ordered(A.journey.relicGroups, A.relics);
        }
        difficulty.value = snapshot?.hard ? "ember" : "normal";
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
          if (!journeyId) {
            library.value = await A.library();
            ready.value = true;
            return;
          }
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
      const deck = computed(() => phase.value === "intro"
        ? journey.value.starter && ArcaneDecks.parse(journey.value.starter)
        : s.value);
      const deckCode = computed(() => deck.value && ArcaneDecks.encode(deck.value));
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
      // Scale the authored desktop composition only when both axes have room.
      function fitViewport() {
        const scale = Math.max(1, Math.min(innerWidth / 1920, innerHeight / 990));
        document.getElementById("adventure").style.setProperty("--river-scale", scale);
      }
      onMounted(() => {
        fitViewport();
        window.addEventListener("resize", fitViewport);
        window.history.scrollRestoration = "manual";
        load();
        window.addEventListener("pageshow", event => {
          if (event.persisted) load();
        });
      });
      onUnmounted(() => window.removeEventListener("resize", fitViewport));
      // Camp edits remain reversible until the entire draft is saved.
      const team = shallowRef(null), history = ref([]), incoming = ref(""), zone = ref("main");
      const editable = computed(() => phase.value === "map");
      const swapped = computed(() => team.value && s.value
        ? L.difference(s.value.bag || [], team.value.bag) : []);
      const added = computed(() => team.value && s.value
        ? L.difference(team.value.bag, s.value.bag || []) : []);
      const bagFilter = ref("all");
      const sortedBag = computed(() => {
        if (!team.value) return [];
        const recent = packs.value[s.value?.packs?.at(-1)]?.cards || [];
        return groups(team.value.bag)
          .filter(row => bagFilter.value === "all" || bagFilter.value === L.zone(cards.value[row.number]))
          .sort((a, b) => Number(recent.includes(b.number)) - Number(recent.includes(a.number)));
      });
      function filterBag(kind) {
        bagFilter.value = kind;
        if (kind !== "all") setZone(kind);
      }
      function openCamp() {
        team.value = L.draft(deck.value);
        bagFilter.value = "all";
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
      const unavailable = add => L.unavailable(team.value, cards.value, add);
      const swapError = remove => L.problem(team.value, cards.value, incoming.value, remove);
      function select(id) {
        if (!editable.value || unavailable(id)) return;
        setZone(L.zone(cards.value[id]));
        if (incoming.value === id) return clearChoice();
        incoming.value = id;
        if (matchMedia("(max-width: 780px)").matches) {
          nextTick(() => document.getElementById("roster").scrollIntoView({ block: "start" }));
        }
      }
      function clearChoice() {
        const id = incoming.value;
        incoming.value = "";
        if (matchMedia("(max-width: 780px)").matches) {
          nextTick(() => {
            const button = document.querySelector('[data-adventure-in="' + id + '"]');
            const target = button?.closest(".deck-line") || document.querySelector("#camp .saddle");
            target?.scrollIntoView({ block: button ? "center" : "start" });
          });
        }
      }
      function swap(remove) {
        const next = L.swap(team.value, cards.value, incoming.value, remove);
        if (!next) return;
        history.value.push(team.value);
        team.value = next;
        clearChoice();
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
      const packList = (pack, zone) => groups(pack.cards.filter(id => L.zone(cards.value[id]) === zone));
      function cardLine(num) {
        const card = cards.value[num];
        const cost = UI.cost(card.elements_cost);
        return card.type === "技能" ? "学习 " + cost + " · 使用 " + UI.cost(card.elements_expense)
                                    : card.type + " · " + cost;
      }
      const extra = computed(() => last.value && s.value?.node === spot.value ? ({
        draw: "上场平局 · 可再次挑战",
        interrupted: "战斗中断 · 已回到战前",
        loss: river ? "灯焰照亮了来路。" : "已使用" + journey.value.token + "，可重新整备。",
      })[last.value.result] : "");
      return {
        s, phase, ready, busy, error, difficulty, hard, title, ended, last, lamp, ending, book, numbers, choices,
        journeyId, journey, library, river, scenery, portraitView, relicScene, hazard,
        nodes, packs, relics, endings, paths, packArt, relicArt, cards, spot,
        current, enemyLoad, mapOpen, nodeStatus, nodeLabel, stepName, goTo, chart, extra, aid, chooseLight,
        inspected, inspect, preview, offer, shownPack, shownRelic, rewardPacks, claim, groups, quantity,
        load, act, panel, dismiss, consequence, confirm, openSave, restore, restoreCode, forget, secret,
        reveal, copyText, copy, deck, deckCode, openArchive, archiveTab, ink, known, lineup, packList,
        detail, memory, epilogue, claiming, added, bagFilter, filterBag, cardLine,
        team, history, editable, swapped, zone, incoming, unavailable, clearChoice, sortedBag, openCamp, closeCamp,
        setZone, select, swapError, swap, undo, equip, cost: UI.cost, elementIcon: UI.elementIcon,
        crest: UI.crest, description, image: UI.image, imageError: UI.imageError,
      };
    },
  }).mount("#campaign");
})();
