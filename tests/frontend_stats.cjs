// Run against local Compose only. Never add synthetic matches to the player's library.
const { chromium } = require("playwright");
const assert = require("node:assert/strict");
const origin = "http://localhost:8080";
(async () => {
  const browser = await chromium.launch({ executablePath: process.env.ARCANE_CHROME || undefined });
  try {
    const page = await browser.newPage({ viewport: { width: 1350, height: 900 } });
    page.setDefaultTimeout(8000);
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.message));
    const session = page.request;
    assert.equal((await session.get(origin + "/api/stats")).status(), 401);
    assert.equal(
      (await session.post(origin + "/api/account/guest", { headers: { Origin: origin }, data: {} })).status(),
      200,
    );
    await page.goto(origin + "/");
    await page.getByRole("link", { name: "环境统计" }).first().click();
    await page.locator(".cutoff").waitFor();
    assert.equal((await session.get(origin + "/api/stats?username=other")).status(), 400);
    const sample = await page.evaluate(() => document.querySelector(".cutoff").innerText);
    assert(sample.includes("UTC"));
    // Exercise formatting and navigation with a synthetic response even on an empty server.
    const rows = ["4311003", "3321002", "1021001", "1021002"].map((key, i) => ({
      key,
      games: 32 - i * 3,
      seats: 32 - i * 3,
      share: [40, 36.3, 32.5, 28.8][i],
      win: [56.3, 55.2, 46.2, 52.2][i],
      low: i === 1 ? ["useWin"] : [],
      metrics: {
        use: [100, 58.6, 53.8, 56.5][i],
        hand: [null, null, 100, 100][i],
        learn: i === 1 ? 100 : null,
        useWin: [100, 58.8, 50, 61.5][i],
        full: i === 1 ? 100 : 50,
        first: 3.2,
        mean: 1.2,
      },
    }));
    let args;
    await page.route("**/api/stats?*", (r) => {
      args = new URL(r.request().url()).searchParams;
      return r.fulfill({
        json: {
          games: 40,
          seats: 80,
          win: 50,
          minimum: 10,
          warning: 30,
          through: "2026-01-10",
          profiles: {},
          versions: ["legacy", "1.0"],
          rows,
        },
      });
    });
    await page.getByText("应用筛选").click();
    await page.locator("tbody .card").first().waitFor();
    assert.equal(await page.locator("tbody tr").count(), 4);
    if (process.env.STATS_PREVIEW) {
      await page.evaluate(() => {
        const note = document.createElement("strong");
        note.textContent = "演示数据 · 非真实战绩";
        note.style.color = "#f1c27a";
        document.querySelector(".heading").append(note);
      });
      await page.waitForFunction(() =>
        Array.from(document.querySelectorAll("tbody img")).every((img) => img.complete),
      );
      await page.screenshot({ path: process.env.STATS_PREVIEW, fullPage: true });
    }
    await page.locator(".tabs button").filter({ hasText: "技能" }).click();
    assert.equal(await page.locator("tbody tr").count(), 1);
    assert.equal(await page.locator("tbody tr .warn").count(), 2);
    await page.locator(".card").first().click();
    await page.locator(".clause").waitFor();
    await page.locator(".scope").filter({ hasText: "己方携带" }).waitFor();
    assert.equal(args.get("card"), "own:3321002");
    await page.locator(".add").click();
    await page.getByLabel("条件类型").last().selectOption("enemy");
    await page.getByLabel("选择卡牌").last().fill("4311003");
    await page.getByLabel("分析方式").selectOption("opponent");
    await page.getByText("应用筛选").click();
    await page.locator("th").filter({ hasText: "己方胜率" }).waitFor();
    assert.deepEqual(args.getAll("card"), ["own:3321002", "enemy:4311003"]);
    assert.equal(args.get("group"), "opponent");
    await page.locator("tbody .card").nth(2).click();
    await page.locator("th").filter({ hasText: "携带胜率" }).waitFor();
    assert.deepEqual(args.getAll("card"), ["own:3321002", "enemy:4311003", "enemy:1021001"]);
    await page.getByLabel("分析方式").selectOption("copies");
    await page.getByText("应用筛选").click();
    await page.locator("tbody .card").first().waitFor({ state: "hidden" });
    await page
      .locator("select")
      .filter({ has: page.locator('option[value="first"]') })
      .selectOption("first");
    await page.getByLabel("平衡版本").selectOption("1.0");
    await page.getByText("应用筛选").click();
    await page.locator(".scope").filter({ hasText: "1.0" }).waitFor();
    assert(!/1\.0 张|first 张/.test(await page.locator(".scope").innerText()));
    await page.getByLabel("统计视角").selectOption("vsbot");
    await page.getByLabel("对方 AI 来源").selectOption("external");
    await page.getByLabel("外部策略名").fill("Codex-test");
    await page.getByText("应用筛选").click();
    await page.locator(".scope").filter({ hasText: "codex-test" }).waitFor();
    assert.equal(args.get("source"), "external");
    assert.equal(args.get("profile"), "Codex-test");
    await page.getByLabel("统计视角").selectOption("pvp");
    await page.getByText("应用筛选").click();
    await page.locator(".scope").filter({ hasText: "纯真人对战" }).waitFor();
    assert(!args.get("profile") && !args.get("source"));
    await page.setViewportSize({ width: 390, height: 840 });
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    assert.deepEqual(errors, []);
    console.log("PASS stats guest, privacy, filters, ranking, matchup, narrow layout");
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
