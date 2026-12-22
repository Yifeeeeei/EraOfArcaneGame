"""Check desktop resizes with real board, hand and pointer geometry.

Run with the same environment and local test server as frontend_match.py.
"""
import asyncio
import os

from playwright.async_api import async_playwright
from frontend_match import add, start, state


async def measure(page, width, height):
    await page.set_viewport_size({"width": width, "height": height})
    await page.mouse.move(1, 1)
    await page.evaluate("""async () => {
        await document.fonts.ready;
        const frame = () => new Promise(resolve => requestAnimationFrame(resolve));
        await frame(); await frame(); await frame();
    }""")
    return await page.evaluate("""() => {
        const box = sel => document.querySelector(sel).getBoundingClientRect();
        const table = box('.game-layout'), arena = box('#arena');
        const card = box('.hand-bar .card-rack'), cell = box('.my-board .unit-cell');
        const slot = box('.my-board .slot'), gear = box('.my-board .board-side');
        const field = box('.my-board .board-grid');
        const side = box('.fixed-inspector'), log = box('.log-panel');
        const hero = box('.player-panel'), header = box('.match-status');
        return {
            table: table.width, header: header.height, hero: hero.width, side: side.width,
            hand: card.width, cell: cell.width, row: cell.height,
            slotRatio: slot.width / slot.height, alignment: Math.abs(gear.bottom - field.bottom),
            over: document.documentElement.scrollWidth - innerWidth,
            bottom: Math.max(table.bottom, log.bottom, card.bottom) - innerHeight,
            centered: Math.abs(arena.left + arena.width / 2 - card.left - card.width / 2),
            gap: log.top - side.bottom
        };
    }""")


async def check(browser):
    room, pages, errors = await start(browser)
    actor = (await state(pages[0]))["current_turn"]
    page = pages[actor]
    await add(room, actor, "3221002", "skill_slot")
    skill = page.locator(".my-board .slot", has_text="冰锥术")
    await skill.wait_for()
    reference = await measure(page, 1920, 1080)
    for w, h in [(1920, 1080), (2560, 1440), (3840, 2160), (2048, 1152),
                 (2560, 1600), (1920, 1200), (1707, 1067), (1707, 901),
                 (2560, 1312), (3440, 1440), (2560, 1080), (1600, 900), (1366, 768), (1280, 720)]:
        metrics = await measure(page, w, h)
        print(w, h, {k:round(v, 1) for k, v in metrics.items()})
        assert metrics["over"] < 2 and metrics["bottom"] <= 2 and metrics["centered"] < 3
        assert metrics["gap"] >= 0 and metrics["row"] > 40
        assert metrics["alignment"] <= 2
        if abs(w / h - 1.6) < .001:
            assert metrics["slotRatio"] >= .50, metrics
            await page.locator(".hand-card").first.hover()
            await page.wait_for_function("""() => [...document.querySelectorAll('.fan-face')]
                .every(e => e.getBoundingClientRect().bottom <= innerHeight + 1)""", timeout=2000)
        if w >= 1920 and w * 9 == h * 16:
            for k in ("hero", "side", "header", "hand", "cell", "row", "table"):
                assert abs(metrics[k] / reference[k] - w / 1920) < .04, (k, metrics, reference)
        await skill.click(button="right")
        menu = await page.locator(".context-menu").bounding_box()
        assert menu and menu["x"] >= 0 and menu["y"] >= 0
        assert menu["x"]+menu["width"] <= w and menu["y"]+menu["height"] <= h
        if w in (2560, 3840):
            await page.get_by_role("menuitem", name="放大查看").click()
            modal = await page.locator(".card-detail-modal").bounding_box()
            assert modal["width"] >= 720 * min(w / 1920, h / 990)
            assert modal["y"] >= 0 and modal["y"] + modal["height"] <= h
        await page.keyboard.press("Escape")
    assert not errors, errors
    for client in pages:
        await client.close()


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
