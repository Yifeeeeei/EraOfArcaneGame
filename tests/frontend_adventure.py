"""Exercise three independent journeys and restore the original lantern save.
Uses the normal API and room socket. Run against a local test save directory.
"""
import asyncio
import os
from playwright.async_api import async_playwright
from frontend_match import BASE, state, commit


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
        assert snapshot["you"]["hero"]["number"] == hero
        assert not await page.locator(".btn-match-action.draw").count()
        assert not await page.evaluate("ArcaneMatchSessions.list().some(s => s.player_id.startsWith('adv_'))")
        assert "player_id" not in page.url and code not in page.url
        await page.click("[data-adventure-guide]")
        await page.locator(".river-notes[open]").wait_for()
        await page.keyboard.press("Escape")
        return [card["number"] for card in snapshot["you"]["hand"]]

    async def lose(page):
        await page.click("button.surrender")
        await page.wait_for_function("window.__arcaneDebug.gameState.value.mulligan_done[1]")
        await commit(page)
        await page.click("[data-result-return]")

    page = await client(390, 844)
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
    await returning.wait_for_selector("[data-adventure-start]")
    saved = await returning.evaluate("ArcaneAdventure.load()")
    assert saved["stage"] == "failed" and saved["lamp"] == "spent"
    assert saved["book"]["visited"] == ["shoal"] and saved["book"]["wins"] == 0
    await returning.click("[data-adventure-start]")
    await returning.wait_for_selector("[data-adventure-enter]")
    saved = await returning.evaluate("ArcaneAdventure.load()")
    assert saved["book"]["runs"] == 2 and saved["lamp"] == "lit"

    # Keep the restarted river run and begin each new volume in the same browser.
    codes = {"river": code}
    for volume, node, hero in [
        ("crown", "c_gate", "4111102"),
        ("moon", "m_rose", "4611103"),
    ]:
        await returning.click(".home")
        await returning.click(f"[data-adventure-journey={volume}]")
        await returning.click("[data-adventure-camp]")
        await returning.locator("#camp[open] .card-name").first.wait_for()
        await returning.keyboard.press("Escape")
        await returning.click("[data-adventure-start]")
        await returning.wait_for_selector("[data-adventure-enter]")
        assert await returning.locator("[data-adventure-node]").count() == 8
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
    print("Adventure: three journeys, isolated saves, recovery, battle return and retry passed")


if __name__ == "__main__":
    asyncio.run(run())
