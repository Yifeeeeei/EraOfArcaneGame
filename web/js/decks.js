(function () {
  const { createApp, ref, computed, watch, onMounted, onUnmounted } = Vue,
    UI = ArcaneUI,
    I = ArcaneI18n,
    DS = ArcaneDecks;
  createApp({
    components: { PreconstructedPicker: ArcanePreconstructedPicker },
    setup() {
      const cards = ref({}),
        decks = ref([]),
        storageError = ref(""),
        loading = ref(true),
        loadError = ref(""),
        query = ref(""),
        typeFilter = ref("全部"),
        versionFilter = ref(""),
        elementFilter = ref(""),
        catalogGrid = ref(null),
        page = ref(0),
        selected = ref(null),
        inspector = ref(null),
        closeOriginal = ref(null),
        fullCard = ref(null),
        showPreconstructed = ref(false),
        showImport = ref(new URLSearchParams(location.search).has("import")),
        importCode = ref(""),
        importError = ref("");
      const editingId = ref(""),
        deckName = ref("未命名卡组"),
        generatedName = ref(true),
        recipeId = ref(""),
        draft = ref({ hero: "", main: [], skills: [], extra: [] }),
        draftTab = ref("main"),
        error = ref(""),
        busy = ref(false),
        validCode = ref(""),
        savedSignature = ref("");
      // Keep the recipe's published title as the stored value. A manual edit
      // makes it a player title even when it happens to match a known label.
      function setName(name, id = "", generated = false) {
        deckName.value = name;
        generatedName.value = generated;
        recipeId.value = id && window.ArcaneRecipes?.[id]?.savedName === name ? id : "";
      }
      const editorName = computed({
        get() {
          if (generatedName.value) return deckName.value === "导入卡组"
            ? I.t("decks.importedDeck", "导入卡组") : I.message(deckName.value);
          return I.deckName({name:deckName.value, recipeId:recipeId.value});
        },
        set(value) { setName(value); },
      });
      const allCards = computed(() =>
        Object.values(cards.value).sort((a, b) =>
          a.number.localeCompare(b.number),
        ),
      );
      const packs = computed(() => [
        ...new Set(allCards.value.map((c) => c.version_name)),
      ]);
      const elements = ["火", "水", "气", "地", "光", "暗", "无"];
      const filtered = computed(() => {
        const q = query.value.trim().toLowerCase();
        return allCards.value.filter(
          (c) =>
            (typeFilter.value === "全部" || c.type === typeFilter.value) &&
            (!versionFilter.value || c.version_name === versionFilter.value) &&
            (!elementFilter.value || c.category === elementFilter.value) &&
            (!q ||
              I.search(c, q) ||
              [c.tag, I.tag(c.tag, "en"), c.description, I.field(c, "description", "en")].some((v) =>
                String(v || "")
                  .toLowerCase()
                  .includes(q),
              )),
        );
      });
      const pageCount = computed(() =>
          Math.max(1, Math.ceil(filtered.value.length / 40)),
        ),
        effectivePage = computed(() =>
          Math.min(page.value, pageCount.value - 1),
        ),
        pageCards = computed(() =>
          filtered.value.slice(
            effectivePage.value * 40,
            (effectivePage.value + 1) * 40,
          ),
        );
      const deckCode = computed(() => DS.encode(draft.value)),
        draftHero = computed(() => cards.value[draft.value.hero]),
        draftRows = computed(() =>
          DS.groups(draft.value[draftTab.value]).map((row) => ({
            ...row,
            card: cards.value[row.number],
          })),
        ),
        dirty = computed(() => draftSignature() !== savedSignature.value);
      watch([query, typeFilter, versionFilter, elementFilter], () => {
        page.value = 0;
      });
      watch([effectivePage, filtered], () => {
        if (catalogGrid.value) catalogGrid.value.scrollTop = 0;
      }, {flush: "post"});
      watch([effectivePage, filtered, draft, draftTab, showImport, showPreconstructed], clearPreview);
      watch(() => draft.value.extra.length, count => {
        if (!count && draftTab.value === "extra") draftTab.value = "main";
      });
      const elementCounts = computed(() => {
        const counts = new Map();
        for (const id of draft.value[draftTab.value]) {
          const key = cards.value[id]?.category;
          if (key) counts.set(key, (counts.get(key) || 0) + 1);
        }
        return elements.filter(key => counts.has(key)).map(key => ({key, count: counts.get(key)}));
      });
      function draftSignature() {
        return JSON.stringify([deckName.value, recipeId.value, generatedName.value, deckCode.value]);
      }
      function signature() {
        savedSignature.value = draftSignature();
      }
      function reloadStore() {
        try {
          decks.value = DS.load().decks;
          storageError.value = "";
        } catch (e) {
          storageError.value = e.message;
        }
      }
      function discardChanges() {
        return !dirty.value || confirm(I.message("当前构筑尚未保存，放弃修改？"));
      }
      function openDeck(deck) {
        if (busy.value) return;
        if (!discardChanges()) return;
        try {
          draft.value = DS.parse(deck.code);
          draftTab.value = "main";
          setName(deck.name, deck.recipeId);
          editingId.value = deck.id;
          validCode.value = "";
          error.value = "";
          signature();
        } catch (e) {
          error.value = e.message;
        }
      }
      function newDeck() {
        if (busy.value) return;
        if (!discardChanges()) return;
        draft.value = { hero: "", main: [], skills: [], extra: [] };
        draftTab.value = "main";
        setName("未命名卡组", "", true);
        editingId.value = "";
        validCode.value = "";
        error.value = "";
        signature();
        chooseHero();
      }
      function chooseHero() {
        typeFilter.value = "人物";
        page.value = 0;
      }
      function clearPreview() {
        selected.value = null;
      }
      function previewCard(card, event) {
        if (!card || event.pointerType !== "mouse" || fullCard.value) return;
        const anchor = event.currentTarget;
        selected.value = card;
        Vue.nextTick(() => {
          const panel = inspector.value;
          if (!panel || selected.value !== card) return;
          // Keep the preview clear of cards in the lower left of the grid.
          panel.classList.remove("above", "opposite");
          const target = anchor.getBoundingClientRect();
          const box = panel.getBoundingClientRect();
          if (target.left < box.right && target.bottom > box.top) {
            panel.classList.add(target.top >= box.height + 12 ? "above" : "opposite");
          }
        });
      }
      let originalFocus;
      function openOriginal(card) {
        if (!card) return;
        clearPreview();
        originalFocus = document.activeElement;
        fullCard.value = card;
      }
      watch(fullCard, card => {
        if (card) closeOriginal.value?.focus({preventScroll: true});
        else originalFocus?.focus({preventScroll: true});
      }, {flush: "post"});
      function heroFor(deck) {
        try {
          return cards.value[DS.parse(deck.code).hero];
        } catch {
          return null;
        }
      }
      function deckSummary(deck) {
        try {
          return DS.sizeWarning(DS.parse(deck.code));
        } catch {
          return "格式异常";
        }
      }
      function tags(card) {
        return String(card?.tag || "").split(/[-,，、\s]+/);
      }
      function countInDeck(card) {
        if (card?.type === "人物")
          return draft.value.hero === card.number ? 1 : 0;
        return [...draft.value.main, ...draft.value.skills].filter(
          (n) => n === card?.number,
        ).length;
      }
      function addReason(card) {
        if (!card) return "未选择卡牌";
        if (DS.isDerived(card.number)) return "衍生牌不可构筑";
        if (card.type === "人物")
          return draft.value.hero === card.number ? "已选人物" : "";
        if (card.type === "技能") {
          if (draft.value.skills.includes(card.number)) return "技能已加入";
          if (draft.value.skills.length >= 10) return "技能已满";
          if (
            tags(card).includes("传奇") &&
            draft.value.skills.some((n) =>
              tags(cards.value[n]).includes("传奇"),
            )
          )
            return "限一张传奇技能";
          return "";
        }
        if (!["伙伴", "道具"].includes(card.type)) return "不可构筑";
        if (draft.value.main.length >= 30) return "主卡组已满";
        if (countInDeck(card) >= (tags(card).includes("传奇") ? 1 : 2))
          return "达到同名上限";
        return "";
      }
      function addCard(card) {
        const reason = addReason(card);
        if (reason) {
          UI.toast(reason);
          return;
        }
        if (card.type === "人物") draft.value.hero = card.number;
        else {
          const zone = card.type === "技能" ? "skills" : "main";
          draft.value[zone].push(card.number);
          draftTab.value = zone;
        }
        window.ArcaneAudio?.play("draw", { volume: 0.75 });
      }
      function removeCard(number) {
        const zone = draft.value[draftTab.value];
        const i = zone.indexOf(number);
        if (i >= 0) {
          zone.splice(i, 1);
          if (!zone.includes(number)) clearPreview();
          window.ArcaneAudio?.play("discard", { volume: 0.75 });
        }
      }
      function loadPreconstructed(recipe) {
        if (busy.value) return;
        if (!discardChanges()) return;
        draft.value = DS.parse(recipe.deckCode);
        setName(DS.recipeName(recipe), recipe.id);
        editingId.value = "";
        validCode.value = "";
        error.value = "";
        draftTab.value = "main";
        showPreconstructed.value = false;
        window.ArcaneAudio?.play("shuffle");
      }
      function importDeck() {
        if (busy.value) return;
        importError.value = "";
        try {
          const next = DS.parse(importCode.value);
          DS.checkDerivedZones(next);
          if (!discardChanges()) return;
          draft.value = next;
          draftTab.value = "main";
          editingId.value = "";
          setName("导入卡组", "", true);
          validCode.value = "";
          showImport.value = false;
          UI.toast("卡牌已读取，可继续编辑");
        } catch (e) {
          importError.value = e.message;
        }
      }
      async function validateCode(code) {
        const warning = DS.sizeWarning(draft.value);
        if (warning) throw Error(`请调整卡组（${warning}）`);
        await UI.request("/api/deck/validate", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ deck_code: code }),
        });
        validCode.value = code;
      }
      async function saveDeck(asDraft = false) {
        if (busy.value || storageError.value) return false;
        busy.value = true;
        error.value = "";
        const submitted = draftSignature();
        const deck = {
          id: editingId.value,
          name: generatedName.value ? editorName.value : deckName.value || I.message("未命名卡组"),
          recipeId: recipeId.value,
          code: deckCode.value,
        };
        try {
          if (!asDraft) await validateCode(deck.code);
          const data = DS.put(DS.load(), deck);
          DS.write(data);
          editingId.value = data.selectedId;
          decks.value = data.decks;
          if (submitted !== draftSignature()) {
            UI.toast("提交时的版本已保存；当前修改尚未保存");
            return false;
          }
          setName(deck.name, deck.recipeId);
          signature();
          UI.toast(asDraft ? "草稿已保存" : "卡组已校验并保存");
          return true;
        } catch (e) {
          error.value = e.message;
          return false;
        } finally {
          busy.value = false;
        }
      }
      async function useDeck() {
        if (await saveDeck(false)) location.href = "/";
      }
      function deleteDeck() {
        if (busy.value) return;
        if (!editingId.value || !confirm(I.message("删除这套本地卡组？"))) return;
        try {
          const data = DS.load();
          data.decks = data.decks.filter((d) => d.id !== editingId.value);
          if (data.selectedId === editingId.value)
            data.selectedId = data.decks[0]?.id || "";
          DS.write(data);
          decks.value = data.decks;
          signature();
          newDeck();
        } catch (e) {
          error.value = e.message;
        }
      }
      function exportCode() {
        UI.download((editorName.value || I.message("卡组")) + ".txt", deckCode.value);
      }
      function backupAll() {
        try {
          UI.download(
            I.message("奥术纪元-本地卡组.json"),
            JSON.stringify(DS.load(), null, 2),
            "application/json",
          );
        } catch (e) {
          error.value = e.message;
        }
      }
      function backupRaw() {
        try {
          UI.download(
            I.message("奥术纪元-原始卡组备份.txt"),
            localStorage.getItem(DS.KEY) || "",
          );
        } catch (e) {
          error.value = e.message;
        }
      }
      const cloud = ref(false);
      async function backupCloud() {
        if (!confirm(I.message("用当前浏览器的卡组替换此账号的云端备份？"))) return;
        try {
          // The cloud API accepts only the version 1 deck fields. Local recipe
          // metadata belongs to the browser and the downloadable backup.
          const {version, selectedId, decks} = DS.load();
          const backup = { version, selectedId, decks: decks.map(({id, name, code, updatedAt}) =>
            ({id, name, code, updatedAt})) };
          await UI.request("/api/account/decks", {method:"PUT", body:JSON.stringify(backup)});
          UI.toast("已备份到账号");
        } catch (err) { error.value = err.message; }
      }
      async function restoreCloud() {
        try {
          const data = await UI.request("/api/account/decks");
          appendBackup(JSON.stringify(data));
        } catch (err) { error.value = err.message; }
      }
      async function restoreBackup(e) {
        const file = e.target.files?.[0];
        if (!file) return;
        try {
          appendBackup(await file.text());
        } catch (err) {
          error.value = "备份恢复失败：" + err.message;
        }
        e.target.value = "";
      }
      function appendBackup(raw) {
        const restored = DS.load({ getItem: () => raw });
        restored.decks.forEach((d) => DS.parse(d.code));
        if (storageError.value)
          throw Error("请先保留原始备份，修复本地存储后重试");
        const current = DS.load();
        for (const d of restored.decks)
          current.decks.push({
            ...d,
            id:
              "d_" +
              Date.now().toString(36) +
              "_" +
              Math.random().toString(36).slice(2, 10),
          });
        DS.write(current);
        reloadStore();
        UI.toast("已追加恢复 " + restored.decks.length + " 套卡组");
      }
      async function loadCards() {
        loading.value = true;
        loadError.value = "";
        try {
          cards.value = await UI.request("/api/cards");
        } catch (e) {
          loadError.value = e.message;
        } finally {
          loading.value = false;
        }
      }
      function beforeUnload(e) {
        if (dirty.value) {
          e.preventDefault();
          e.returnValue = "";
        }
      }
      function onKey(e) {
        if (e.key === "Escape") {
          if (fullCard.value) fullCard.value = null;
          else if (showImport.value) showImport.value = false;
          else clearPreview();
        }
      }
      onMounted(() => {
        UI.request("/api/account/config").then(config => { cloud.value = config.enabled; }).catch(() => {});
        reloadStore();
        const data = (() => {
          try {
            return DS.load();
          } catch {
            return null;
          }
        })();
        const chosen =
          data?.decks.find((d) => d.id === data.selectedId) || data?.decks[0];
        if (chosen) {
          try {
            draft.value = DS.parse(chosen.code);
            editingId.value = chosen.id;
            setName(chosen.name, chosen.recipeId);
          } catch (e) {
            error.value = "已保存卡组无法读取：" + e.message;
          }
        }
        signature();
        loadCards();
        window.addEventListener("beforeunload", beforeUnload);
        window.addEventListener("keydown", onKey);
        window.addEventListener("blur", clearPreview);
      });
      onUnmounted(() => {
        window.removeEventListener("beforeunload", beforeUnload);
        window.removeEventListener("keydown", onKey);
        window.removeEventListener("blur", clearPreview);
      });
      return {
        crest: UI.crest,
        elementIcon: UI.elementIcon,
        elementCounts,
        catalogGrid,
        image: UI.image,
        artAttrs: UI.artAttrs,
        imageError: UI.imageError,
        cost(resource) {
          if (!I.english()) return UI.cost(resource);
          return Object.entries(resource || {}).filter(([, n]) => n > 0)
            .map(([element, n]) => n + " " + I.element(element)).join(" ") || I.message("免费");
        },
        description: text => String(text || "").replace(/\\(火|水|气|地|光|暗|无|血|攻|威|持)/g,
          (_, symbol) => I.english() ? " " + I.element(symbol) : symbol),
        cards,
        decks,
        storageError,
        loading,
        loadError,
        query,
        typeFilter,
        versionFilter,
        elementFilter,
        page,
        selected,
        inspector,
        previewCard,
        clearPreview,
        chooseHero,
        openOriginal,
        closeOriginal,
        fullCard,
        showImport,
        showPreconstructed,
        importCode,
        importError,
        editingId,
        editorName,
        draft,
        draftTab,
        error,
        busy,
        validCode,
        allCards,
        packs,
        elements,
        filtered,
        pageCount,
        effectivePage,
        pageCards,
        deckCode,
        draftHero,
        draftRows,
        openDeck,
        newDeck,
        heroFor,
        deckSummary,
        countInDeck,
        addReason,
        addCard,
        removeCard,
        loadPreconstructed,
        importDeck,
        saveDeck,
        useDeck,
        deleteDeck,
        exportCode,
        backupAll,
        cloud, backupCloud, restoreCloud,
        backupRaw,
        restoreBackup,
        loadCards,
      };
    },
  }).use(I).mount("#app");
})();
