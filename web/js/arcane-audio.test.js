const { test } = require("node:test");
const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const { join } = require("node:path");
const vm = require("node:vm");

const source = readFileSync(join(__dirname, "arcane-audio.js"), "utf8");
const flush = () => new Promise(resolve => setImmediate(resolve));

function mixer() {
  const handlers = {}, requests = [], starts = [];
  const document = {
    currentScript: { dataset: {} }, hidden: false,
    addEventListener(type, fn) { handlers[type] = fn; },
  };
  const prefs = { musicVolume: 35, sfxVolume: 72, muted: false };
  class AudioContext {
    state = "running";
    currentTime = 0;
    async suspend() { this.state = "suspended"; }
    async resume() { this.state = "running"; }
    async decodeAudioData(id) { return { id, duration: 87 }; }
    createGain() {
      return { connect() {}, gain: {
        cancelAndHoldAtTime() {}, cancelScheduledValues() {}, setTargetAtTime() {},
        setValueAtTime() {}, linearRampToValueAtTime() {},
      } };
    }
    createBufferSource() {
      return {
        connect() {},
        start() { starts.push(this); },
        stop(time) { this.stopTime = time; },
      };
    }
  }
  const window = { addEventListener: document.addEventListener, AudioContext,
    ArcaneUI: { preferences: () => prefs } };
  // Complete requests out of order to simulate late decodes and lost connections.
  function fetch(path, { signal }) {
    const id = path.split("/").pop().split(".")[0];
    return new Promise(resolve => {
      requests.push({ id, signal, finish: () => resolve({ ok: true, arrayBuffer: () => id }) });
    });
  }
  vm.runInNewContext(source, { window, document, fetch, performance, AbortController });
  return {
    ...window.ArcaneAudio, prefs, requests, starts,
    click: handlers.pointerdown,
    hide(hidden) { document.hidden = hidden; handlers.visibilitychange(); },
    ids: () => starts.map(s => s.buffer.id),
    requested: () => requests.map(r => r.id),
    async finish() {
      for (const r of requests) r.finish();
      await flush();
    },
  };
}
const board = hp => ({ phase: "main", you: { hero: { current_life: hp } } });

test("waits for a gesture, skips stale cues and discards superseded arrangements", async () => {
  const h = mixer();
  h.match(board(6));
  await h.play("turn");
  assert.deepEqual(h.requested(), []);
  h.click();
  h.match(board(2));
  h.match(board(3));
  assert.deepEqual(h.requested(), ["duel", "knight"]);
  assert.ok(h.requests[0].signal.aborted);
  await h.finish();
  h.match({ ...board(2), red_moon_active: true });
  h.match(board(2));
  await h.finish();
  assert.ok(h.requests[2].signal.aborted);
  assert.deepEqual(h.ids(), ["knight"]);
  h.match({ mode: "2v2", phase: "main", players: [
    { defeated: true, hero: { current_life: 1 } }, { hero: { current_life: 5 } },
  ] });
  await h.finish();
  assert.deepEqual(h.ids(), ["knight", "duel"]);
});

test("a canceled cast shares the recording with its release without leaking pending audio", async () => {
  const h = mixer();
  h.click();
  h.play("legend-dawn", { group: "cast", duration: 1.1 });
  h.cancel("cast");
  h.play("legend-dawn", { offset: 1.1 });
  await h.finish();
  assert.deepEqual(h.requested(), ["legend-dawn"]);
  assert.deepEqual(h.ids(), ["legend-dawn"]);
  h.play("prompt", { delay: 180 });
  h.hide(true);
  await h.play("draw");
  h.hide(false);
  await h.finish();
  assert.deepEqual(h.ids(), ["legend-dawn"]);
  assert.ok(h.starts[0].stopTime < 0.03);
});

test("no queued effects after mute or disconnect, and no repeated opening on reconnect", async () => {
  const h = mixer(), initial = { phase: "mulligan" };
  h.click();
  h.match(initial);
  h.setPreferences({ ...h.prefs, muted: true });
  h.play("draw");
  await h.finish();
  assert.deepEqual(h.ids(), []);
  h.setPreferences(h.prefs);
  h.play("turn");
  h.reset();
  h.match(initial);
  await h.finish();
  assert.deepEqual(h.ids(), ["duel"]);
  assert.equal(h.requested().filter(id => id === "shuffle").length, 1);
});

test("a result plays once for participants only, never on reconnect or return from background", async () => {
  const over = { phase: "game_over" };
  for (const [kind, previous] of [["win", null], ["draw", board(5)], ["spectator", board(4)]]) {
    const h = mixer();
    h.click();
    h.match(over, kind, previous);
    assert.deepEqual(h.requested(), []);
  }
  const h = mixer();
  h.click();
  h.match(over, "win", board(2));
  h.match(over, "win", over);
  await h.finish();
  assert.deepEqual(h.ids(), ["victory"]);
  h.starts[0].onended();
  h.setPreferences(h.prefs);
  h.hide(true);
  h.hide(false);
  assert.deepEqual(h.requested(), ["victory"]);
});
