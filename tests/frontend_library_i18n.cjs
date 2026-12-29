/* Run against a local web/server build. Synthetic cloud and historical data
 * stay in this browser context; the real collection comes from /api/cards. */
const assert = require("node:assert/strict");
const { gzipSync, gunzipSync } = require("node:zlib");
const { chromium } = require("playwright");
const { recorder } = require("../web/js/replays.js");

const base = process.env.ARCANE_URL || "http://localhost:9090";
const viewport = {width: 1366, height: 768};
const mobile = {width: 390, height: 844};
const hero = {number:"4311003", name:"掌门 穆伶", type:"人物", category:"气", current_life:3};
function oldRecording(team = false) {
  const grid = () => Array.from({length:3}, () => Array(3).fill(null));
  function seat(player_name, index) {
    const units = grid();
    const card = {...hero, instance_id:"hero-" + index};
    units[1][1] = card;
    return {player_name, player_id:index, team:index >> 1, hero:card, units, terrain:grid(), skills:Array(5).fill(null),
      equipment:Array(5).fill(null), elements:{"气":3}, hand:[], skill_pool:[], graveyard:[], exile:[]};
  }
  const frame = {game_id:"0123", mode:"1v1", current_turn:0, winner:-1,
    you:seat("测试玩家", 0), opponent:seat("火", 1), pending_spell:null};
  if (team) {
    frame.mode = "2v2";
    frame.active_team = 0;
    frame.players = ["测试玩家", "火", "Aster", "Cinder"].map(seat);
    frame.opponent = frame.players[2];
  }
  const slot = team ? -1 : 0;
  const record = recorder();
  record.snapshot({...frame, revision:1, phase:"mulligan", turn_number:0},slot);
  record.snapshot({...frame, revision:2, phase:"main", turn_number:1},slot);
  record.snapshot({...frame, revision:3, phase:"game_over", turn_number:1, winner:0},slot);
  const file = record.finish({room:"0123", slot, type:team ? "2v2" : "单人", result:team ? "对局结束" : "胜利"});
  delete file.meta.seatOrder;
  return gzipSync(JSON.stringify({kind:"eraofarcane-replay", version:1, ...file}));
}
(async () => {
  const browser = await chromium.launch({executablePath:process.env.ARCANE_CHROME || undefined});
  try {
    const page = await browser.newPage({viewport});
    page.setDefaultTimeout(8000);
    const errors = [], sockets = [];
    page.on("pageerror", error => errors.push(error.message));
    page.on("websocket", socket => sockets.push(socket.url()));
    await page.route(/^https:\/\/(?!localhost|127\.0\.0\.1)/, route => route.abort());
    await page.addInitScript(() => localStorage.setItem("eraofarcane.preferences.v1", '{"language":"en"}'));
    const language = lang => page.evaluate(v => ArcaneI18n.setLanguage(v), lang);
    const text = selector => page.locator(selector).innerText();
    const fits = async () => {
      await page.setViewportSize(mobile);
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "page overflow " + page.url());
      await page.setViewportSize(viewport);
    };
    await page.goto(base + "/card-test.html");
    await page.locator(".selected-card").waitFor();
    assert.equal(await page.title(), "Card Workbench");
    assert.doesNotMatch(await text(".lab"), /[\u3400-\u9fff]/);
    await page.locator("[data-testid=run-ui-self-test]").click();
    assert.match(await text(".test-result.pass"), /passed for \d+ cards/);
    const untranslated = await page.evaluate(async () => {
      const failures = [];
      for (const row of document.querySelectorAll(".card-row")) {
        row.click();
        await Vue.nextTick();
        const detail = document.querySelector(".selected-card");
        const text = detail.textContent + detail.querySelector("img").alt;
        if (/[\u3400-\u9fff\\]/.test(text)) failures.push(row.dataset.cardNumber);
      }
      return failures;
    });
    assert.deepEqual(untranslated, [], "untranslated workbench text or unrendered icons");
    const search = page.locator(".search");
    for (const query of ["MASTER MU LING", "掌门 穆伶", hero.number]) {
      await search.fill(query);
      assert.equal(await page.locator(".card-row").count(), 1);
      assert.equal(await text(".row-name"), "Master Mu Ling");
    }
    await page.locator(".card-row").click();
    const deck = await page.locator(".deck-code").inputValue();
    await fits();
    await language("zh-CN");
    assert.equal(await text(".selected-card h2"), hero.name);
    assert.match(await text(".test-result.pass"), /通过检查/);
    assert.equal(await page.locator(".deck-code").inputValue(), deck);
    await language("en");
    assert.equal(await text(".selected-card h2"), "Master Mu Ling");
    assert.match(await text(".selected-card"), /Casting Range/);
    assert.doesNotMatch(await text(".selected-card"), /[\u3400-\u9fff]/);
    await search.fill("3001001");
    await page.locator(".card-row").click();
    assert.match(await text(".selected-card"), /Ruinous Ray/);
    assert.match(await text(".selected-card"), /Cast Cost/);
    console.log("PASS workbench labels, English and Chinese search, self-test and deck preservation");

    let stats, signedOut = true, empty = false;
    await page.route("**/api/stats?*", route => {
      stats = new URL(route.request().url()).searchParams;
      if (signedOut) return route.fulfill({status:401, json:{error:"请先登录"}});
      return route.fulfill({json:{
        games:40, seats:80, win:50, minimum:10, warning:30, through:"2026-01-10",
        profiles:{"royal-fire-aggro-v1":"快攻火 · 维兰德"}, versions:["legacy", "1.0"],
        rows:empty ? [] : [hero.number, "3001001"].map(key => ({key, games:20, seats:20, share:25, win:60, metrics:{}})),
      }});
    });
    await page.goto(base + "/stats.html");
    assert.match(await text("[role=alert]"), /Please sign in first/);
    signedOut = false;
    empty = true;
    await page.locator(".run").click();
    assert.match(await text(".empty"), /10 distinct published matches/);
    empty = false;
    await page.locator(".run").click();
    await page.locator("tbody .card").first().waitFor();
    await page.locator(".cutoff").waitFor();
    assert.doesNotMatch(await text("main"), /[\u3400-\u9fff]/);
    assert.match(await text(".cutoff"), /Jan 10, 2026/);
    assert.equal(stats.get("side"), "pvp");
    await page.locator(".title input").fill("掌门 穆伶");
    assert.equal(await page.locator("tbody .card").count(), 1);
    await page.locator(".title input").fill("master mu ling");
    await page.locator("tbody .card").first().click();
    await page.waitForFunction(() => document.querySelector('.scope')?.innerText.includes('Master Mu Ling'));
    assert.equal(stats.get("card"), "own:" + hero.number);
    await fits();
    await language("zh-CN");
    assert.match(await text(".scope"), /己方携带 掌门 穆伶/);
    const filter = page.locator(".clause input").first();
    assert.equal(await filter.inputValue(), hero.name + " · " + hero.number);
    await filter.fill("掌门 穆伶");
    assert.match(await text(".cutoff"), /2026-01-10/);
    await page.locator(".run").click();
    await page.waitForFunction(() => !document.querySelector(".run").disabled);
    assert.equal(stats.get("card"), "own:" + hero.number);
    await language("en");
    assert.equal(await filter.inputValue(), "掌门 穆伶", "typed search text must stay unchanged");
    await page.locator(".fields select").nth(4).selectOption("bot");
    await page.locator(".fields select").nth(5).selectOption("builtin");
    await page.locator(".fields select").nth(6).selectOption("royal-fire-aggro-v1");
    await page.locator(".run").click();
    await page.waitForFunction(() => !document.querySelector(".run").disabled);
    assert.match(await text(".scope"), /Fire Rush/);
    assert.equal(stats.get("profile"), "royal-fire-aggro-v1");
    console.log("PASS stats filter IDs, live summary, profile labels and UTC cutoff");

    let replay;
    signedOut = true;
    await page.route("**/api/account/config", route => route.fulfill({json:{replays:true}}));
    await page.route("**/api/account/me", route => route.fulfill({json:{username:"test"}}));
    await page.route("**/api/account/replays?*", route => {
      replay = new URL(route.request().url()).searchParams;
      if (signedOut) return route.fulfill({status:401, json:{error:"请先登录"}});
      return route.fulfill({json:{more:false, records:[{
        id:"cloud-1", room:"0123", at:Date.UTC(2026,0,10), slot:0, bytes:2354,
        type:"单人", result:"胜利", players:["测试玩家", "火"], turns:1, steps:3,
        hero_ids:[hero.number,hero.number], heroes:[hero.name,hero.name],
      }]}});
    });
    await page.goto(base + "/replays.html");
    await page.getByRole("link", {name:"Sign in"}).waitFor();
    assert.match(await text("main"), /Sign in to view your match history/);
    signedOut = false;
    await page.reload();
    await page.locator(".archive-entry").waitFor();
    assert.match(await text(".archive-entry"), /1 turn · 3 steps/);
    assert.match(await text(".archive-entry"), /测试玩家 \(You\) vs\. 火/);
    assert.match(await text(".archive-entry"), /Master Mu Ling/);
    await page.locator(".archive-filter select").selectOption({label:"Victory"});
    await page.locator(".archive-entry").waitFor();
    assert.equal(replay.get("result"), "胜利");
    await fits();
    await language("zh-CN");
    assert.equal(await text(".archive-entry strong"), "胜利");
    await language("en");
    const file = page.locator("input[type=file]");
    await file.setInputFiles({name:"broken.arcane", mimeType:"application/gzip", buffer:Buffer.from("invalid")});
    await page.locator("[role=alert]").waitFor();
    assert.match(await text("[role=alert]"), /damaged/);
    await file.setInputFiles({name:"old.arcane", mimeType:"application/gzip", buffer:oldRecording()});
    await page.locator("[role=status]").waitFor();
    assert.match(await text(".archive-entry"), /Replay View/);
    assert.match(await text(".archive-entry"), /Solo/);
    assert.match(await text(".archive-entry"), /Victory/);
    await page.getByRole("button", {name:"Export", exact:true}).click();
    const download = page.waitForEvent("download");
    await page.getByRole("button", {name:"Confirm Export"}).click();
    const data = await download;
    assert.match(data.suggestedFilename(), /Era of Arcane-0123-/);
    const exported = JSON.parse(gunzipSync(require("node:fs").readFileSync(await data.path())));
    assert.deepEqual(exported.meta.players, ["测试玩家","火"]);
    assert.equal(exported.meta.result, "胜利");
    assert.equal(exported.meta.type, "单人");
    assert.deepEqual(exported.tape, JSON.parse(gunzipSync(oldRecording())).tape);
    await page.getByRole("link", {name:"Watch Replay"}).click();
    const turns = page.locator(".playback-bar select").first();
    await turns.locator("option").nth(2).waitFor({state:"attached"});
    assert.deepEqual(await turns.locator("option").allTextContents(), ["Opening Hand","Turn 1","End of Match"]);
    await turns.selectOption("1");
    assert.match(await text(".playback-count"), /2 \/ 3/);
    await language("zh-CN");
    assert.equal(await turns.inputValue(), "1");
    assert.match(await text(".playback-count"), /2 \/ 3/);
    assert.equal(await turns.locator("option").nth(1).innerText(), "回合 1");
    await language("en");
    assert.equal(await turns.inputValue(), "1");
    assert.equal(await turns.locator("option").nth(1).innerText(), "Turn 1");
    await page.setViewportSize(mobile);
    await page.locator(".playback-bar a").click();
    await file.setInputFiles({name:"team.arcane", mimeType:"application/gzip", buffer:oldRecording(true)});
    await page.locator("[role=status]").waitFor();
    const team = page.locator(".archive-entry").filter({hasText:"2v2"});
    assert.match(await team.innerText(), /Spectator View/);
    await team.getByRole("link", {name:"Watch Replay"}).click();
    await turns.selectOption("1");
    const seat = page.locator('.team-board-tabs button[data-owner-id="1"]');
    await seat.click();
    assert.equal(await seat.getAttribute("aria-pressed"), "true");
    assert.equal(await seat.locator(".seat-tab-name").innerText(), "火");
    for (const locale of ["zh-CN", "en"]) {
      await language(locale);
      assert.equal(await seat.getAttribute("aria-pressed"), "true");
      assert.equal(await turns.inputValue(), "1");
      assert.equal(await seat.locator(".seat-tab-name").innerText(), "火");
    }
    assert.deepEqual(errors, []);
    assert.deepEqual(sockets, []);
    console.log("PASS cloud filters, old local replay import/export, unchanged tape and playback position");
  } finally {
    await browser.close();
  }
})().catch(error => {console.error(error); process.exitCode = 1;});

