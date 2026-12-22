/* A single, gesture-activated mixer per page. Never wait for audio in a game action. */
(function (root) {
  "use strict";
  const AudioContext = root.AudioContext || root.webkitAudioContext;
  if (!AudioContext) return;

  let prefs = root.ArcaneUI.preferences();
  let desired = document.currentScript.dataset.music || "";
  let ctx, music, effects, duck, current, loading, battleStart;
  let gestured = false, away = false, opening = false, sawMatch = false, tense = false;
  const samples = new Map(), voices = new Set(), failed = new Map();
  const foreground = () => !away && !document.hidden;
  const audible = () => !prefs.muted && foreground() && !!ctx;
  const result = id => id === "victory" || id === "defeat";

  async function decode(path, signal) {
    if (performance.now() < failed.get(path)) return null;
    try {
      const res = await fetch("assets/audio/" + path + ".flac", { signal });
      if (!res.ok) throw new Error(String(res.status));
      const buffer = await ctx.decodeAudioData(await res.arrayBuffer());
      failed.delete(path);
      return buffer;
    } catch (error) {
      if (!signal?.aborted) {
        failed.set(path, performance.now() + 30000);
        console.warn("无法加载游戏音频", path, error);
      }
      return null;
    }
  }

  function gain(output, value) {
    const node = ctx.createGain();
    node.gain.value = value;
    node.connect(output);
    return node;
  }
  function hold(param, time) {
    if (param.cancelAndHoldAtTime) param.cancelAndHoldAtTime(time);
    else {
      const value = param.value;
      param.cancelScheduledValues(time);
      param.setValueAtTime(value, time);
    }
  }
  function fade(voice, seconds) {
    if (!voice?.source) return;
    const time = ctx.currentTime;
    hold(voice.level.gain, time);
    voice.level.gain.linearRampToValueAtTime(0, time + seconds);
    voice.source.stop(time + seconds);
  }
  function cancel(group) {
    for (const voice of voices) {
      if (group && group !== voice.group) continue;
      voices.delete(voice); // also invalidates pending decodes
      fade(voice, 0.018);
    }
  }
  function softenMusic(time, long) {
    const depth = long ? 0.48 : 0.57;
    hold(duck.gain, time);
    duck.gain.linearRampToValueAtTime(depth, time + 0.044);
    duck.gain.setValueAtTime(depth, time + (long ? 1.43 : 0.32));
    duck.gain.linearRampToValueAtTime(1, time + (long ? 2.14 : 0.85));
  }
  async function play(id, { group, volume = 1, delay = 0, offset = 0, duration } = {}) {
    if (!audible() || !prefs.sfxVolume || !/^[a-z-]+$/.test(id)) return;
    const due = ctx.currentTime + delay / 1000;
    const voice = { group };
    if (voices.size >= 10) {
      const oldest = voices.values().next().value;
      voices.delete(oldest);
      fade(oldest, 0.025);
    }
    voices.add(voice);
    // Share pending requests, and retain only recently used decoded effects.
    const sample = samples.get(id) || decode("sfx/" + id);
    samples.delete(id);
    samples.set(id, sample);
    if (samples.size > 20) samples.delete(samples.keys().next().value);
    const buffer = await sample;
    if (!buffer && samples.get(id) === sample) samples.delete(id);
    const now = ctx.currentTime;
    if (!buffer || !voices.has(voice) || !audible() || now - due > 0.65 || offset >= buffer.duration) {
      voices.delete(voice);
      return;
    }
    const time = Math.max(due, now);
    const source = voice.source = ctx.createBufferSource();
    const level = voice.level = gain(effects, volume);
    source.buffer = buffer;
    source.connect(level);
    source.onended = () => voices.delete(voice);
    if (offset) {
      level.gain.setValueAtTime(0, time);
      level.gain.linearRampToValueAtTime(volume, time + 0.006);
    }
    if (duration) {
      level.gain.setValueAtTime(volume, time + duration - 0.025);
      level.gain.linearRampToValueAtTime(0, time + duration);
    }
    const legend = id.startsWith("legend-");
    if (id === "prompt" || id === "block" || (legend && !duration)) softenMusic(time, legend);
    source.start(time, offset, duration ?? buffer.duration - offset);
  }

  // Only keep the current music buffer and its incoming replacement. Duel and
  // knight have identical bars and loop lengths, so both follow one playhead.
  function updateMusic() {
    const id = desired;
    if (loading && loading.id !== id) {
      loading.controller.abort();
      loading = null;
    }
    if (!id) {
      fade(current, 0.5);
      current = null;
      return;
    }
    if (!audible() || !prefs.musicVolume || current?.id === id || loading) return;
    const controller = new AbortController();
    loading = { id, controller };
    const due = ctx.currentTime + (result(id) ? 0.55 : 0);
    decode("music/" + id, controller.signal).then(buffer => {
      if (controller.signal.aborted) return;
      loading = null;
      if (!buffer || !audible() || !prefs.musicVolume) {
        if (result(id)) desired = "";
        return;
      }
      const time = Math.max(due, ctx.currentTime);
      const source = ctx.createBufferSource();
      source.buffer = buffer;
      source.loop = !result(id);
      let offset = 0;
      if (id === "duel" || id === "knight") {
        battleStart ??= time;
        offset = (time - battleStart) % buffer.duration;
      }
      const level = gain(music, 0);
      source.connect(level);
      level.gain.setValueAtTime(0, time);
      level.gain.linearRampToValueAtTime(1, time + (source.loop ? 1.1 : 0.02));
      fade(current, 1.1);
      current = { id, source, level };
      if (!source.loop) source.onended = () => {
        if (current?.source === source) {
          current = null;
          desired = "";
        }
      };
      source.start(time, offset);
    });
  }

  function activate() {
    if (!gestured || !foreground() || prefs.muted || !(prefs.musicVolume || prefs.sfxVolume)) return;
    if (!ctx) {
      try {
        ctx = new AudioContext();
        const master = gain(ctx.destination, 0.78);
        duck = gain(master, 1);
        music = gain(duck, prefs.musicVolume / 100);
        effects = gain(master, prefs.sfxVolume / 100);
      } catch { return; }
    }
    if (ctx.state !== "running") ctx.resume().catch(() => {});
    updateMusic();
    if (opening) {
      opening = false;
      play("shuffle");
    }
  }
  function setPreferences(next) {
    prefs = next;
    if (ctx) {
      if (prefs.muted || !prefs.sfxVolume) cancel();
      if ((prefs.muted || !prefs.musicVolume) && result(desired)) {
        desired = "";
        updateMusic();
      }
      music.gain.setTargetAtTime(prefs.muted ? 0 : prefs.musicVolume / 100, ctx.currentTime, 0.012);
      effects.gain.setTargetAtTime(prefs.muted ? 0 : prefs.sfxVolume / 100, ctx.currentTime, 0.012);
    }
    activate();
  }
  function match(state, kind, previous) {
    const { phase } = state;
    if (phase === "game_over") {
      if (previous?.phase === "game_over") return;
      opening = false;
      desired = "";
      updateMusic();
      if (previous && audible() && prefs.musicVolume) {
        desired = kind === "win" ? "victory" : kind === "lose" ? "defeat" : "";
        updateMusic();
      }
      return;
    }
    if (phase !== "mulligan") opening = false;
    else if (!sawMatch && !prefs.muted && foreground()) opening = true;
    if (phase !== "waiting_players") sawMatch = true;
    const seats = state.mode === "2v2" ? state.players || [] : [state.you, state.opponent];
    // A single point of healing should not flip the arrangement back and forth.
    tense = seats.some(player => {
      const hp = player?.hero?.current_life;
      return hp > 0 && !player.defeated && hp <= (tense ? 3 : 2);
    });
    desired = phase === "waiting_players" ? "throne"
      : state.red_moon_active ? "garden" : tense ? "knight" : "duel";
    if (opening && audible()) activate();
    else updateMusic();
  }
  function reset() {
    cancel();
    desired = "";
    opening = tense = false;
    battleStart = undefined;
    updateMusic();
  }
  function visibility() {
    if (foreground()) return activate();
    opening = false;
    cancel();
    if (result(desired)) {
      desired = "";
      updateMusic();
    }
    if (ctx) {
      duck.gain.cancelScheduledValues(ctx.currentTime);
      duck.gain.setValueAtTime(1, ctx.currentTime);
      ctx.suspend().catch(() => {});
    }
  }
  function gesture() {
    gestured = true;
    if (ctx?.state !== "running") activate();
  }
  root.ArcaneAudio = { play, cancel, match, reset, setPreferences };
  for (const type of ["pointerdown", "pointerup", "keydown", "click"]) {
    root.addEventListener(type, gesture, true);
  }
  root.addEventListener("arcane-preferences", event => setPreferences(event.detail));
  document.addEventListener("visibilitychange", visibility);
  root.addEventListener("pagehide", () => { away = true; visibility(); });
  root.addEventListener("pageshow", () => { away = false; visibility(); });
})(window);
