#!/usr/bin/env node
/* Read-only. Compare the shipped Chinese catalogue with each reviewed
 * [source, English] pair. Never fetch or update cards, artwork or resources.
 *   node scripts/check-translations.cjs [--json]
 */
"use strict";
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const root = path.resolve(__dirname, "..");
const readLocal = file => fs.readFileSync(path.join(root, file), "utf8");
const fields = ["name", "description", "quote"];
const icons = /\\[血攻威持火水地气光暗无]/gu;
const han = /[\p{Script=Han}，。！？；：、【】（）《》]/u;
const args = /\{[A-Za-z_]\w*\}|%[sdv]/g;

function audit(read = readLocal) {
  const issues = [], reordered = [];
  const originals = new Map(), translated = new Map();
  const report = (kind, id, field, details) => issues.push({kind, id, field, ...details});
  function register(map, id, entry) {
    if (map.has(id)) report("duplicate", id, null, {file:entry.file});
    map.set(id, entry);
  }
  function original(group, file, id, row) {
    const values = {};
    for (const key of group === "keywords" ? ["name", "text"] : fields) {
      if (row[key]) values[key] = row[key];
    }
    if (!id || !values.name) throw new Error(file + " 缺少编号或名称 " + (id || ""));
    register(originals, id, {group, file, values});
  }

  const catalogue = "data/supported_card_infos.json";
  const glossary = "data/card_keyword_glossary.json";
  for (const card of JSON.parse(read(catalogue))) original("cards", catalogue, card.number, card);
  for (const tag of JSON.parse(read(glossary))) original("keywords", glossary, tag.id, tag);

  // Special cards exist only in a tutorial or an adventure battle. The Go
  // sources supply their printed fields, including literal relic triggers.
  const lesson = "server/game/tutorial_fire.go";
  const tutorial = {};
  for (const [, key, value] of read(lesson).matchAll(/\bsix\.(Number|Name|Description|Quote)\s*=\s*(".*")/g)) {
    tutorial[key.toLowerCase()] = JSON.parse(value);
  }
  original("special", lesson, tutorial.number, tutorial);

  const adventure = "server/game/adventure.go";
  const battle = read(adventure);
  const dynamic = /\brelic\(id,\s*"([^"]+)"\s*\+\s*card\.Card\.Name/.exec(battle);
  if (!dynamic) throw new Error(adventure + " 未找到重置技能的动态说明，请复查生成方式");
  const triggers = new Map();
  for (const [, id, description] of battle.matchAll(/\brelic\("([^"]+)",\s*"([^"]+)"/g)) {
    triggers.set(id, description);
  }
  const command = /\badd\("command",\s*"([^"]+)",\s*"([^"]+)"/.exec(battle);
  if (!command) throw new Error(adventure + " 未找到军令卡，请复查生成方式");
  original("special", adventure, "adventure-command", {name:command[1], description:command[2]});
  const content = "server/adventure/content";
  for (const file of fs.readdirSync(path.join(root, content)).filter(f => f.endsWith(".json"))) {
    const source = content + "/" + file;
    const book = JSON.parse(read(source));
    for (const [id, node] of Object.entries(book.nodes || {})) {
      original("special", source, "adventure-" + id, {name:node.enemy, description:node.description});
    }
    for (const [id, relic] of Object.entries(book.relics || {})) {
      original("special", source, "adventure-" + id, {name:relic.name, description:triggers.get(id)});
    }
  }
  for (const file of [adventure, "server/game/adventure_encounters.go"]) {
    for (const [, id, body] of read(file).matchAll(/Number:\s*"(adventure-[^"]+)"([^}]+)/g)) {
      const card = {};
      for (const [, key, value] of body.matchAll(/(Name|Description|Quote):\s*("(?:[^"\\]|\\.)*")/g)) {
        card[key.toLowerCase()] = JSON.parse(value);
      }
      original("special", file, id, card);
    }
  }

  let readyCard;
  // Only collect translation registrations. No browser, game, user data or
  // update script is loaded. The local resource files are trusted project code.
  for (const module of ["items", "skills", "companions", "keywords", "tutorial", "adventure"]) {
    const file = "web/i18n/" + module + ".js";
    const bundle = {
      addCards(entries) {
        for (const [id, values] of Object.entries(entries)) register(translated, id, {file, values});
      },
      add(scope, entries) {
        if (scope === "adventure") readyCard = entries.readyCard;
        if (scope !== "keywords") return;
        const ids = new Set(Object.keys(entries).map(key => key.replace(/Help$/, "")));
        for (const id of ids) register(translated, id, {
          file, values:{name:entries[id], text:entries[id + "Help"]},
        });
      },
      resolve() {},
    };
    const source = read(file);
    // A repeated key in the same literal would otherwise be overwritten
    // before registration and a later edit could silently mask an old one.
    const keys = new Set();
    for (const [, key] of source.matchAll(/^\s*"?(\d{7}|[A-Z]\d{2}(?:Help)?)"?\s*:/gm)) {
      if (keys.has(key)) report("duplicate", key, null, {file});
      keys.add(key);
    }
    vm.runInNewContext(source, {window:{ArcaneI18n:bundle}}, {filename:file});
  }

  function compare(id, field, source, pair) {
    if (!Array.isArray(pair) || pair.length !== 2 || typeof pair[0] !== "string") {
      report("missing", id, field, {source});
      return;
    }
    const [reviewed, target] = pair;
    if (source !== reviewed) report("changed", id, field, {reviewed, source});
    if (typeof target !== "string" || !target.trim()) {
      report("missing", id, field, {source});
      return;
    }
    // Compare with the reviewed text. A Chinese edit is a separate review
    // item and should never silently update the approved English translation.
    const checkTokens = (kind, pattern, ordered = false) => {
      const expected = reviewed.match(pattern) || [], actual = target.match(pattern) || [];
      const sameOrder = expected.join() === actual.join();
      if (ordered ? !sameOrder : expected.slice().sort().join() !== actual.slice().sort().join()) {
        report(kind, id, field, {expected, actual, target});
      } else if (kind === "numbers" && !sameOrder) reordered.push(id + "." + field);
    };
    // "Deal 2 damage to 1 unit" may reorder the numbers. Icon order matters.
    checkTokens("numbers", /\d+(?:\.\d+)?/g);
    // A decrease may be written as "costs 1 less" without a minus sign.
    // Flag opposite signs when both texts give an explicit signed delta.
    const deltas = s => [...s.matchAll(/([+−-])(\d+)/g)].map(([,sign,n]) => (sign === "+" ? "+" : "-") + n);
    const sourceDeltas = deltas(reviewed), targetDeltas = deltas(target);
    if (targetDeltas.some(token => !sourceDeltas.includes(token) &&
      sourceDeltas.includes((token[0] === "+" ? "-" : "+") + token.slice(1)))) {
      report("sign", id, field, {expected:sourceDeltas, actual:targetDeltas, target});
    }
    checkTokens("icons", icons, true);
    const quantities = s => [...s.matchAll(/(?:(\d+)(?:点)?)?(\\[血攻威持火水地气光暗无])/gu)];
    const originalIcons = quantities(reviewed);
    for (const [i, [, amount, icon]] of quantities(target).entries()) {
      const original = originalIcons[i];
      if (amount && original?.[1] && original[2] === icon && original[1] !== amount) {
        report("quantity", id, field, {icon, expected:original[1], actual:amount, target});
      }
    }
    checkTokens("placeholders", args);
    const plain = target.replace(icons, "");
    if (plain.includes("\\")) report("escape", id, field, {target});
    if (han.test(plain)) report("han", id, field, {target});
  }

  // The three readying relics share one parameterized runtime description.
  compare("adventure.readyCard", "description", dynamic[1] + "{card}", readyCard);
  const totals = {};
  for (const [id, {group, values}] of originals) {
    const counts = totals[group] ??= {entries:0, complete:0, fields:0, reviewed:0};
    counts.entries++;
    counts.fields += Object.keys(values).length;
    const row = translated.get(id);
    if (!row) {
      report("added", id, null, {source:values});
      continue;
    }
    const before = issues.length;
    for (const [field, source] of Object.entries(values)) {
      const previous = issues.length;
      compare(id, field, source, row.values?.[field]);
      if (previous === issues.length) counts.reviewed++;
    }
    for (const [field, pair] of Object.entries(row.values || {})) {
      if (pair !== undefined && !Object.hasOwn(values, field)) report("orphan", id, field, {pair});
    }
    if (before === issues.length) counts.complete++;
  }
  for (const [id, row] of translated) {
    if (!originals.has(id)) report("orphan", id, null, {file:row.file});
  }
  return {totals, issues, reordered};
}

const labels = {
  cards:"卡牌", keywords:"关键词", special:"教程与冒险专用牌",
  added:"新增待译", changed:"源文变更待审", missing:"缺失", orphan:"孤立",
  duplicate:"重复", numbers:"数字异常", icons:"图标异常", placeholders:"占位符异常",
  sign:"增减号异常", quantity:"图标数值异常", escape:"转义异常", han:"残留中文",
};

function print(result) {
  for (const [group, row] of Object.entries(result.totals)) {
    console.log(labels[group] + " " + row.complete + "/" + row.entries +
      "，已校对字段 " + row.reviewed + "/" + row.fields);
  }
  for (const {kind, id, field, ...details} of result.issues) {
    console.log("[" + labels[kind] + "] " + id + (field ? "." + field : "") + " " + JSON.stringify(details));
  }
  if (result.reordered.length) console.log("数值与次数相同，仅顺序不同 " + result.reordered.join("、"));
  console.log("待处理 " + result.issues.length + " 项");
}

if (require.main === module) {
  try {
    const result = audit();
    if (process.argv.includes("--json")) console.log(JSON.stringify(result, null, 2));
    else print(result);
    if (result.issues.length) process.exitCode = 1;
  } catch (error) {
    console.error(error);
    process.exitCode = 2;
  }
}
module.exports = {audit};
