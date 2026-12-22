"""Check HD/preview selection, crops and settings in a live 150% desktop match.

Uses the same local test server as frontend_match.py. Intercept GitHub for
the cards under test, leave both preview directories on the real server.
"""
import asyncio
import os
from pathlib import Path

from playwright.async_api import async_playwright
from frontend_match import add, start, state


async def check(browser):
    room, pages, errors = await start(browser)
    actor = (await state(pages[0]))["current_turn"]
    page = pages[actor]
    session = await page.context.new_cdp_session(page)
    await session.send("Emulation.setDeviceMetricsOverride", {
        "width": 1707, "height": 1067, "deviceScaleFactor": 1.5, "mobile": False,
    })
    assert await page.evaluate("devicePixelRatio") == 1.5
    requests = []
    stalled = asyncio.Event()

    async def respond(route):
        url = route.request.url
        if "3121107." in url and "/drawings/" in url:
            await stalled.wait()
        if "3521011." in url:
            # An available primary source should never request the preview.
            await route.fulfill(path=Path(__file__).resolve().parents[1] / "web/assets/card-back.png")
        else:
            await route.abort()

    await page.route("https://raw.githubusercontent.com/**", respond)
    page.on("request", lambda request: requests.append(request.url))
    try:
        for number in ("3121101", "3121107", "3521014", "3521011"):
            await add(room, actor, number, "skill_slot")
        await page.wait_for_function("""() => {
            const images = [...document.querySelectorAll('.my-board .slot-img')];
            return images.length === 4 && images.every(e => e.complete && e.naturalWidth);
        }""")
    finally:
        stalled.set()
    for number in ("3121101", "3121107", "3521014"):
        paths = [url for url in requests if "/drawings/" in url and number in url]
        assert paths[0].startswith("https://raw.githubusercontent.com/"), paths
        assert paths[-1].endswith(f"/assets/card-previews/drawings/{number}.webp"), paths
    assert not any("/card-previews/" in url and "3521011." in url for url in requests)
    assert await page.locator(".my-board .slot-img").evaluate_all("""images => images.every(img => {
        const parent = img.parentElement.getBoundingClientRect(), box = img.getBoundingClientRect();
        return getComputedStyle(img).objectFit === 'cover' && !img.hasAttribute('data-art-fallback') &&
            Math.abs(box.width - parent.width) <= 3 && Math.abs(box.height - parent.height) <= 3;
    })""")

    skill = page.locator(".my-board .slot", has_text="光之祝福")
    await skill.click(button="right")
    await page.get_by_role("menuitem", name="放大查看").click()
    await page.wait_for_function("""() => {
        const img = document.querySelector('.card-detail-modal .card-img-large');
        return img?.naturalWidth && img.src.endsWith('/card-previews/output/3521014.webp') &&
            getComputedStyle(img).objectFit === 'contain' && !img.hasAttribute('data-artwork');
    }""")
    await page.keyboard.press("Escape")

    async def toggle(enabled):
        await page.locator("[data-open-settings]").click()
        checkbox = page.get_by_role("checkbox", name="高清卡图加载失败时使用低清备份")
        assert await checkbox.is_checked() != enabled
        await checkbox.set_checked(enabled)
        await page.locator("[data-save]").click()
        assert await page.evaluate("ArcaneUI.preferences().cardPreviews") == enabled

    sent = await page.evaluate("window.__sent.length")
    await toggle(False)
    await skill.locator('img[src="/images/card-back.svg"]').wait_for()
    requests.clear()
    await add(room, actor, "3121108", "skill_slot")
    await page.locator('.my-board .slot', has_text="熔岩障壁").locator('img[src="/images/card-back.svg"]').wait_for()
    assert not any("/card-previews/" in url and "3121108." in url for url in requests)
    await toggle(True)
    await skill.locator('img[src$="/card-previews/drawings/3521014.webp"]').wait_for()
    assert await page.evaluate("window.__sent.slice(%d).every(e=>e.action!=='set_trigger_order')" % sent)
    assert not errors, errors
    print("150% match: primary, failed, stalled, full card and settings passed")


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
