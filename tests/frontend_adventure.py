"""Exercise three independent journeys and restore the original lantern save.
Only the unlocked difficulty fixture substitutes a completed run. All other
checks use the normal API and socket. Run against a local test save directory.
"""
import asyncio
import os
from playwright.async_api import async_playwright
from frontend_match import BASE, state, commit


async def check_unlocked_difficulty(page, failed, intro, started):
    """Replay a victory locally, without unlocking or modifying a server save."""
    path = await page.evaluate("ArcaneAdventure.journey.path.map(row => row[0])")
    progress = {**failed["book"], "wins": 1, "endings": ["spent"], "visited": path}
    won = {
        **failed, "stage": "won", "node": path[-1], "route": path, "choices": [],
        "last": {**failed["last"], "node": path[-1], "result": "win", "life": 2, "turns": 5},
        "relics": ["clasp", "scabbard"],
    }
    actions = []
    starts = []

    async def replay(route):
        data = route.request.post_data_json
        action = data["action"]
        actions.append(action)
        if action == "start":
            starts.append(data.get("hard"))
        snapshot = {"load": won, "prepare": intro, "start": started}[action]
        await route.fulfill(json={"state": {
            **snapshot, "book": {**progress, "runs": snapshot["book"]["runs"]},
            "hard": data["hard"] if action == "start" else previous_hard,
        }})

    await page.route("**/api/adventure", replay)
    try:
        normal = page.locator(".difficulty input[value=normal]")
        ember = page.locator(".difficulty input[value=ember]")
        for previous_hard in (False, True):
            actions.clear()
            starts.clear()
            await page.reload(wait_until="domcontentloaded")
            if not previous_hard:
                report = page.get_by_role("region", name="旅程回顾")
                await report.wait_for()
                assert await report.locator("dt").all_text_contents() == ["终战", "路线", "遗物"]
                assert "5 回合" in await report.locator(".report-battle").inner_text()
                route = await page.evaluate("ids => ids.map(id => ArcaneAdventure.nodes[id].name)", path)
                assert await report.locator(".report-route span").all_text_contents() == route
                await report.locator(".relic").last.click()
                assert await page.locator("#reward[open] .relic-rule").inner_text()
                assert not await page.locator("#reward[open] [data-adventure-claim]").count()
                await page.keyboard.press("Escape")
                await report.get_by_role("button", name="回看牌组与行囊").click()
                await page.locator("#camp[open] .card-name").first.wait_for()
                await page.keyboard.press("Escape")
            await page.click("[data-adventure-restart]")
            await page.wait_for_selector("[data-adventure-start]")
            assert await (ember if previous_hard else normal).is_checked()
            # Repeated changes must stay in the prologue until explicit departure.
            await ember.check()
            await normal.check()
            assert await normal.is_checked() and not await ember.is_checked()
            if not previous_hard:
                await ember.check()
            assert actions == ["load", "prepare"]
            await page.click("[data-adventure-start]")
            await page.wait_for_selector("[data-adventure-enter]")
            assert actions == ["load", "prepare", "start"]
            assert starts == [not previous_hard]
    finally:
        await page.unroute("**/api/adventure", replay)


async def check(browser):
    errors = []

    async def client(width=1440, height=900):
        page = await browser.new_page(
            viewport={"width": width, "height": height}, ignore_https_errors=True
        )
        page.set_default_timeout(16000)
        page.on("pageerror", lambda error: errors.append(str(error)))
        await page.goto(BASE + "/", wait_until="domcontentloaded")
        await page.locator("[data-mode=adventure]").click()
        await page.wait_for_selector("[data-adventure-journey=river]")
        assert await page.locator("[data-adventure-journey]").count() == 3
        await page.click("[data-adventure-journey=river]")
        await page.wait_for_selector("[data-adventure-start]")
        return page

    async def enter(page, node="shoal", hero="4511003"):
        code = await page.evaluate("ArcaneAdventure.code()")
        assert len(code) == 48
        await page.click("[data-adventure-enter]")
        await page.wait_for_selector("[data-adventure-guide]")
        await page.wait_for_function("window.__arcaneDebug.gameState.value.phase === 'mulligan'")
        snapshot = await state(page)
        assert snapshot["adventure"]["node"] == node
        assert snapshot["opponent"]["hero"]["number"] == "adventure-" + node
        portrait = page.locator(f'.hero-portrait img[src$="/adventure/{node}.webp"]').first
        await portrait.evaluate("img => img.decode()")
        assert snapshot["you"]["hero"]["number"] == hero
        assert not await page.locator(".btn-match-action.draw").count()
        assert not await page.evaluate("ArcaneMatchSessions.list().some(s => s.player_id.startsWith('adv_'))")
        assert "player_id" not in page.url and code not in page.url
        await page.click("[data-adventure-guide]")
        notes = page.locator(".river-notes[open]")
        await notes.wait_for()
        if node in ("c_gate", "m_rose"):
            cost = "消耗 3 军令" if node == "c_gate" else "支付 1 生命"
            assert cost in await notes.inner_text()
            art = "command" if node == "c_gate" else "borrow"
            await notes.locator(f'img[src$="/adventure/{art}.webp"]').evaluate("img => img.decode()")
        await page.keyboard.press("Escape")
        return [card["number"] for card in snapshot["you"]["hand"]]

    async def lose(page):
        await page.click("button.surrender")
        await page.wait_for_function("window.__arcaneDebug.gameState.value.mulligan_done[1]")
        await commit(page)
        await page.click("[data-result-return]")

    page = await client(390, 844)
    assert not await page.locator(".prelude .travel-power").count()
    await page.click("[data-adventure-start]")
    await page.wait_for_selector("[data-adventure-enter]")
    encounter = page.locator("#encounter")
    assert "卡包三选一" not in await encounter.inner_text()
    assert await encounter.locator(".story").inner_text()
    assert "冰锥术" in await encounter.locator(".tactic").inner_text()
    await page.click("[data-adventure-node=bridge]")
    place = page.locator("#placeDetail[open]")
    await place.wait_for()
    assert await place.locator(".prose .story").inner_text()
    assert "5 威" in await place.locator(".enemy-dossier").inner_text()
    await place.locator("[data-adventure-card]").first.click()
    await page.locator("#inspect[open]").wait_for()
    await page.keyboard.press("Escape")
    await place.wait_for()
    await page.keyboard.press("Escape")
    assert "浅滩" in await encounter.locator("h1").inner_text()
    await page.get_by_role("button", name="存档", exact=True).click()
    await page.get_by_role("button", name="查看恢复码").click()
    code = await page.locator("#secret").input_value()
    assert len(code) == 48
    await page.keyboard.press("Escape")
    first = await enter(page)
    await page.click(".brand")
    await page.get_by_role("button", name="继续战斗").wait_for()
    await page.close()

    returning = await client()
    await returning.get_by_role("button", name="存档", exact=True).click()
    await returning.fill("#restore", code)
    await returning.get_by_role("button", name="恢复旅程").click()
    await returning.get_by_role("button", name="继续战斗").wait_for()
    assert first == await enter(returning)
    await lose(returning)
    await returning.click("[data-adventure-retry]")
    assert first == await enter(returning)
    await lose(returning)
    await returning.wait_for_selector("[data-adventure-restart]")
    failed = await returning.evaluate("ArcaneAdventure.load()")
    assert await returning.locator(".report dt").all_text_contents() == ["此战"]
    assert failed["stage"] == "failed" and failed["lamp"] == "spent"
    assert failed["book"]["visited"] == ["shoal"] and failed["book"]["wins"] == 0
    assert failed["book"]["runs"] == 1
    await returning.click("[data-adventure-restart]")
    await returning.wait_for_selector("[data-adventure-start]")
    await returning.reload(wait_until="domcontentloaded")
    await returning.wait_for_selector("[data-stage=intro] [data-adventure-start]")
    assert not await returning.locator(".difficulty input[value=ember]:enabled").count()
    intro = await returning.evaluate("ArcaneAdventure.load()")
    assert intro["stage"] == "intro" and intro["book"] == failed["book"]
    await returning.click("[data-adventure-start]")
    await returning.wait_for_selector("[data-adventure-enter]")
    started = await returning.evaluate("ArcaneAdventure.load()")
    assert started["stage"] == "map" and started["lamp"] == "lit"
    assert started["book"]["runs"] == intro["book"]["runs"] + 1 and not started["hard"]
    await check_unlocked_difficulty(returning, failed, intro, started)

    # Keep the restarted river run and begin each new volume in the same browser.
    codes = {"river": code}
    for volume, node, hero in [
        ("crown", "c_gate", "4111102"),
        ("moon", "m_rose", "4611103"),
    ]:
        await returning.click(".home")
        await returning.click(f"[data-adventure-journey={volume}]")
        name, cost, gain = {
            "crown": ("擂鼓", "消耗 3 军令", "获得 2 火、2 护盾，抽 1 张牌"),
            "moon": ("借月", "支付 1 生命", "获得 2 暗，抽 1 张牌"),
        }[volume]
        preview = returning.locator(".prelude .travel-power")
        assert await preview.locator("h3").inner_text() == name
        assert await preview.locator(".power-trade b").inner_text() == cost
        assert await preview.locator(".power-trade strong").inner_text() == gain
        rule = await preview.locator(".power-rule").inner_text()
        assert "每个己方出牌阶段限一次" in rule
        assert ("从手牌召唤" if volume == "crown" else "至少保留 1 生命") in rule
        await returning.click("[data-hero-info]")
        reader = returning.locator("#inspect[open] .hero-reader")
        assert hero in await reader.locator(".card-identity").inner_text()
        assert await reader.locator(".card-rules h3").inner_text() == "人物技能"
        assert await reader.locator(".card-rules p").inner_text()
        assert await reader.locator(".travel-power h3").inner_text() == name
        assert await reader.locator(".power-rule").inner_text() == rule
        await returning.keyboard.press("Escape")
        await returning.click("[data-adventure-camp]")
        await returning.locator("#camp[open] .card-name").first.wait_for()
        await returning.keyboard.press("Escape")
        await returning.click("[data-adventure-start]")
        await returning.wait_for_selector("[data-adventure-enter]")
        assert await returning.locator("[data-adventure-node]").count() == 8
        assert await returning.locator("[data-adventure-node]").evaluate_all("""points =>
            Promise.all(points.map(async point => {
                const img = point.querySelector('img');
                await img.decode();
                return img.src.endsWith('/adventure/' + point.dataset.adventureNode + '.webp');
            })).then(matches => matches.every(Boolean))""")
        await returning.click(".party .portrait")
        assert await reader.locator(".power-trade b").inner_text() == cost
        await returning.keyboard.press("Escape")
        codes[volume] = await returning.evaluate("ArcaneAdventure.code()")
        assert len(set(codes.values())) == len(codes)

        # Recovery with a valid code for a different book must leave this run intact.
        await returning.get_by_role("button", name="存档", exact=True).click()
        await returning.fill("#restore", codes["river"])
        await returning.get_by_role("button", name="恢复旅程").click()
        await returning.wait_for_selector("#save[open] .alert")
        await returning.keyboard.press("Escape")
        assert await returning.evaluate("ArcaneAdventure.code()") == codes[volume]

        hand = await enter(returning, node, hero)
        await returning.click(".brand")
        await returning.wait_for_selector(f"#adventure[data-journey={volume}][data-stage=battle]")
        assert await enter(returning, node, hero) == hand
        await lose(returning)
        await returning.wait_for_selector(f"#adventure[data-journey={volume}][data-stage=lost]")

    for volume, token in codes.items():
        await returning.click(".home")
        await returning.click(f"[data-adventure-journey={volume}]")
        stage = "map" if volume == "river" else "lost"
        await returning.wait_for_selector(f"#adventure[data-journey={volume}][data-stage={stage}]")
        assert await returning.evaluate("ArcaneAdventure.code()") == token
        saved = await returning.evaluate("ArcaneAdventure.load()")
        assert saved["book"]["runs"] == (2 if volume == "river" else 1)
        assert saved["journey"] == volume and saved["stage"] == stage
    assert not errors, errors
    await returning.close()


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(
            executable_path=os.environ.get("ARCANE_CHROMIUM", "/usr/bin/chromium"),
            headless=True,
        )
        try:
            await check(browser)
        finally:
            await browser.close()
    print("Adventure: three journeys, isolated saves, recovery, retry and difficulty selection passed")


if __name__ == "__main__":
    asyncio.run(run())
