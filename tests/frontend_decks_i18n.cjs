/* Run against a local server with Playwright, as in frontend_catalog.cjs.
 * Set ARCANE_SCREENSHOTS to an existing directory for bilingual pairs. */
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { chromium } = require("playwright");
const base = process.env.ARCANE_URL || "http://localhost:9090";
const images = process.env.ARCANE_SCREENSHOTS;
const han = /\p{Script=Han}/u;

async function run() {
  const browser = await chromium.launch({executablePath: process.env.ARCANE_CHROME || undefined});
  try {
    const page = await browser.newPage({viewport:{width:1366, height:768}});
    const errors = [];
    page.on("pageerror", e => errors.push(String(e)));
    await page.route("**/*", r => r.request().url().startsWith(base + "/") ? r.continue() : r.abort());
    const shot = async name => {
      if (!images) return;
      await page.locator(".arcane-toast").waitFor({state:"hidden"});
      await page.screenshot({path:path.join(images, "decks-" + name + ".png")});
    };
    const language = async lang => {
      await page.locator("[data-open-settings]").click();
      await page.locator("select[name=language]").selectOption(lang);
      await page.locator(".arcane-settings [data-save]").click();
      await page.waitForSelector("html[lang='" + lang + "']");
    };
    const button = name => page.getByRole("button", {name, exact:true});
    const scan = async () => {
      const info = await page.evaluate(() => {
        const attrs = ["title","alt","aria-label","placeholder"];
        const nodes = [...document.querySelectorAll(attrs.map(a => "[" + a + "]").join(","))];
        const labels = nodes.filter(e => e.getClientRects().length)
          .flatMap(e => attrs.map(a => e.getAttribute(a))).join(" ");
        const clipped = [...document.querySelectorAll("button:not(.catalog-art),.catalog-card-name,.draft-row-name span,.saved-deck strong")]
          .filter(e => e.clientWidth && e.scrollWidth > e.clientWidth + 2).map(e => e.innerText);
        return {text: document.title + "\n" + document.body.innerText + "\n" + labels, clipped,
          overflow: document.documentElement.scrollWidth - innerWidth};
      });
      assert.deepEqual(info.clipped, []);
      assert.ok(info.overflow <= 0, "Document exceeds viewport by " + info.overflow);
      assert.doesNotMatch(info.text, han);
      assert.doesNotMatch(info.text, /undefined|\\[^\s]|\{(?:element|card|count)/);
    };
    let cloudBackup;
    await page.route("**/api/account/config", r => r.fulfill({json:{enabled:true}}));
    await page.route("**/api/account/decks", r => {
      if (r.request().method() === "PUT") {
        cloudBackup = r.request().postDataJSON();
        return r.fulfill({json:{}});
      }
      return r.fulfill({json:cloudBackup});
    });
    const editor = page.locator("#deck-editor input");
    const search = page.getByRole("searchbox");
    const saved = () => page.evaluate(() => window.ArcaneDecks.load().decks[0]);
    await page.goto(base + "/decks.html");
    await page.locator(".catalog-card").first().waitFor();
    const backups = page.locator(".deck-library > footer");
    await backups.getByText("从账号恢复备份").waitFor();
    assert.deepEqual(await backups.locator(":scope > *").allInnerTexts(),
      ["备份到本地", "从本地恢复备份", "备份到账号", "从账号恢复备份"]);
    assert.equal(await editor.inputValue(), "未命名卡组");
    await language("en");
    assert.equal(await editor.inputValue(), "Untitled Deck");
    await scan();
    await shot("collection");
    // Inspect every published card using only the public catalog controls.
    const review = await page.evaluate(async () => {
      const seen = new Set(), untranslated = [];
      const next = document.querySelector(".catalog-pagination button:last-child");
      do {
        for (const card of document.querySelectorAll(".catalog-card")) {
          const id = card.dataset.cardNumber;
          if (seen.has(id)) throw Error("Duplicate catalog card " + id);
          seen.add(id);
          card.dispatchEvent(new PointerEvent("pointerenter", {pointerType:"mouse"}));
          await Vue.nextTick();
          const detail = document.querySelector(".archive-inspector");
          const copy = [detail.innerText, card.innerText, card.querySelector(".catalog-art").ariaLabel,
            card.querySelector(".add-card").title, detail.querySelector("img").alt].join(" ");
          if (!copy.includes(id) || /\p{Script=Han}|\\|undefined/u.test(copy)) untranslated.push(id);
          card.dispatchEvent(new PointerEvent("pointerleave", {pointerType:"mouse"}));
        }
        if (next.disabled) break;
        next.click();
        await Vue.nextTick();
      } while (true);
      return {count:seen.size, untranslated};
    });
    assert.deepEqual(review.untranslated, []);
    assert.equal(review.count, Number(await page.locator(".catalog-heading small").innerText()));
    await page.keyboard.press("Escape");
    await button("All").click();
    await button("Validate & Save").click();
    assert.match(await page.getByRole("alert").innerText(), /No hero selected · Main Deck 0\/30 · Skill Pool 0\/10/);
    const card = page.locator('[data-card-number="1121001"]');
    await button("Companion").click();
    await page.getByLabel("Filter by element").selectOption("火");
    for (const term of ["1121001","火焰精灵","fIRe spRItE"]) {
      await search.fill(term);
      assert.equal((await card.locator(".catalog-card-name").innerText()).trim(), "Fire Sprite");
    }
    await search.fill("eLf");
    assert.equal(await card.count(), 1);
    await search.fill("fIRe spRItE");
    await card.locator(".add-card").click();
    await card.locator(".catalog-art").hover();
    assert.equal(await page.locator(".archive-inspector h2").innerText(), "Fire Sprite");
    await scan();
    await shot("inspect-en");
    await language("zh-CN");
    assert.equal(await search.inputValue(), "fIRe spRItE");
    assert.equal(await page.locator(".draft-row-name span").innerText(), "火焰精灵");
    await page.locator(".draft-row-name").hover();
    assert.equal(await page.locator(".archive-inspector h2").innerText(), "火焰精灵");
    await shot("inspect-zh");
    await language("en");
    await card.locator(".catalog-art").click();
    await page.getByRole("dialog", {name:"Fire Sprite"}).waitFor();
    await scan();
    await page.keyboard.press("Escape");
    await page.keyboard.press("Escape");
    await page.locator(".draft-row .mini-btn").click();
    await search.clear();
    await page.getByLabel("Filter by element").selectOption("");
    await button("All").click();

    await button("Preset Decks").click();
    await page.locator(".preconstructed-deck").first().waitFor();
    await scan();
    await shot("presets");
    const preset = page.locator(".preconstructed-deck").first();
    await preset.click();
    await editor.hover();
    assert.equal(await page.locator(".archive-inspector").count(), 0);
    const presetTitle = await editor.inputValue();
    assert.doesNotMatch(presetTitle, han);
    const validation = page.waitForRequest("**/api/deck/validate");
    await button("Validate & Save").click();
    const request = await validation;
    await page.locator(".tag-valid").waitFor();
    const record = await saved();
    assert.deepEqual(request.postDataJSON(), {deck_code:record.code});
    assert.ok(record.recipeId);
    assert.match(record.name, han);
    assert.equal(await page.locator(".saved-deck strong").innerText(), presetTitle);
    await scan();
    await shot("saved-en");
    await language("zh-CN");
    assert.equal(await editor.inputValue(), record.name);
    await editor.hover();
    await shot("saved-zh");
    await language("en");
    await page.reload();
    await page.locator(".catalog-card").first().waitFor();
    assert.equal(await editor.inputValue(), presetTitle);
    // Use a fake account API. Test the actual UI without changing any live backup.
    page.once("dialog", dialog => dialog.accept());
    await button("Back Up to Account").click();
    await page.getByText("Backed up to your account.", {exact:true}).waitFor();
    assert.equal(cloudBackup.decks[0].code, record.code);
    assert.equal(cloudBackup.decks[0].name, record.name);
    assert.deepEqual(Object.keys(cloudBackup.decks[0]).sort(), ["code","id","name","updatedAt"]);
    const local = page.waitForEvent("download");
    await button("Back Up to File").click();
    const backupPath = await (await local).path();
    const localBackup = JSON.parse(await fs.readFile(backupPath, "utf8"));
    assert.deepEqual(localBackup.decks[0], record);
    const file = page.waitForEvent("download");
    await button("Export Code").click();
    const download = await file;
    assert.equal(await fs.readFile(await download.path(), "utf8"), record.code);
    for (const width of [1100, 390, 360]) {
      await page.setViewportSize({width, height:800});
      await scan();
      await shot("width-" + width);
    }
    await page.setViewportSize({width:1366, height:768});
    const custom = "自定义 <b>标签</b> & {count}";
    await editor.fill(custom);
    await button("Save Draft").click();
    assert.equal((await saved()).recipeId, undefined);
    await language("zh-CN");
    await language("en");
    assert.equal(await editor.inputValue(), custom);
    assert.equal(await page.locator(".saved-deck strong").innerText(), custom);
    await button("Import Deck").click();
    const code = page.locator(".import-code");
    await code.fill("输入的内容");
    await button("Load Cards").click();
    assert.match(await page.locator(".arcane-dialog .notice-error").innerText(), /Hero \/\/ Main Deck \/\/ Skill Pool/);
    assert.equal(await code.inputValue(), "输入的内容");
    await code.fill(record.code);
    await button("Load Cards").click();
    assert.equal(await editor.inputValue(), "Imported Deck");
    await editor.hover();
    assert.equal(await page.locator(".archive-inspector").count(), 0);
    await button("Save Draft").click();
    assert.equal((await saved()).code, record.code);
    assert.equal((await saved()).recipeId, undefined);
    await page.keyboard.press("Escape");
    const beforeRestore = await page.evaluate(() => ArcaneDecks.load().decks);
    await button("Restore from Account").click();
    await page.getByText("Restored 1 deck to your library.", {exact:true}).waitFor();
    assert.equal(await page.locator(".saved-deck strong").last().innerText(), record.name);
    await page.getByLabel("Restore from File").setInputFiles(backupPath);
    await page.waitForFunction(n => document.querySelectorAll(".saved-deck").length === n + 2, beforeRestore.length);
    const afterRestore = await page.evaluate(() => ArcaneDecks.load().decks);
    assert.deepEqual(afterRestore.slice(0, beforeRestore.length), beforeRestore);
    assert.deepEqual(afterRestore.slice(-2).map(deck => deck.code), [record.code, record.code]);
    assert.equal(await page.locator(".saved-deck strong").last().innerText(), presetTitle);
    const missing = await browser.newPage();
    missing.on("pageerror", e => errors.push(String(e)));
    await missing.addInitScript(() =>
      localStorage.setItem("eraofarcane.preferences.v1", JSON.stringify({language:"en"})));
    await missing.route("**/*", r => {
      const url = r.request().url();
      return url.startsWith(base + "/") && !url.endsWith("/i18n/decks.js") ? r.continue() : r.abort();
    });
    await missing.goto(base + "/decks.html");
    await missing.locator(".catalog-card").first().waitFor();
    assert.equal(await missing.locator("#saved-decks h2").innerText(), "本地卡组");
    assert.doesNotMatch(await missing.locator(".catalog-card-name").first().innerText(), han);
    assert.doesNotMatch(await missing.locator("body").innerText(), /decks\.[a-z]|undefined/);
    await missing.close();
    assert.deepEqual(errors, []);
    console.log("Deck search, filters, settings, presets, local save, import/export, validation and responsive layout passed");
  } finally {
    await browser.close();
  }
}
run().catch(e => { console.error(e); process.exitCode = 1; });
