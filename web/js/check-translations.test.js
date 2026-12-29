const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const {audit} = require("../../scripts/check-translations.cjs");

function read(file) {
  return fs.readFileSync(path.join(__dirname, "../..", file), "utf8");
}

test("all shipped catalogue, keyword and special-card fields are reviewed", () => {
  const {totals, issues} = audit();
  assert.deepEqual(issues, []);
  assert.equal(totals.cards.complete, JSON.parse(read("data/supported_card_infos.json")).length);
  assert.equal(totals.keywords.complete, JSON.parse(read("data/card_keyword_glossary.json")).length);
  assert.ok(totals.special.complete > 0);
});

test("a source update reports only its own additions, edits, gaps and removals", () => {
  // Simulate a future catalogue entirely in memory. Real files stay untouched.
  const {issues} = audit(file => {
    const source = read(file);
    if (file === "data/supported_card_infos.json") {
      const cards = JSON.parse(source);
      const moonlight = cards.find(card => card.number === "3521013");
      moonlight.description += "修订";
      moonlight.quote = "新增引言";
      cards.push({number:"9999999", name:"新增卡牌"});
      return JSON.stringify(cards.filter(card => card.number !== "3511010"));
    }
    if (file === "data/card_keyword_glossary.json") {
      const keys = JSON.parse(source);
      keys.find(key => key.id === "K05").text += "新版";
      return JSON.stringify(keys);
    }
    return source;
  });
  assert.deepEqual(issues.map(row => [row.kind, row.id, row.field].filter(Boolean).join(".")).sort(), [
    "added.9999999", "changed.3521013.description", "changed.K05.text", "missing.3521013.quote", "orphan.3511010",
  ]);
});

test("number, icon, escape, sign and placeholder issues are distinct from a wording change", () => {
  const sourceText = "获得+1\\威和2\\水{card}";
  const {issues} = audit(file => {
    const source = read(file);
    if (file === "data/supported_card_infos.json") {
      return JSON.stringify([...JSON.parse(source), {number:"9999999", name:"新牌", description:sourceText}]);
    }
    if (file === "web/i18n/items.js") {
      const card = {name:["新牌", "New Card"], description:[sourceText, "未译 −1\\威, 3\\水, 4\\火, \\? {other}"]};
      return source + "\nwindow.ArcaneI18n.addCards(" + JSON.stringify({"9999999":card}) + ");";
    }
    return source;
  });
  assert.deepEqual(issues.map(i => i.kind).sort(), ["escape", "han", "icons", "numbers", "placeholders", "quantity", "sign"]);
});
