/* Run with Playwright and a local Go server, as in frontend_solo.cjs.
 * Exercise the actual workbench controls and validate the decks in the rules engine. */
const assert = require("node:assert/strict");
const { chromium } = require("playwright");
const base = process.env.ARCANE_URL || "http://localhost:9090";

async function run() {
  const browser = await chromium.launch({ executablePath: process.env.ARCANE_CHROME || undefined });
  try {
    const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
    const errors = [];
    page.on("pageerror", err => errors.push(String(err)));
    // No external network or image downloads are needed to test the catalog.
    await page.route("https://raw.githubusercontent.com/**", route => route.abort());
    await page.goto(base + "/card-test.html");
    await page.locator(".card-row").first().waitFor();
    await page.getByTestId("run-ui-self-test").click();
    const result = page.getByTestId("ui-self-test-result");
    assert.match(await result.getAttribute("class"), /pass/, await result.textContent());
    const decks = await page.locator(".card-row").evaluateAll(async rows => {
      const decks = [];
      for (const row of rows) {
        row.click();
        await window.Vue.nextTick();
        if (!row.classList.contains("active")) throw Error("Selection failed " + row.dataset.cardNumber);
        decks.push([row.dataset.cardNumber, document.querySelector(".deck-code").value]);
      }
      return decks;
    });
    const failures = [];
    for (const [number, deck_code] of decks) {
      const res = await fetch(base + "/api/deck/validate", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ deck_code }),
      });
      const body = await res.json();
      if (!res.ok || !body.valid || body.main_count !== 30 || body.skill_count !== 10) {
        failures.push([number, body.error || body]);
      }
    }
    assert.equal(failures.length, 0, JSON.stringify(failures.slice(0, 10)));
    console.log("Validated workbench selections and decks", decks.length);
    await page.route("**/api/account/config", route => route.fulfill({ json: { enabled: true } }));
    await page.goto(base + "/decks.html");
    await page.locator(".catalog-card").first().waitFor();
    const backups = page.locator(".deck-library > footer");
    await backups.getByText("从账号恢复备份").waitFor();
    assert.deepEqual(await backups.locator(":scope > *").allInnerTexts(),
      ["备份到本地", "从本地恢复备份", "备份到账号", "从账号恢复备份"]);
    assert.equal(Number(await page.locator(".catalog-heading small").textContent()), decks.length);
    const first = () => page.locator(".catalog-card").first().getAttribute("data-card-number");
    const original = await first();
    await page.locator(".catalog-grid").evaluate(el => { el.scrollTop = el.scrollHeight; });
    await page.getByRole("button", { name: "下一页" }).click();
    assert.notEqual(await first(), original);
    await page.waitForFunction(() => document.querySelector(".catalog-grid").scrollTop === 0);
    await page.getByRole("button", { name: "伙伴", exact: true }).click();
    const card = page.locator(".catalog-card:has(.add-card:enabled)").first();
    const id = await card.getAttribute("data-card-number");
    const preview = page.locator(".archive-inspector");
    const full = page.locator(".full-card-dialog");
    const art = card.locator(".catalog-art");
    const title = await art.locator("img").getAttribute("alt");
    await art.hover();
    assert.equal(await preview.locator("h2").innerText(), title);
    assert.equal(await preview.locator("button").count(), 0);
    await page.getByRole("searchbox").hover();
    assert.equal(await preview.count(), 0);
    await art.click();
    assert.equal(await full.locator("img").getAttribute("alt"), title);
    assert.equal(await preview.count(), 0);
    assert.ok(await full.locator(".dialog-close").evaluate(el => el === document.activeElement));
    await page.keyboard.press("Escape");
    assert.equal(await full.count(), 0);
    assert.ok(await art.evaluate(el => el === document.activeElement));
    await page.keyboard.press("Enter");
    await full.waitFor();
    await page.locator(".arcane-dialog-backdrop").click({position:{x:5,y:5}});
    assert.equal(await full.count(), 0);
    await card.locator(".add-card").click();
    assert.equal(await full.count(), 0);
    assert.equal(await page.locator(".deck-elements span").innerText(), "1");
    await page.getByRole("searchbox").fill(id);
    assert.equal(await first(), id);
    assert.equal(await page.locator(".catalog-card").count(), 1);
    const row = page.locator(".draft-row-name");
    await row.hover();
    assert.equal(await preview.locator("h2").innerText(), title);
    await page.getByRole("searchbox").hover();
    assert.equal(await preview.count(), 0);
    for (const button of ["left", "right"]) {
      await row.click({button});
      assert.equal(await full.locator("img").getAttribute("alt"), title);
      await full.locator(".dialog-close").click();
    }
    await page.locator(".draft-row .mini-btn").click();
    assert.equal(await full.count(), 0);
    assert.equal(await page.locator(".deck-elements").count(), 0);
    const touch = await browser.newPage({viewport:{width:390,height:844}, hasTouch:true, isMobile:true});
    await touch.route("https://**", r => r.abort());
    await touch.goto(base + "/decks.html");
    await touch.locator(".catalog-art").first().tap();
    await touch.locator(".full-card-dialog .dialog-close").tap();
    assert.equal(await touch.locator(".archive-inspector,.full-card-dialog").count(), 0);
    await touch.close();
    for (const path of ["/decks.html", "/card-test.html"]) {
      await page.setViewportSize({ width: 360, height: 800 });
      await page.goto(base + path);
      await page.locator(".catalog-card, .card-row").first().waitFor();
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), path);
    }
    await page.goto(base + "/decks.html");
    await page.getByRole("button", { name: "预组卡组", exact: true }).click();
    const picker = page.getByRole("dialog", { name: "预组卡组" });
    const category = name => picker.getByRole("button", { name, exact: true });
    assert.equal(await category("新手入门").getAttribute("aria-pressed"), "true");
    await category("全部").click();
    const published = require("../web/assets/preconstructed-decks.json").decks;
    const presets = picker.locator(".preconstructed-deck");
    const rendered = await presets.evaluateAll(rows => rows.map(row => [
      row.getAttribute("aria-label"),
      row.querySelectorAll(".preconstructed-rating .lit").length,
      row.querySelector(".preconstructed-guide").textContent,
    ]));
    assert.deepEqual(rendered.sort(), published.map(r => [
      "载入编辑 " + r.name + " · " + r.version.join(" / "), r.stars, r.guide,
    ]).sort());
    assert.ok(await picker.evaluate(el => el.scrollWidth <= el.clientWidth));
    await category("巫师大会").click();
    const winner = presets.filter({ hasText: "原火焚天" });
    assert.match(await winner.innerText(), /冠军 超科/);
    assert.match(await presets.filter({ hasText: "森之回响" }).innerText(), /亚军 亦非/);
    await winner.click();
    assert.match(await page.getByLabel("卡组名称").inputValue(), /第二届巫师大会冠军-超科-原火焚天/);
    const hero = page.locator(".draft-hero");
    await hero.hover();
    assert.equal(await preview.locator("h2").innerText(), await hero.innerText());
    await hero.click();
    assert.equal(await full.locator("img").getAttribute("alt"), await hero.innerText());
    await page.keyboard.press("Escape");
    assert.deepEqual(errors, []);
    console.log("Catalog paging, deck editing, presets, filters and mobile width passed");
  } finally {
    await browser.close();
  }
}
run().catch(err => { console.error(err); process.exitCode = 1; });
