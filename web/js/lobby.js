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
      const choosingOpponent = ref(false);
      const savedMatches = ref([]);
      const cloud = ref(false), account = ref("");
      async function loadAccount() {
        const config = await fetch("/api/account/config");
        if (!config.ok || !config.headers.get("content-type")?.includes("application/json")) {
          savedMatches.value = ArcaneMatchSessions.list();
          return;
        }
        cloud.value = true;
        const response = await fetch("/api/account/me");
        if (response.status === 401) {
          location.replace("/login.html" + location.search);
          return;
        }
        if (!response.ok) throw Error("读取账号失败");
        const data = await response.json();
        account.value = data.guest ? "游客 " + data.username.slice(-4) : data.username;
        if (data.guest && !playerName.value) playerName.value = account.value;
        const {active, interrupted} = ArcaneMatchSessions.accountMatches(data.username, data.matches);
        savedMatches.value = active;
        if (interrupted) UI.toast(`房间 ${interrupted} 的对局已中断，双方均不判负。`);
      }
      async function logout() {
        await UI.request("/api/account/logout", {method:"POST"});
        location.replace("/login.html");
      }
      const lessons = ArcaneTutorial.lessons;
      const storyLessons = lessons.filter(l => !l.practice);
      const completedLessons = ref([]);
      const storyCompleted = computed(() => storyLessons.filter(l => completedLessons.value.includes(l.id)).length);
      const lessonIndex = ref(0);
      const lesson = computed(() => lessons[lessonIndex.value]);
      function onPageShow(event) {
        if (!event.persisted) return;
        if (mode.value === "solo") loadBots();
        if (cloud.value) loadAccount().then(refreshWins);
        else {
          savedMatches.value = ArcaneMatchSessions.list();
          refreshWins();
        }
        refreshLessons();
      }
      function refreshLessons() {
        completedLessons.value = lessons.filter(l => ArcaneTutorial.completed(l.id)).map(l => l.id);
        lessonIndex.value = Math.max(0, lessons.findIndex(l => !l.practice && !completedLessons.value.includes(l.id)));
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
        choosingOpponent.value = false;
        mode.value = next;
        window.ArcaneAudio?.play(next ? 'draw' : 'discard', { volume: 0.65 });
        error.value = '';
        window.scrollTo(0, 0);
      }
      function onPopState() {
        mode.value = modeFromURL();
        choosingOpponent.value = mode.value === 'solo' && !!history.state?.opponents &&
          !!selectedDeck.value && !!playerName.value;
        error.value = '';
      }
      const soloOpponents = ref([]);
      const selectedSoloId = ref("");
      const botStatus = ref("正在读取 AI 列表…");
      let loadingBots = false;
      async function loadBots() {
        if (loadingBots) return;
        loadingBots = true;
        try {
          const profiles = await ArcaneBotGuide.profiles();
          soloOpponents.value = profiles;
          if (!selectedSoloId.value) selectedSoloId.value = profiles[0]?.id || "";
          botStatus.value = profiles.length ? "" : "服务器暂无可用的 AI 对手。";
        } catch {
          botStatus.value = "无法读取 AI 对手，稍后自动重试。";
          soloOpponents.value = [];
        } finally { loadingBots = false; }
      }
      const soloWins = ref([]);
      const winStatus = ref("");
      let winRequest = 0;
      async function refreshWins() {
        const token = ++winRequest;
        if (!choosingOpponent.value || !soloOpponents.value.length) return;
        soloWins.value = [];
        winStatus.value = "读取战绩中…";
        try {
          const ids = cloud.value
            ? (await UI.request("/api/account/solo-wins")).wins
            : ArcaneBotGuide.localWins(playerName.value, soloOpponents.value);
          if (token !== winRequest) return;
          soloWins.value = soloOpponents.value.filter(p => ids.includes(p.id)).map(p => p.id);
          winStatus.value = "";
        } catch {
          if (token === winRequest) winStatus.value = "战绩暂不可用";
        }
      }
      // A normal polling tick should not clear badges or requery the account.
      const rosterKey = computed(() => soloOpponents.value.map(p => p.id).join("|"));
      watch([choosingOpponent, cloud, rosterKey], refreshWins);
      async function nextSoloStep() {
        if (busy.value || mode.value !== "solo") return;
        error.value = "";
        busy.value = true;
        try {
          if (!await validate() || mode.value !== "solo") return;
          history.pushState({opponents:true}, "", location.href);
          choosingOpponent.value = true;
          window.ArcaneAudio?.play("draw", {volume:0.65});
          window.scrollTo(0, 0);
          Vue.nextTick(() => document.querySelector(".solo-rival[aria-pressed=true]")?.focus({preventScroll:true}));
        } catch (e) { error.value = e.message; }
        finally { busy.value = false; }
      }
      function backToDeck() {
        if (!busy.value) history.back();
      }
      const roomMode = ref("1v1");
      const customRoom = ref("");
      const options = ref(null);
      const version = ref("");
      const turnSeconds = ref(0);
      const disconnectSeconds = ref(0);
      const optionsError = ref("");
      const selectedRoom = computed(() => rooms.value.find(room => room.id === joinRoomID.value));
      const versionsIncluded = computed(() => {
        const list = options.value?.versions || [];
        return list.slice(0, list.indexOf(version.value) + 1).join("、");
      });
      watch(roomMode, mode => { disconnectSeconds.value = mode === "2v2" ? 90 : 0; });
      async function loadOptions() {
        if (options.value) return;
        optionsError.value = "";
        try {
          const config = await UI.request("/api/room/options");
          version.value = config.versions.at(-1);
          options.value = config;
        } catch {
          optionsError.value = "房间设置读取失败";
        }
      }
      const selectedSoloOpponent = computed(() =>
        soloOpponents.value.find((opponent) => opponent.id === selectedSoloId.value),
      );
      function forgetMatch(seat) {
        ArcaneMatchSessions.remove(seat.room, seat.player_id);
        savedMatches.value = ArcaneMatchSessions.list();
      }
      function resumeMatch(seat) {
        location.href = ArcaneMatchSessions.url({...seat, resume:true});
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
        joinError = ref(""),
        deckExpanded = ref(false),
        inspect = ref(null),
        showPreconstructed = ref(false);
      const url = new URL(location.href);
      if (url.searchParams.get('notice') === 'seat_expired') {
        error.value = '原席位已过期，请重新加入房间。';
        url.searchParams.delete('notice');
        history.replaceState(history.state, '', url);
      }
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
      async function validate(limit) {
        if (!playerName.value.trim()) {
          error.value = "请输入玩家名称";
          document.querySelector("#player-name")?.focus();
          return false;
        }
        if (!selectedDeck.value) {
          error.value = "请先选择卡组";
          return false;
        }
        await UI.request("/api/deck/validate", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ deck_code: selectedDeck.value.code, version: limit || undefined }),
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
        joinError.value = "";
        if (!/^[0-9]{4}$/.test(joinRoomID.value)) {
          joinError.value = "请输入四位房间号";
          return;
        }
        busy.value = true;
        try {
          const room = await UI.request("/api/room/info?id=" + encodeURIComponent(joinRoomID.value));
          if (options.spectator || (await validate(room.version))) enter({...options, testMode:room.test_mode});
        } catch (e) {
          joinError.value = e.message === "room not found" ? "未找到房间，请核对房间号" : e.message;
        } finally {
          busy.value = false;
        }
      }
      async function createRoom(solo = false) {
        if (busy.value) return;
        joinError.value = "";
        error.value = "";
        busy.value = true;
        try {
          const opponentID = solo && selectedSoloOpponent.value?.id;
          if (solo && !opponentID) {
            error.value = "请选择 AI 对手";
            return;
          }
          if (!solo && !options.value) return;
          if (!solo && customRoom.value && !/^[1-9][0-9]{3}$/.test(customRoom.value)) {
            error.value = "房间号须为 1000 至 9999，留空可随机生成";
            return;
          }
          if (!(await validate(solo ? "" : version.value))) return;
          if (solo && !choosingOpponent.value) return;
          if (solo && selectedSoloOpponent.value?.id !== opponentID) {
            error.value = "所选 AI 已不可用，请重新选择对手。";
            return;
          }
          const room = await UI.request(solo ? "/api/solo/create" : "/api/room/create", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(solo ? { profile: opponentID } : {
              mode: roomMode.value, room_id: customRoom.value, version: version.value,
              turn_seconds: turnSeconds.value, disconnect_seconds: disconnectSeconds.value,
            }),
          });
          joinRoomID.value = room.room_id;
          enter();
        } catch (e) {
          if (solo && e.message === "unknown AI profile") {
            error.value = "所选 AI 已不可用，请重新选择对手。";
            loadBots();
          } else {
            error.value = e.message;
          }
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
        if (!cloud.value && e.key === ArcaneMatchSessions.KEY) savedMatches.value = ArcaneMatchSessions.list();
        if (!cloud.value && e.key?.startsWith("eraofarcane.solo.win.")) refreshWins();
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
        window.addEventListener('popstate', onPopState);
        await loadAccount();
        if (history.state?.opponents) onPopState();
        if (mode.value === "solo") loadBots();
        window.addEventListener('pageshow', onPageShow);
        if (mode.value === 'multiplayer') { loadOptions(); refreshRooms(); }
        timer = setInterval(() => {
          if (mode.value === "solo" && !document.hidden) loadBots();
          if (mode.value === 'multiplayer' && !document.hidden) refreshRooms();
        }, 10000);
        document.addEventListener("keydown", onKey);
        window.addEventListener("storage", onStorage);
        try {
          cards.value = await UI.request("/api/cards");
        } catch (e) {
          error.value = "卡牌数据加载失败：" + e.message;
        }
      });
      onUnmounted(() => {
        window.removeEventListener('pageshow', onPageShow);
        clearInterval(timer);
        document.removeEventListener("keydown", onKey);
        window.removeEventListener("storage", onStorage);
        window.removeEventListener('popstate', onPopState);
      });
      watch(mode, value => {
        if (value === "solo") loadBots();
        if (value === 'multiplayer') { loadOptions(); refreshRooms(); }
        if (value === 'tutorial') refreshLessons();
      });
      return {
        mode, modeTitle, openMode, lessons, lesson, lessonIndex, chooseLesson, completedLessons, storyLessons, storyCompleted,
        savedMatches, resumeMatch, forgetMatch,
        cloud, account, logout,
        crest: UI.crest,
        image: UI.image,
        artAttrs: UI.artAttrs,
        imageError: UI.imageError,
        playerName,
        cards,
        decks,
        selectedId,
        selectedDeck,
        soloOpponents, botStatus, loadBots,
        soloWins, winStatus, choosingOpponent, nextSoloStep, backToDeck,
        selectedSoloId,
        roomMode, customRoom, options, version, versionsIncluded, turnSeconds, disconnectSeconds,
        optionsError, loadOptions, selectedRoom, roomRules: ArcaneRoomUI.rules,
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
        roomError, joinError,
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
