// Local account fixtures. Exercise the real preferences form, storage and login DOM.
const { chromium } = require("playwright");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const base = new URL(process.env.ARCANE_URL || "http://127.0.0.1:9090");
assert.ok(["127.0.0.1", "localhost", "[::1]"].includes(base.hostname));

async function run() {
  const data = await fetch(new URL("/api/cards", base));
  assert.ok(data.ok);
  const cards = await data.json();
  const snapshot = JSON.parse(fs.readFileSync(path.join(__dirname, "../data/supported_card_infos.json"), "utf8"));
  assert.equal(Object.keys(cards).length, snapshot.length);
  for (const card of snapshot) {
    for (const key of ["number", "name", "description", "quote", "version_name"]) {
      assert.equal(cards[card.number][key] || "", card[key] || "", card.number + "." + key);
    }
  }
  console.log("PASS local API matches all " + snapshot.length + " printed cards");

  const browser = await chromium.launch({executablePath: process.env.ARCANE_CHROME || undefined});
  try {
    const context = await browser.newContext({viewport:{width:1366, height:768}});
    context.setDefaultTimeout(8000);
    const errors = [];
    context.on("page", page => page.on("pageerror", e => errors.push(e.message)));
    await context.route("**/*", route => new URL(route.request().url()).origin === base.origin
      ? route.continue() : route.abort());
    await context.route("**/api/account/**", route => {
      const name = new URL(route.request().url()).pathname.split("/").pop();
      if (name === "me") return route.fulfill({json:{
        username:"LocalAccount", guest:false, matches:[{room:"6801", match_id:"example", status:"interrupted"}],
      }});
      if (name === "login") return route.fulfill({status:401, json:{error:"账号或密码错误"}});
      return route.fulfill({json:{}});
    });
    const page = await context.newPage();
    await page.goto(base.href, {waitUntil:"domcontentloaded"});
    await page.locator(".lobby-account").waitFor();
    assert.equal(await page.locator("html").getAttribute("lang"), "zh-CN");
    assert.ok(await page.locator(".hall-title .eyebrow").isVisible());
    const initial = await page.evaluate(() => {
      window.otherEvents = 0;
      addEventListener("arcane-preferences", () => window.otherEvents++);
      return ArcaneUI.preferences();
    });
    await page.locator("[data-open-settings]").click();
    await page.locator("[name=language]").selectOption("en");
    await page.locator("[data-save]").click();
    assert.deepEqual(await page.evaluate(() => ArcaneUI.preferences()), {...initial, language:"en"});
    assert.equal(await page.evaluate(() => window.otherEvents), 0);
    await page.reload({waitUntil:"domcontentloaded"});
    await page.locator(".mode-choices").waitFor();
    for (const selector of [".site-header .brand", ".hall-title"]) {
      assert.equal((await page.locator(selector).innerText()).match(/era of arcane/gi)?.length, 1);
    }
    assert.equal(await page.locator(".mode-copy small:visible").count(), 0);
    await page.locator(".lobby-account").click();
    await page.waitForURL("**/login.html");
    assert.equal(await page.title(), "Era of Arcane · Sign In");
    await page.locator("[name=username]").fill("LocalAccount");
    await page.locator("[name=password]").fill("simulation");
    await page.locator("[value=login]").click();
    await page.getByText("Incorrect username or password.").waitFor();

    const other = await context.newPage();
    await other.goto(new URL("/decks.html", base).href, {waitUntil:"domcontentloaded"});
    await other.evaluate(() => ArcaneUI.save({...ArcaneUI.preferences(), language:"zh-CN"}));
    await page.getByText("账号或密码错误").waitFor();
    assert.equal(await page.locator("[name=username]").inputValue(), "LocalAccount");
    await other.evaluate(() => ArcaneUI.save({...ArcaneUI.preferences(), language:"en"}));
    await page.getByText("Incorrect username or password.").waitFor();

    await page.route("**/js/i18n.js", route => route.abort());
    await page.goto(base.href, {waitUntil:"domcontentloaded"});
    await page.locator(".lobby-account").waitFor();
    assert.equal(await page.locator("html").getAttribute("lang"), "zh-CN");
    assert.equal(await page.locator("[data-open-settings]").getAttribute("aria-label"), "界面设置");
    assert.deepEqual(errors, []);
    console.log("PASS language-only save, reload, mock logout, login rejection, cross-tab preferences and missing module");
  } finally {
    await browser.close();
  }
}

run().catch(error => { console.error(error); process.exitCode = 1; });
