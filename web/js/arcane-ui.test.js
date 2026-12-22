const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const key = "eraofarcane.preferences.v1";
const script = fs.readFileSync(path.join(__dirname, "arcane-ui.js"), "utf8");

function openTab(stored = {}) {
  const storage = new Map([[key, JSON.stringify(stored)]]);
  const listeners = {};
  const events = [];
  const mixes = [];
  const page = {
    localStorage: {
      getItem: name => storage.get(name),
      setItem: (name, value) => storage.set(name, value),
    },
    document: {
      documentElement: { classList: { toggle() {} }, dataset: {} },
      addEventListener() {},
    },
    ArcaneAudio: { setPreferences: p => mixes.push(p) },
    addEventListener: (type, fn) => { listeners[type] = fn; },
    dispatchEvent: event => events.push(event),
    CustomEvent: class {
      constructor(type, { detail }) {
        this.type = type;
        this.detail = detail;
      }
    },
  };
  page.window = page;
  vm.runInNewContext(script, page);
  return { ui: page.ArcaneUI, storage, listeners, events, mixes };
}

test("legacy preferences keep existing settings and gain a valid mix", () => {
  const { ui, storage } = openTab({ manualTriggerOrder: true });
  const p = ui.preferences();
  assert.equal(p.manualTriggerOrder, true);
  assert.equal(p.muted, false);
  assert.equal(p.musicVolume, 35);
  assert.equal(p.sfxVolume, 72);
  storage.set(key, JSON.stringify({ musicVolume: -1, sfxVolume: 101 }));
  assert.equal(ui.preferences().musicVolume, 0);
  assert.equal(ui.preferences().sfxVolume, 100);
  storage.set(key, JSON.stringify({ muted: "false", musicVolume: null, sfxVolume: 7.7 }));
  assert.equal(ui.preferences().muted, false);
  assert.equal(ui.preferences().musicVolume, 35);
  assert.equal(ui.preferences().sfxVolume, 8);
});

test("low-resolution backups default on and toggling them leaves gameplay alone", () => {
  const { ui, events } = openTab({ manualTriggerOrder: true });
  assert.equal(ui.preferences().cardPreviews, true);
  assert.equal(ui.save({ ...ui.preferences(), cardPreviews: false }), true);
  assert.equal(ui.preferences().cardPreviews, false);
  assert.equal(ui.preferences().manualTriggerOrder, true);
  assert.equal(events.length, 0);
});

test("audio-only saves keep zero volume and are distinguishable from gameplay changes", () => {
  const { ui, events } = openTab();
  assert.equal(ui.save({ ...ui.preferences(), musicVolume: 0, sfxVolume: 0 }), true);
  assert.equal(ui.preferences().musicVolume, 0);
  assert.equal(events[0].type, "arcane-preferences");
  assert.equal(events[0].detail.sfxVolume, 0);
  assert.equal(events[0].audioOnly, true);
  ui.save({ ...ui.preferences(), muted: true });
  assert.equal(events[1].audioOnly, true);
  ui.save({ ...ui.preferences(), musicVolume: 10, manualTriggerOrder: true });
  assert.equal(events[2].audioOnly, false);
});

test("another tab can update or reset the mix without emitting a local save", () => {
  const { storage, listeners, events, mixes } = openTab();
  storage.set(key, JSON.stringify({ muted: true, musicVolume: 12 }));
  listeners.storage({ key: "unrelated" });
  assert.equal(mixes.length, 0);
  listeners.storage({ key });
  assert.equal(mixes[0].muted, true);
  assert.equal(mixes[0].musicVolume, 12);
  storage.clear();
  listeners.storage({ key: null });
  assert.equal(mixes[1].muted, false);
  assert.equal(mixes[1].musicVolume, 35);
  assert.equal(events.length, 0);
});
