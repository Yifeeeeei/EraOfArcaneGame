"""Start a real adventure, resume in a fresh browser and spend the lantern.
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
        await page.wait_for_selector("[data-adventure-start]")
        return page

    async def enter(page):
        await page.click("[data-adventure-enter]")
        await page.wait_for_selector("[data-adventure-guide]")
        await page.wait_for_function("window.__arcaneDebug.gameState.value.phase === 'mulligan'")
        snapshot = await state(page)
        assert snapshot["adventure"]["node"] == "shoal"
        growth = snapshot["adventure"]["growth"]
        assert growth["oath"] == "beacon" and growth["rank"] == 1
        assert snapshot["adventure"]["intent"]["turn"] == 1
        assert "逐光" in await page.locator("[data-river-oath]").inner_text()
        assert "灯下薄冰" in await page.locator("[data-river-intent]").inner_text()
        assert snapshot["opponent"]["hero"]["number"] == "adventure-shoal"
        assert not await page.locator(".btn-match-action.draw").count()
        assert not await page.evaluate("ArcaneMatchSessions.list().some(s => s.player_id.startsWith('adv_'))")
        assert "player_id" not in page.url and code not in page.url
        await page.click("[data-adventure-guide]")
        await page.locator(".river-notes[open]").wait_for()
        await page.locator(".river-forecast summary").click()
        assert "冰锥术" in await page.locator(".river-forecast").inner_text()
        assert "逐光" in await page.locator(".river-notes").inner_text()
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
    await page.click("[data-adventure-oaths]")
    await page.click("[data-adventure-oath=beacon]")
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
    assert not saved["oath"] and saved["rank"] == 1
    # Play the exact four-light opening taught in the oath panel. The knight
    # can search for a horse or both copies may already be in our hand.
    await returning.click("[data-adventure-enter]")
    await returning.click("[data-river-oath]")
    await returning.click(".river-combo summary")
    assert "独角天马" in await returning.locator(".river-combo").inner_text()
    await returning.keyboard.press("Escape")
    await returning.click("[data-tutorial-keep]")
    await returning.wait_for_function("""() => {
        const g = window.__arcaneDebug.gameState.value;
        return g.phase === 'main' && g.current_turn === 0 && g.you.hand.some(c => c.number === '1521009');
    }""")

    async def play(action, **payload):
        await returning.wait_for_function("!window.__arcaneDebug.actionBusy.value")
        assert await returning.evaluate(
            "([a, d]) => window.__arcaneDebug.sendAction(a, d)", [action, payload]
        )
        await commit(returning)
        return await state(returning)

    hero = (await state(returning))["you"]["hero"]
    g = await play("consume", instance_id=hero["instance_id"])
    knight = next(c for c in g["you"]["hand"] if c["number"] == "1521009")
    g = await play("summon", instance_id=knight["instance_id"], col=1, row=0)
    if g.get("pending_action"):
        search = g["pending_action"]
        assert search["type"] == "search_deck"
        g = await play("resolve_action", selected=[search["candidates"][0]["instance_id"]])
    assert g["adventure"]["growth"]["triggered"]
    g = await play("consume", instance_id=knight["instance_id"])
    horse = next(c for c in g["you"]["hand"] if c["number"] == "1521012")
    g = await play("summon", instance_id=horse["instance_id"], col=0, row=0)
    assert g["adventure"]["growth"]["uses"] == 1 and g["you"]["elements"]["光"] == 0
    await lose(returning)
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
    print("Adventure: mobile oath, forecast, recovery, retry and four-light knight combo passed")


if __name__ == "__main__":
    asyncio.run(run())
