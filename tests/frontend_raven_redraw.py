"""Opening-hand regression with two real seats, including Raven's second decision."""
import asyncio
import os
from urllib.parse import urlencode

from playwright.async_api import async_playwright
from frontend_match import BASE, DECK, api, state


async def check(browser):
    room = api("/api/test-room/create", {})["room_id"]
    pages = []
    for i, deck in enumerate((DECK.replace("4311003", "4311002", 1), DECK)):
        page = await browser.new_page(viewport={"width": 1366, "height": 768})
        page.set_default_timeout(10000)
        await page.route("https://raw.githubusercontent.com/**", lambda route: route.abort())
        query = urlencode(dict(room=room, player_id=f"opening-{i}", player_name=f"对局{i}", deck_code=deck))
        await page.goto(BASE + "/game.html?" + query, wait_until="domcontentloaded")
        pages.append(page)
    raven, other = pages
    await raven.locator(".mulligan-panel h2", has_text="可重抽 2 次").wait_for()
    await other.locator(".mulligan-panel h2", has_text="可重抽 1 次").wait_for()
    assert len((await state(raven))["you"]["hand"]) == 5
    await other.get_by_role("button", name="保留手牌").click()
    await raven.get_by_role("button", name="全部重抽").click()
    await raven.locator(".mulligan-panel h2", has_text="可重抽 1 次").wait_for()
    hand = [c["instance_id"] for c in (await state(raven))["you"]["hand"]]
    assert len(hand) == 5
    await raven.reload(wait_until="domcontentloaded")
    await raven.locator(".mulligan-panel h2", has_text="可重抽 1 次").wait_for()
    assert [c["instance_id"] for c in (await state(raven))["you"]["hand"]] == hand
    await raven.get_by_role("button", name="全部重抽").click()
    for page in pages:
        await page.wait_for_function("window.__arcaneDebug.gameState.value.phase === 'main'")
        assert (await state(page))["redraws_remaining"] == 0
    print("PASS Raven: two redraws, reconnect preserves the first redraw and allowance")


async def main():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(
            executable_path=os.environ.get("ARCANE_CHROMIUM", "/usr/bin/chromium"), headless=True
        )
        try:
            await check(browser)
        finally:
            await browser.close()


if __name__ == "__main__":
    asyncio.run(main())
