(function () {
  const { createApp, ref, computed, watch, onMounted, onUnmounted } = Vue;
  const UI = ArcaneUI,
    DS = ArcaneDecks;
  createApp({
    components: { PreconstructedPicker: ArcanePreconstructedPicker },
    setup() {
      const modeNames = { multiplayer: '多人对战', solo: '单人模式', tutorial: '新手教程' };
      function modeFromURL() {
        const params = new URLSearchParams(location.search);
        return Object.hasOwn(modeNames, params.get('mode')) ? params.get('mode') : params.has('room') ? 'multiplayer' : '';
      }
      const mode = ref(modeFromURL());
      const lessons = ArcaneTutorial.lessons;
      const completedLessons = ref([]);
      const lessonIndex = ref(0);
      const lesson = computed(() => lessons[lessonIndex.value]);
      function refreshLessons(event) {
        if (event && !event.persisted) return;
        completedLessons.value = lessons.filter(l => ArcaneTutorial.completed(l.id)).map(l => l.id);
        lessonIndex.value = Math.max(0, lessons.findIndex(l => !completedLessons.value.includes(l.id)));
      }
      function chooseLesson(index) {
        lessonIndex.value = index;
        error.value = '';
      }
      refreshLessons();
      const modeTitle = computed(() => modeNames[mode.value]);
      function openMode(next) {
        if (busy.value || next && !Object.hasOwn(modeNames, next)) return;
        const url = new URL(location.href);
        if (next) url.searchParams.set('mode', next);
        else { url.searchParams.delete('mode'); url.searchParams.delete('room'); }
        history.pushState(null, '', url);
        mode.value = next;
        window.ArcaneAudio?.play(next ? 'draw' : 'discard', { volume: 0.65 });
        error.value = '';
        window.scrollTo(0, 0);
      }
      function onPopState() { mode.value = modeFromURL(); error.value = ''; }
      const savedMatches = ref(ArcaneMatchSessions.list());
      const soloOpponents = ArcaneBotProfiles;
      const selectedSoloId = ref(soloOpponents[0].id);
      const roomMode = ref("1v1");
      const selectedSoloOpponent = computed(() =>
        soloOpponents.find((opponent) => opponent.id === selectedSoloId.value),
      );
      function forgetMatch(seat) {
        ArcaneMatchSessions.remove(seat.room, seat.player_id);
        savedMatches.value = ArcaneMatchSessions.list();
      }
      async function resumeMatch(seat) {
        error.value = '';
        try {
          const response = await fetch('/api/room/info?id=' + encodeURIComponent(seat.room));
          if (response.status === 404) {
            forgetMatch(seat);
            error.value = '房间已不存在，服务器重启后对局无法恢复。';
            return;
          }
          if (!response.ok) throw Error('无法确认房间状态，请稍后重试');
          location.href = ArcaneMatchSessions.url(seat);
        } catch (e) { error.value = e.message; }
      }
      const playerName = ref(""),
        decks = ref([]),
        selectedId = ref(""),
        cards = ref({}),
        error = ref(""),
        busy = ref(false),
        rooms = ref([]),
        joinRoomID = ref(
          new URLSearchParams(location.search).get("room") || "",
        ),
        loadingRooms = ref(false),
        roomError = ref(""),
        deckExpanded = ref(false),
        inspect = ref(null),
        showPreconstructed = ref(false);
      let timer;
      let store;
      try {
        playerName.value = localStorage.getItem("eraofarcane.playerName") || "";
        store = DS.load();
        decks.value = store.decks;
        selectedId.value = store.selectedId || decks.value[0]?.id || "";
      } catch (e) {
        error.value = e.message;
      }
      const selectedDeck = computed(() =>
        decks.value.find((d) => d.id === selectedId.value),
      );
      const selectedData = computed(() => {
        try {
          return DS.parse(selectedDeck.value?.code || " // // ");
        } catch {
          return { main: [], skills: [], extra: [] };
        }
      });
      const selectedHero = computed(() => cards.value[selectedData.value.hero]);
      const selectedSoloHero = computed(() => cards.value[selectedSoloOpponent.value?.heroNumber]);
      const selectedCounts = computed(
        () =>
          `人物 ${selectedData.value.hero ? 1 : 0} · 主卡组 ${selectedData.value.main.length}/30 · 技能 ${selectedData.value.skills.length}/10`,
      );
      const selectedGroups = computed(() =>
        [
          { title: "主卡组", ids: selectedData.value.main },
          { title: "技能池", ids: selectedData.value.skills },
          { title: "额外卡组", ids: selectedData.value.extra },
        ]
          .filter((g) => g.ids.length)
          .map((g) => ({
            ...g,
            cards: DS.groups(g.ids).map((row) => ({
              ...row,
              card: cards.value[row.number],
            })),
          })),
      );
      function saveName() {
        try {
          localStorage.setItem("eraofarcane.playerName", playerName.value);
        } catch {
          UI.toast("名称未能保存");
        }
      }
      function chooseDeck() {
        try {
          store = DS.load();
          store.selectedId = selectedId.value;
          DS.write(store);
        } catch (e) {
          error.value = e.message;
        }
      }
      async function usePreconstructed(recipe) {
        if (busy.value) return;
        busy.value = true;
        error.value = "";
        try {
          await UI.request("/api/deck/validate", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ deck_code: recipe.deckCode }),
          });
          store = DS.useRecipe(DS.load(), recipe);
          DS.write(store);
          decks.value = store.decks;
          selectedId.value = store.selectedId;
          showPreconstructed.value = false;
        } catch (e) {
          error.value = e.message;
        } finally {
          busy.value = false;
        }
      }
      async function validate() {
        if (!playerName.value.trim()) {
          error.value = "请输入玩家名称";
          document.querySelector("#player-name").focus();
          return false;
        }
        if (!selectedDeck.value) {
          error.value = "请先选择卡组";
          return false;
        }
        await UI.request("/api/deck/validate", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ deck_code: selectedDeck.value.code }),
        });
        saveName();
        return true;
      }
      function enter(options = {}) {
        const seat = {
          room: joinRoomID.value,
          player_id: ArcaneMatchSessions.newPlayerID(),
          player_name: playerName.value || "观战者",
        };
        if (options.spectator) seat.role = "spectator";
        else seat.deck_code = selectedDeck.value.code;
        if (options.testMode) seat.test_mode = "1";
        location.href = ArcaneMatchSessions.url(seat);
      }
      async function joinRoom(options = {}) {
        if (busy.value) return;
        error.value = "";
        if (!joinRoomID.value) {
          error.value = "请输入房间号";
          return;
        }
        busy.value = true;
        try {
          if (options.spectator || (await validate())) enter(options);
        } catch (e) {
          error.value = e.message;
        } finally {
          busy.value = false;
        }
      }
      async function createRoom(solo = false) {
        if (busy.value) return;
        error.value = "";
        busy.value = true;
        try {
          if (solo && !selectedSoloOpponent.value) {
            error.value = "请选择 AI 对手";
            return;
          }
          if (!(await validate())) return;
          const room = await UI.request(solo ? "/api/solo/create" : "/api/room/create", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(solo ? { profile: selectedSoloOpponent.value.id } : { mode: roomMode.value }),
          });
          joinRoomID.value = room.room_id;
          enter();
        } catch (e) {
          error.value = e.message;
        } finally {
          busy.value = false;
        }
      }
      async function startTutorial() {
        if (busy.value) return;
        busy.value = true;
        error.value = '';
        try {
          saveName();
          const room = await UI.request(ArcaneTutorial.lessonURL(lesson.value.id), {method:'POST'});
          location.href = ArcaneMatchSessions.url({room:room.room_id,player_id:room.player_id,player_name:playerName.value || '新旅法师',deck_code:room.deck_code});
        } catch (e) { error.value = e.message; }
        finally { busy.value = false; }
      }
      async function refreshRooms() {
        if (loadingRooms.value) return;
        loadingRooms.value = true;
        try {
          const data = await UI.request("/api/room/list");
          rooms.value = Array.isArray(data) ? data : [];
          roomError.value = "";
        } catch (e) {
          roomError.value = "无法读取房间：" + e.message;
        } finally {
          loadingRooms.value = false;
        }
      }
      function onKey(e) {
        if (e.key === "Escape") inspect.value = null;
      }
      function onStorage(e) {
        if (e.key === ArcaneMatchSessions.KEY) savedMatches.value = ArcaneMatchSessions.list();
        if (e.key === DS.KEY) {
          try {
            store = DS.load();
            decks.value = store.decks;
            selectedId.value = store.selectedId || "";
          } catch (err) {
            error.value = err.message;
          }
        }
      }
      onMounted(async () => {
        window.addEventListener('pageshow', refreshLessons);
        if (mode.value === 'multiplayer') refreshRooms();
        timer = setInterval(() => {
          if (mode.value === 'multiplayer' && !document.hidden) refreshRooms();
        }, 10000);
        document.addEventListener("keydown", onKey);
        window.addEventListener("storage", onStorage);
        window.addEventListener('popstate', onPopState);
        try {
          cards.value = await UI.request("/api/cards");
        } catch (e) {
          error.value = "卡牌数据加载失败：" + e.message;
        }
      });
      onUnmounted(() => {
        window.removeEventListener('pageshow', refreshLessons);
        clearInterval(timer);
        document.removeEventListener("keydown", onKey);
        window.removeEventListener("storage", onStorage);
        window.removeEventListener('popstate', onPopState);
      });
      watch(mode, value => {
        if (value === 'multiplayer') refreshRooms();
        if (value === 'tutorial') refreshLessons();
      });
      return {
        mode, modeTitle, openMode, lessons, lesson, lessonIndex, chooseLesson, completedLessons,
        savedMatches, resumeMatch, forgetMatch,
        crest: UI.crest,
        image: UI.image,
        artAttrs: UI.artAttrs,
        imageError: UI.imageError,
        playerName,
        cards,
        decks,
        selectedId,
        selectedDeck,
        soloOpponents,
        selectedSoloId,
        roomMode,
        selectedSoloOpponent,
        selectedSoloHero,
        selectedHero,
        selectedCounts,
        selectedGroups,
        error,
        busy,
        rooms,
        joinRoomID,
        loadingRooms,
        roomError,
        deckExpanded,
        inspect,
        showPreconstructed,
        saveName,
        chooseDeck,
        usePreconstructed,
        createRoom,
        startTutorial,
        joinRoom,
        refreshRooms,
      };
    },
  }).mount("#app");
})();
