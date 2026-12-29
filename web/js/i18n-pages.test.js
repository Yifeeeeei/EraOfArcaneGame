const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const root = path.resolve(__dirname, "..");
const read = file => fs.readFileSync(path.join(root, file), "utf8");
const pages = ["index", "login", "decks", "game", "adventure", "stats", "replays", "card-test"];
const han = /\p{Script=Han}/u;
function boot(name, missing) {
  const html = read(name + ".html");
  const context = {document:{title:html.match(/<title>([^<]+)<\/title>/)[1], documentElement:{}}};
  context.window = context;
  for (const [,file] of html.matchAll(/<script src="((?:js\/i18n|i18n\/[\w-]+)\.js)"/g)) {
    const uri = new URL(file, "arcane://client/" + name + ".html");
    assert.equal(uri.href, "arcane://client/" + file);
    if (file !== missing) vm.runInNewContext(read(file), context, {filename:file});
  }
  return {html, i:context.ArcaneI18n, doc:context.document};
}

test("page dictionaries resolve named labels at local static and Electron paths", () => {
  for (const name of pages) {
    const {i, html, doc} = boot(name);
    const original = doc.title;
    i.setLanguage("en");
    assert.equal(doc.documentElement.lang, "en");
    assert.doesNotMatch(doc.title, han, name);
    for (const [,key, source] of html.matchAll(/\$t\('([^']+)',\s*'([^']+)'/g)) {
      assert.doesNotMatch(i.t(key, source), han, name + " " + key);
    }
    for (const [,source] of html.matchAll(/\$m\('([^']+)'/g)) {
      assert.doesNotMatch(i.message(source), han, name + " " + source);
    }
    i.setLanguage("zh-CN");
    assert.equal(doc.title, original);
  }
});

test("a failed script falls back to the Chinese source without exposing hidden cards", () => {
  for (const name of pages) {
    const {i} = boot(name, "js/i18n.js");
    const app = {config:{globalProperties:{}}};
    i.install(app);
    const h = app.config.globalProperties;
    assert.equal(h.$t("missing", "选择 {n} 张", {n:2}), "选择 2 张");
    assert.equal(h.$card({hidden:true,get name(){throw Error("private");}}), "盖牌");
  }
  const {i} = boot("game", "i18n/skills.js");
  i.setLanguage("en");
  assert.equal(i.field({number:"3511010",name:"破晓"}), "破晓");
  assert.equal(i.t("battle.keepHand", "保留手牌"), "Keep Hand");
});

test("AI seat labels require their profile and original spelling", () => {
  const {i} = boot("index");
  const name = "AI · 幻梦水 · 沃尔波特（强化）";
  i.setLanguage("en");
  assert.doesNotMatch(i.botName(name, "royal-dream-water-v1"), han);
  assert.equal(i.botName(name, "external"), name);
  assert.equal(i.botName("玩家自定", "royal-dream-water-v1"), "玩家自定");
  assert.equal(i.deckName({name:"幻梦水 · 王权纷争"}), "幻梦水 · 王权纷争");
  i.setLanguage("zh-CN");
  assert.equal(i.botName(name, "royal-dream-water-v1"), name);
});

test("choice and timer labels are display-only and use the original event values", () => {
  const {i} = boot("game");
  const context = {ArcaneI18n:i};
  vm.runInNewContext(read("js/board-choices.js"), context);
  const candidate = Object.freeze({zone:"choice",instance_id:"gain_life",name:"额外获得+1血"});
  const prompt = "供奉之炬:选择要移出游戏的火焰法术";
  const event = Object.freeze({type:"pending_action",data:{prompt,candidates:[candidate]}});
  const snapshot = Object.freeze({pending_action:event.data});
  const before = JSON.stringify(event);
  for (const lang of ["zh-CN", "en", "zh-CN"]) {
    i.setLanguage(lang);
    const choice = context.ArcaneBoardChoices.describe(candidate, {}, null);
    assert.equal(choice.candidate, candidate);
    for (const s of [choice.label, i.message(event.data.prompt), i.message(snapshot.pending_action.prompt),
        i.message("席位 1 · 断线超时"), i.message("正在自动重连（2/5）")]) {
      assert.equal(han.test(s), lang === "zh-CN", s);
    }
  }
  assert.equal(JSON.stringify(event), before);
});
