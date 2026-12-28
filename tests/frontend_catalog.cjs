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
    await page.goto(base + "/decks.html");
    await page.locator(".catalog-card").first().waitFor();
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
    await card.locator(".add-card").click();
    assert.equal(await page.locator(".deck-elements span").innerText(), "1");
    await page.getByRole("searchbox").fill(id);
    assert.equal(await first(), id);
    assert.equal(await page.locator(".catalog-card").count(), 1);
    await page.locator(".draft-row .mini-btn").click();
    assert.equal(await page.locator(".deck-elements").count(), 0);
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
    assert.deepEqual(errors, []);
    console.log("Catalog paging, deck editing, presets, filters and mobile width passed");
  } finally {
    await browser.close();
  }
}
run().catch(err => { console.error(err); process.exitCode = 1; });
