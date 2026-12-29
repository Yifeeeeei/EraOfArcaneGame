/* The selected language belongs to this browser, never to a seat or a match.
 * Always pass original strings into the display helpers. Never translate a
 * player's input or use a formatted value for a comparison, save or action. */
(function (root) {
  "use strict";
  const key = "eraofarcane.preferences.v1";
  const strings = new Map(), messages = new Map(), cards = new Map();
  const patterns = [], listeners = new Set();
  function stored() {
    try { return JSON.parse(root.localStorage.getItem(key))?.language; }
    catch { return "zh-CN"; }
  }
  const normalize = lang => lang === "en" ? "en" : "zh-CN";
  const initial = normalize(stored());
  const locale = root.Vue?.ref(initial) || { value: initial };
  const english = () => locale.value === "en";
  const originalTitle = root.document?.title;
  function updateDocument() {
    if (!root.document) return;
    root.document.documentElement.lang = locale.value;
    if (originalTitle) root.document.title = message(originalTitle);
  }
  function setLanguage(lang) {
    const next = normalize(lang);
    if (next === locale.value) return;
    locale.value = next;
    updateDocument();
    for (const fn of listeners) fn(next);
  }
  function subscribe(fn) {
    listeners.add(fn);
    return () => listeners.delete(fn);
  }
  function add(scope, entries) {
    for (const [id, entry] of Object.entries(entries)) {
      const [source, target] = entry;
      strings.set(scope + "." + id, entry);
      if (source && target && !messages.has(source)) messages.set(source, target);
    }
    updateDocument();
  }
  function format(template, args) {
    if (!args || typeof template !== "string") return template;
    return template.replace(/\{(\w+)(?:\|([^|{}]*)\|([^{}]*))?\}/g, (all, name, one, many) => {
      if (!Object.hasOwn(args, name)) return all;
      const value = args[name];
      return one === undefined ? String(value ?? "") : Number(value) === 1 ? one : many;
    });
  }
  function t(id, fallback, args) {
    const row = strings.get(id);
    return format(english() && row?.[0] === fallback && row[1] || fallback, args);
  }
  // Match complete, authored messages only. Parameters are never re-interpreted
  // as HTML or as format strings. Unknown protocol revisions use the original.
  function message(source, args) {
    if (!english() || !source || typeof source !== "string") return format(source, args);
    const value = messages.get(source);
    if (value) return format(value, args);
    for (const resolve of patterns) {
      const result = resolve(source);
      if (result != null) return result;
    }
    return format(source, args);
  }
  const references = new Map();
  function cardReference(name) {
    return english() && references.get(name) || name;
  }
  function addCards(entries) {
    for (const [id, fields] of Object.entries(entries)) {
      cards.set(id, fields);
      if (!fields.name) continue;
      const [source, target] = fields.name;
      references.set(source, references.has(source) && references.get(source) !== target ? null : target);
    }
  }
  function field(card, prop = "name", lang = locale.value) {
    if (!card) return "";
    if (card.hidden || card.is_hidden) return prop === "name" ? message("盖牌") : "";
    const source = card[prop] ?? "";
    if (lang !== "en" || !source) return source;
    if (prop === "description" && ["adventure-book", "adventure-c_boot", "adventure-m_lace"].includes(card.number) &&
        source.startsWith("重置") && references.has(source.slice(2))) return message(source);
    const pair = cards.get(String(card.number))?.[prop];
    return pair?.[0] === source && pair[1] || source;
  }
  function search(card, query) {
    const fold = s => String(s || "").toLowerCase().replace(/[’‘]/g, "'");
    return !card?.hidden && !card?.is_hidden &&
      [card?.number, card?.name, field(card, "name", "en")].some(v => fold(v).includes(fold(query)));
  }
  function tag(value, lang = locale.value) {
    return lang === "en" && value ? value.split("-").map(v => messages.get(v) || v).join(" · ") : value;
  }
  const element = value => english() && value === "无" ? "Arcane" : message(value);
  const deckName = deck => {
    if (!deck || !english()) return deck?.name;
    const official = root.ArcaneRecipes?.[deck.recipeId];
    return official && deck.name === official.savedName ? official.displayName : deck.name;
  };
  // Called only for seats identified by the room as computer-controlled.
  function botName(name, id) {
    if (!english() || !name) return name;
    const prefix = name.startsWith("AI · ") ? "AI · " : "";
    const bare = name.slice(prefix.length);
    const profiles = root.ArcaneOpponents || {};
    const pair = (id ? profiles[id] : Object.values(profiles).find(p => p.name?.[0] === bare))?.name;
    return pair && pair[0] === bare ? prefix + pair[1] : name;
  }
  function bot(profile, prop = "name") {
    const original = profile?.[prop];
    const pair = root.ArcaneOpponents?.[profile?.id]?.[prop];
    return english() && pair?.[0] === original && pair?.[1] || original || "";
  }
  function plainDescription(card) {
    const value = field(card, "description");
    return english() ? value.replace(/\\([火水气地光暗无攻威持血])/g, (_, icon) => " " + element(icon)) : value;
  }
  const helpers = { $botName:botName, $plainDescription:plainDescription, $t:t, $m:message, $refName:cardReference, $card:field, $tag:tag, $element:element, $en:english, $deck:deckName, $bot:bot };
  const api = {
    add, t, format, message, field, search, tag, element, addCards, cardReference, english, normalize,
    subscribe, setLanguage, get language() { return locale.value; },
    resolve(fn) { patterns.push(fn); },
    helpers, deckName, bot, botName,
    install(app) { Object.assign(app.config.globalProperties, helpers); },
  };
  root.ArcaneI18n = api;
  if (typeof module !== "undefined") module.exports = api;
  updateDocument();
  root.addEventListener?.("storage", e => {
    if (e.key === key || e.key === null) setLanguage(stored());
  });
  root.addEventListener?.("pageshow", e => { if (e.persisted) setLanguage(stored()); });
})(globalThis);
