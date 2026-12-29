/* Only an authoritative server response can advance a journey.
   Fork previews and the loadout editor use a separate, disposable draft. */
(function () {
  "use strict";
  const { createApp, ref, shallowRef, computed, onMounted, onUnmounted, nextTick } = Vue;
  const A = ArcaneAdventure, UI = ArcaneUI, L = ArcaneLoadout;
  const I = ArcaneI18n, m = I.message;
  const journeyId = A.id, river = journeyId === "river";
  const groups = ArcaneDecks.groups;
  const backdrop = scene => `url("/assets/adventure/${scene}.webp")`;
  // The API returns maps keyed by id. The path and reward tiers set their reading order.
  function ordered(groups, entries) {
    return Object.fromEntries(groups.flat().map(id => [id, entries[id]]));
  }
  const description = text => String(text || "").replace(/\\(火|水|气|地|光|暗|无|血|攻|威|持)/g,
    (_, symbol) => I.english() ? " " + I.element(symbol) : symbol);
  function cost(resource) {
    if (!I.english()) return UI.cost(resource);
    return Object.entries(resource || {}).filter(([, n]) => n > 0)
      .map(([element, n]) => n + " " + I.element(element)).join(" ") || m("免费");
  }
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

  // Shared between the opening page and the hero reader. Only a confirmed
  // token exchange changes the cost shown on the current journey.
  const JourneyPower = {
    props: { power: Object, aided: Boolean },
    template: `<section class="travel-power" :aria-label="$t('adventure.powerName', '旅程能力 · {power}', {power:$m(power.name)})">
      <div class="power-head">
        <svg viewBox="0 0 40 40" width="34" height="34" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" stroke-linecap="round" aria-hidden="true">
          <g v-if="power.id==='drum'">
            <ellipse cx="20" cy="17" rx="15" ry="5.5"/>
            <path d="M5 17v13a15 5.5 0 0 0 30 0V17M6 20l6 14 8-11.5L28 34l6-14M4 3l13 12M36 3 23 15"/>
            <circle cx="17" cy="15" r="1.7"/><circle cx="23" cy="15" r="1.7"/>
          </g>
          <g v-else>
            <path d="M25 4a16 16 0 1 0 11 21A15 15 0 0 1 25 4Z"/>
            <path d="M28 8q0 8-6 8 6 0 6 7 0-7 6-7-6 0-6-8ZM11 15q-4 10 6 15"/>
          </g>
        </svg>
        <div><small>{{ $m('旅程能力') }}</small><h3>{{ $m(power.name) }}</h3></div>
        <slot></slot>
      </div>
      <div class="power-trade"><b>{{ $m(aided ? power.upgradedCost : power.cost) }}</b><i aria-hidden="true">→</i><strong>{{ $m(power.gain) }}</strong></div>
      <div class="power-rule">{{ $m('每个己方出牌阶段限一次。') }}{{ $m(power.rule) }}</div>
      <div v-if="aided" class="power-aid">{{ $m(power.upgrade) }}</div>
    </section>`,
  };

  createApp({
    components: { Illustration, JourneyPower, KeywordNotes: ArcaneCardKeywords.component },
    setup() {
      const s = shallowRef(null), ready = ref(false), busy = ref(false);
      const library = shallowRef([]), journey = shallowRef({});
      const points = shallowRef({}), packs = shallowRef({}), relics = shallowRef({});
      const variant = computed(() => (!s.value || s.value.stage === "intro" ? journey.value.variant : s.value.variant) || "");
      const classic = computed(() => !!journey.value.variant && !variant.value);
      const nodes = computed(() => {
        if (!classic.value) return points.value;
        // A journal in progress on the former map keeps its original six rows.
        return Object.fromEntries(Object.entries(points.value).map(([id,n]) => {
          const row = journey.value.path[n.step - 1];
          return [id, {...n, x:row.length === 1 ? 50 : row[0] === id ? 24 : 76, y:90 - (n.step-1)*16.2}];
        }));
      });
      const endings = computed(() => journey.value.endings);
      const rewardScene = id => packs.value[id] ? "pack-" + id : id;
      const packArt = id => packs.value[id].art;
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
      const enemyLoad = node => node.load || 4;
      const hazard = node => m("敌方第 {from} 回合起，每 {every} 回合触发一次。{rule}",
        {from:node.from, every:node.every, rule:m(node.hazardText)});
      const choices = computed(() => phase.value === "battle" ? [s.value.node] : s.value?.choices || []);
      const last = computed(() => s.value?.last);
      const lamp = computed(() => ({
        lit: m("{token} · 可重试一次", {token:m(journey.value.token)}),
        spent: m("{token}已用尽", {token:m(journey.value.token)}),
        aid: m(river ? "断桥留灯 · 骑士援护" : journey.value.aidTitle),
      })[s.value?.lamp]);
      const ending = computed(() => {
        if (s.value?.lamp === "aid") return last.value?.aided ? "aid" : "unused";
        return s.value?.lamp === "lit" ? "safe" : "spent";
      });
      const scene = computed(() => {
        const { cover, map } = journey.value;
        if (phase.value === "intro") return cover;
        if (phase.value === "light") return river ? "bridge" : cover;
        if (phase.value === "won") return river ? "dawn" : endings.value[ending.value].scene || cover;
        return map;
      });
      const scenery = computed(() => scene.value && {
        "--river": backdrop(journey.value.map), "--view": backdrop(scene.value),
      });
      const portraitView = computed(() => !river && !!scene.value && journey.value.cover === scene.value);
      const map = computed(() => ArcaneRouteChart(journey.value, nodes.value, {...s.value, variant:variant.value}, spot.value));
      const nodeStatus = id => map.value.status(id);
      const stepName = id => map.value.title(id);
      function giftLabel(id,i) {
        if (map.value.gifts(id).length === 2) return m(i ? "后攻可选" : "先攻可选");
        return m("可选遗物");
      }
      const routeHint = computed(() => {
        if (variant.value === "siege" && s.value.route.length < 3) return m("攻下四处城区中的两处，余下两处支援王座。");
        if (variant.value === "banquet" && !s.value.route.includes("m_grave")) return m("赴宴后可直达无名碑，也可绕行，以终战印记换取遗物。");
        return "";
      });
      function nodeLabel(id) {
        const status = { chosen: "当前", available: "可选", passed: "已通过", skipped: "已错过", future: "前方" };
        return [stepName(id), m(nodes.value[id].name), m(status[nodeStatus(id)])].join(I.english() ? ", " : "，");
      }

      Vue.watchEffect(() => {
        if (journey.value.title) document.title = m(journey.value.title) + " · " + m("奥术纪元");
      });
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
      const dealt = id => s.value?.rolls?.[id] || packs.value[id]?.cards.slice(0,6) || [];
      const shownPack = computed(() => packs.value[offer.value]);
      const packCards = computed(() => claiming.value ? dealt(offer.value) : shownPack.value?.cards || []);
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
          const route = ordered(A.journey.path, A.nodes);
          for (const id in route) {
            if (river) route[id] = { ...ArcaneRiver.places[id], ...route[id] };
            route[id].scene = UI.adventureScene(id);
          }
          points.value = route;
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
        const recent = dealt(s.value?.packs?.at(-1));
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
        .map(({ number, count }) => I.field(cards.value[number]) + (count > 1 ? " ×" + count : ""))
        .join(I.english() ? ", " : "、");
      const ink = id => (book.value.visited || []).includes(id);
      const known = (list, id) => (book.value[list] || []).includes(id);
      const packList = (key, zone) => groups(dealt(key).filter(id => L.zone(cards.value[id]) === zone));
      function cardLine(num) {
        const card = cards.value[num];
        const entry = cost(card.elements_cost);
        return card.type === "技能" ? m("学习 {learn} · 使用 {use}", {learn:entry, use:cost(card.elements_expense)})
                                    : m(card.type) + " · " + entry;
      }
      const extra = computed(() => phase.value === "map" && last.value && s.value?.node === spot.value ? ({
        draw: m("上场平局 · 可再次挑战"),
        loss: river ? m("灯焰照亮了来路。") : m("已使用{token}，可重新整备。", {token:m(journey.value.token)}),
      })[last.value.result] : "");
      return {
        s, phase, ready, busy, error, difficulty, hard, title, ended, last, lamp, ending, book, choices, variant, classic, map, routeHint, giftLabel,
        journeyId, journey, library, river, scenery, portraitView, rewardScene, hazard,
        nodes, packs, relics, endings, packCards, packArt, relicArt, cards, spot,
        current, enemyLoad, mapOpen, nodeStatus, nodeLabel, stepName, goTo, chart, extra, aid, chooseLight,
        inspected, inspect, preview, offer, shownPack, shownRelic, rewardPacks, claim, groups, quantity,
        load, act, panel, dismiss, consequence, confirm, openSave, restore, restoreCode, forget, secret,
        reveal, copyText, copy, deck, deckCode, openArchive, archiveTab, ink, known, packList,
        detail, memory, epilogue, claiming, added, bagFilter, filterBag, cardLine,
        team, history, editable, swapped, zone, incoming, unavailable, clearChoice, sortedBag, openCamp, closeCamp,
        setZone, select, swapError, swap, undo, equip, cost, elementIcon: UI.elementIcon,
        crest: UI.crest, description, image: UI.image, imageError: UI.imageError,
      };
    },
  }).use(I).mount("#campaign");
})();
