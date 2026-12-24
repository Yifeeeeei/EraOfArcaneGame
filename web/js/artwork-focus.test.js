const { test } = require("node:test");
const assert = require("node:assert/strict");
const vm = require("node:vm");
const fs = require("node:fs");
const path = require("node:path");

function loadUI(browser = {}) {
  const observed = new Set();
  const sandbox = {
    localStorage: { getItem: () => null },
    document: {
      documentElement: { classList: { toggle() {} }, dataset: {} },
      addEventListener() {},
    },
    addEventListener() {},
    ResizeObserver: class {
      observe(img) {
        observed.add(img);
      }
      unobserve(img) {
        observed.delete(img);
      }
    },
  };
  Object.assign(sandbox, browser);
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  for (const file of ["../assets/card-art-index.js", "arcane-ui.js"])
    vm.runInContext(
      fs.readFileSync(path.join(__dirname, file), "utf8"),
      sandbox,
    );
  return { ...sandbox, observed };
}

test("every supported original has one bounded, reviewed focal point", () => {
  const { ArcaneArtworkIndex: art, ArcaneArtworkFocusIndex: focus } = loadUI();
  const cards = JSON.parse(
    fs.readFileSync(
      path.join(__dirname, "../../data/supported_card_infos.json"),
      "utf8",
    ),
  );
  assert.deepEqual(
    Object.keys(focus).sort(),
    cards.map((c) => c.number).sort(),
  );
  assert.deepEqual(Object.keys(art).sort(), Object.keys(focus).sort());
  for (const point of Object.values(focus)) {
    assert.equal(point.length, 2);
    assert.ok(point.every((n) => Number.isFinite(n) && n >= 0 && n <= 100));
  }
});

test("crop centers the original-image focal point and clamps at its edges", () => {
  const { ArcaneUI: ui } = loadUI();
  const position = (...args) =>
    ui
      .artFocusPosition(...args)
      .split(" ")
      .map(parseFloat);
  assert.ok(
    Math.abs(position([50, 25], 1000, 1000, 400, 100)[1] - 100 / 6) < 1e-10,
  );
  assert.deepEqual(position([50, 5], 1000, 1000, 400, 100), [50, 0]);
  assert.deepEqual(position([50, 95], 1000, 1000, 400, 100), [50, 100]);
  assert.deepEqual(position([50, 50], 1000, 1000, 400, 100), [50, 50]);
  assert.ok(
    Math.abs(position([25, 50], 1000, 1000, 100, 400)[0] - 100 / 6) < 1e-10,
  );
  assert.equal(ui.artFocusPosition([50, 25], 0, 0, 400, 100), "50% 40%");
  // A low lizard head, unlike most faces, must move the crop downwards.
  assert.ok(position([29, 57], 1254, 1254, 220, 60)[1] > 50);
});

const preview = "/assets/card-previews/";
const lowArt = preview + "drawings/1021001.webp";
const lowFace = preview + "output/1021001.webp";
const remote = "https://raw.githubusercontent.com/Yifeeeeei/ArcaneImages/main/";
const missing = "/images/card-back.svg";
const card = {
  number: "1021001", type: "伙伴",
  output_path: "output\\基础包\\伙伴\\无\\1021001.jpg",
};
const drawing = "drawings/基础包/基础包-伙伴/1021001.webp";
const face = "output/基础包/伙伴/无/1021001.jpg";

function imageNode(attrs) {
  const properties = {};
  const classes = new Set();
  const listeners = new Set();
  return {
    src: attrs.src,
    tagName: "IMG", isConnected: true, complete: false,
    dataset: {
      artwork: attrs["data-artwork"],
      artFocusX: attrs["data-art-focus-x"],
      artFocusY: attrs["data-art-focus-y"],
    },
    naturalWidth: 1254, naturalHeight: 1254, clientWidth: 220, clientHeight: 60,
    classList: { add: name => classes.add(name), remove: name => classes.delete(name) },
    style: {
      setProperty(k, v) { properties[k] = v; },
      removeProperty(k) { delete properties[k]; },
    },
    classes, properties,
    hasAttribute(k) { return this[k] != null; },
    removeAttribute(k) { delete this[k]; },
    getAttribute(k) { return this[k]; },
    setAttribute(k, v) { this[k] = v; },
    addEventListener(type, fn) { if (type === "load") listeners.add(fn); },
    removeEventListener(type, fn) { if (type === "load") listeners.delete(fn); },
    load() {
      const event = { target: this };
      attrs.onLoad?.(event);
      listeners.forEach(fn => fn(event));
    },
  };
}

test("hidden and adventure cards never request indexed or printed assets", () => {
  const { ArcaneUI: ui } = loadUI();
  for (const hidden of [{ hidden: true }, { is_hidden: true }]) {
    const attrs = ui.artAttrs({ ...card, ...hidden });
    for (const key of ["data-artwork", "data-art-focus-y", "data-art-type"])
      assert.equal(attrs[key], null);
    assert.ok(!("data-card-src" in attrs));
    assert.equal(attrs.src, "/assets/card-back.png");
    const img = imageNode(attrs);
    ui.imageError({ target: img });
    assert.equal(img.src, missing);
  }
  assert.equal(ui.artwork({ ...card, number: "adventure-bridge" }), "/assets/adventure/shadow.webp");
});

test("a release uses the same pinned base for originals and both fallback images", () => {
  const base = "/cards/" + "a".repeat(40) + "/";
  const { ArcaneUI: ui } = loadUI({ ArcaneArtBase: base });
  assert.equal(ui.image(card), base + face);
  const img = imageNode(ui.artAttrs(card));
  assert.equal(img.src, base + drawing);
  ui.imageError({target:img});
  assert.equal(img.src, base + "previews/drawings/1021001.webp");
  ui.imageError({target:img});
  assert.equal(img.src, base + "previews/output/1021001.webp");
});

test("prefer GitHub art, keep local drawing focused, then crop only the local print", () => {
  const { ArcaneUI: ui, observed } = loadUI();
  const attrs = ui.artAttrs(card);
  assert.equal(ui.artwork(card), remote + drawing);
  assert.equal(attrs.src, remote + drawing);
  const img = imageNode(attrs);
  img.load();
  assert.ok(observed.has(img));
  assert.ok(img.properties["--art-position"]);
  attrs.onVnodeUnmounted({ el: img });
  assert.ok(!observed.has(img));
  ui.imageError({ target: img });
  assert.equal(img.src, lowArt);
  assert.equal(img["data-art-fallback"], undefined);
  img.load();
  assert.ok(observed.has(img));
  assert.ok(img.properties["--art-position"]);
  for (const [src, fallback] of [
    [lowFace, "true"], [missing, "missing"], [missing, "missing"],
  ]) {
    ui.imageError({ target: img });
    assert.ok(!observed.has(img));
    assert.equal(img.properties["--art-position"], undefined);
    assert.equal(img["data-art-fallback"], fallback);
    assert.equal(img.src, src);
  }
  img.load();
  assert.ok(img.classes.has("image-unavailable"));
  // A cached painting in the same slot must clear the previous fallback.
  img.src = attrs.src;
  img.load();
  assert.ok(!img.classes.has("image-unavailable"));
  assert.equal(img["data-art-fallback"], undefined);
  assert.ok(img.properties["--art-position"]);
  assert.ok(observed.has(img));
  const effectAttrs = ui.artAttrs({ number: "1021001" }, false);
  assert.ok(!("onVnodeUnmounted" in effectAttrs));
  const effect = imageNode(effectAttrs);
  effect.load();
  assert.ok(!observed.has(effect));
  ui.imageError({ target: effect });
  assert.equal(effect.src, lowArt);
});

test("full-card views stay uncropped and slots without an art index crop prints", () => {
  const { ArcaneUI: ui } = loadUI();
  const img = imageNode({ src: ui.image(card) });
  assert.equal(img.src, remote + face);
  ui.imageError({ target: img });
  assert.equal(img.src, lowFace);
  assert.equal(img["data-art-fallback"], undefined);
  ui.imageError({ target: img });
  assert.equal(img.src, missing);
  img.src = remote + face;
  img.load();
  assert.ok(!img.classes.has("image-unavailable"));
  const attrs = ui.artAttrs({ output_path: card.output_path });
  assert.equal(attrs.src, remote + face);
  assert.equal(attrs["data-art-fallback"], "true");
  const slot = imageNode(attrs);
  slot.setAttribute("data-art-fallback", "missing");
  slot.load();
  assert.equal(slot["data-art-fallback"], "true");
});

test("every numbered GitHub drawing and face maps to its own WebP preview", () => {
  const { ArcaneUI: ui } = loadUI();
  const cards = JSON.parse(fs.readFileSync(
    path.join(__dirname, "../../data/supported_card_infos.json"), "utf8",
  ));
  for (const c of cards) {
    const art = imageNode(ui.artAttrs(c));
    const face = imageNode({ src: ui.image(c) });
    ui.imageError({ target: art });
    ui.imageError({ target: face });
    assert.equal(art.src, preview + "drawings/" + c.number + ".webp");
    assert.equal(face.src, preview + "output/" + c.number + ".webp");
  }
});

function loadTimedUI() {
  let mutate, intersect;
  let enabled = true;
  const lazy = new Set();
  const timers = new Set();
  const { ArcaneUI: ui, document } = loadUI({
    localStorage: { getItem: () => JSON.stringify({ cardPreviews: enabled }) },
    MutationObserver: class {
      constructor(fn) { mutate = fn; }
      observe() {}
    },
    IntersectionObserver: class {
      constructor(fn) { intersect = fn; }
      observe(img) { lazy.add(img); }
      unobserve(img) { lazy.delete(img); }
    },
    setTimeout(fn, ms) {
      assert.equal(ms, 4500);
      const callback = () => { timers.delete(callback); fn(); };
      timers.add(callback);
      return callback;
    },
    clearTimeout(fn) { timers.delete(fn); },
  });
  return {
    ui, intersect, lazy, timers,
    mount(...images) {
      document.images = images;
      mutate([{ type: "childList", addedNodes: images, removedNodes: [] }]);
    },
    change: target => mutate([{ type: "attributes", target }]),
    toggle(value) { enabled = value; ui.apply(); },
    pending() {
      assert.equal(timers.size, 1);
      return [...timers][0];
    },
  };
}

test("slow images time out only while mounted and waiting for the same visible request", () => {
  const { ui, mount, change, pending, timers, lazy, intersect } = loadTimedUI();
  const img = imageNode(ui.artAttrs(card));
  mount(img);
  const oldTimer = pending();
  img.src = ui.image({ ...card, hidden: true });
  change(img);
  assert.equal(timers.size, 0);
  oldTimer();
  assert.equal(img.src, "/assets/card-back.png");
  img.src = ui.artwork(card);
  change(img);
  oldTimer();
  ui.imageError({ target: img, type: "error" });
  assert.equal(img.src, remote + drawing);
  pending()();
  assert.equal(img.src, lowArt);
  change(img);
  assert.equal(timers.size, 0);

  const detail = imageNode({ src: ui.image(card) });
  detail.loading = "lazy";
  change(detail);
  assert.ok(lazy.has(detail));
  assert.equal(timers.size, 0);
  intersect([{ target: detail, isIntersecting: true }]);
  assert.ok(!lazy.has(detail));
  pending()();
  assert.equal(detail.src, lowFace);
  assert.equal(detail["data-art-fallback"], undefined);
  for (const status of [{ complete: true }, { isConnected: false }]) {
    const img = imageNode(ui.artAttrs(card));
    change(img);
    Object.assign(img, status);
    pending()();
    assert.equal(img.src, remote + drawing);
  }
});

test("disabling previews stops waiting and retries existing fallbacks without revealing hidden cards", () => {
  const { ui, mount, change, timers, toggle } = loadTimedUI();
  const art = imageNode(ui.artAttrs(card));
  const reused = imageNode(ui.artAttrs(card));
  const detail = imageNode({ src: ui.image(card) });
  mount(art, reused, detail);
  assert.equal(timers.size, 3);
  ui.imageError({ target: art });
  ui.imageError({ target: art });
  assert.equal(art.src, lowFace);
  ui.imageError({ target: reused });
  reused.src = ui.image({ ...card, hidden: true });
  assert.equal(timers.size, 1);
  toggle(false);
  assert.equal(timers.size, 0);
  assert.equal(art.src, remote + drawing);
  assert.equal(art["data-art-fallback"], undefined);
  assert.equal(reused.src, "/assets/card-back.png");
  change(art);
  assert.equal(timers.size, 0);
  ui.imageError({ target: art });
  ui.imageError({ target: detail });
  assert.equal(art.src, missing);
  assert.equal(detail.src, missing);
  ui.apply();
  assert.equal(art.src, missing);
  toggle(true);
  assert.equal(art.src, remote + drawing);
  assert.equal(detail.src, remote + face);
  assert.equal(reused.src, "/assets/card-back.png");
  ui.imageError({ target: detail });
  assert.equal(detail.src, lowFace);
});
