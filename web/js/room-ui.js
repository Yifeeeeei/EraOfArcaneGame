(function (root) {
  "use strict";
  const duration = seconds => seconds > 0 ? seconds + " 秒" : "不限";
  function rules(room) {
    if (!room?.version) return "";
    if (root.ArcaneI18n?.english()) {
      const limit = n => n > 0 ? n + "s" : "Unlimited";
      return root.ArcaneI18n.message(room.version) + " · Turn " + limit(room.turn_seconds) + " · Reconnect " + limit(room.disconnect_seconds);
    }
    return room.version + " · 回合" + duration(room.turn_seconds) + " · 断线" + duration(room.disconnect_seconds);
  }
  const labels = {mulligan:"起手", turn:"出牌", choice:"选择", defense:"防御", disconnect:"断线"};
  // Server timestamps are absolute. Anchor each delivery to the local monotonic clock.
  function countdown(now, clock, presence, mySlot, observer) {
    const items = [];
    function add(kind, seats, end) {
      if (!end || !seats?.length) return;
      const seconds = Math.max(0, Math.ceil((end - now) / 1000));
      const who = !observer && seats.includes(mySlot) ? "你" :
        seats.length === 1 ? "席位" + (seats[0] + 1) : "";
      const text = root.ArcaneI18n?.english()
        ? (who === "你" ? "You · " : who ? "Seat " + (seats[0] + 1) + " · " : "") +
          root.ArcaneI18n.message(labels[kind] || "倒计时") + " " + seconds + "s"
        : who + (labels[kind] || "倒计时") + " " + seconds + "秒";
      items.push({key:kind + seats.join("-"), text, urgent:seconds <= 10});
    }
    if (clock) add(clock.kind,clock.seats,clock.end);
    presence.forEach((end, i) => add("disconnect",[i],end));
    return items;
  }
  function useTimers(slot, spectator) {
    const {ref, computed, onUnmounted} = Vue;
    const now = ref(0), clock = ref(null), presence = ref([]);
    let timer;
    function update() {
      now.value = performance.now();
      if (clock.value || presence.value.some(Boolean)) {
        timer ??= setInterval(() => { now.value = performance.now(); },250);
      } else {
        clearInterval(timer);
        timer = null;
      }
    }
    onUnmounted(() => clearInterval(timer));
    return {
      items: computed(() => countdown(now.value,clock.value,presence.value,slot.value,spectator)),
      snapshot(state) {
        const c = state.turn_clock;
        clock.value = c && state.phase !== "game_over"
          ? {...c, end:performance.now() + c.deadline_ms - c.server_ms} : null;
        if (state.phase === "game_over") presence.value = [];
        update();
      },
      presence(data) {
        const start = performance.now();
        presence.value = (data.disconnect_deadlines_ms || []).map(t => t ? start + t - data.server_ms : 0);
        update();
      },
    };
  }
  const api = {rules, useTimers, countdown, labels};
  if (typeof module !== "undefined") module.exports = api;
  else root.ArcaneRoomUI = api;
})(globalThis);
