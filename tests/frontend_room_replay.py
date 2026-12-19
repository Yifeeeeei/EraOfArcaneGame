"""Two fresh clients, test rooms disabled. Run on a local server with separate logs."""
import asyncio
import os
import random

from playwright.async_api import async_playwright
from frontend_match import BASE, DECK, api, commit, state


async def exercise(browser):
    errors = []
    used = {r["id"] for r in api("/api/room/list")}
    room = random.choice(sorted({str(n) for n in range(1000,10000)} - used))

    async def client(name):
        page = await browser.new_page(viewport={"width": 1440, "height": 900})
        page.set_default_timeout(10000)
        page.on("pageerror", lambda e: errors.append(str(e)))
        await page.route("https://**/*", lambda route: route.abort())
        await page.goto(BASE + "/?mode=multiplayer", wait_until="domcontentloaded")
        await page.wait_for_selector(".room-config")
        await page.evaluate("""code => ArcaneDecks.write(ArcaneDecks.put(ArcaneDecks.load(),{name:'试剑',code}))""", DECK)
        await page.reload(wait_until="domcontentloaded")
        await page.fill("#player-name", name)
        return page

    a, b = await asyncio.gather(client("白塔"), client("夜航"))
    await a.get_by_label("自定房间号", exact=True).fill(room)
    await a.get_by_label("游戏版本").select_option("基础包")
    await a.get_by_label("回合时间").select_option("60")
    await a.get_by_label("断线超时").select_option("30")
    await a.get_by_role("button", name="创建对局").click()
    await a.wait_for_selector("[data-room-ready]")
    info = api("/api/room/info?id=" + room)
    assert info["version"] == "基础包" and info["turn_seconds"] == 60 and info["disconnect_seconds"] == 30
    await b.get_by_label("自定房间号",exact=True).fill(room)
    await b.get_by_role("button",name="创建对局").click()
    await b.get_by_text("这个房间号已被使用",exact=False).wait_for()
    await b.get_by_role("button",name="刷新").click()
    tile = b.locator(".room-tile").filter(has_text=room)
    assert "基础包" in await tile.inner_text()
    await tile.get_by_role("button",name="加入").click()
    for p in [a,b]:
        await p.locator("[data-room-ready]").click()
    for p in [a,b]:
        await p.get_by_role("button",name="保留手牌",exact=True).click()
        await commit(p)
    for p in [a,b]:
        await p.wait_for_function("window.__arcaneDebug?.gameState.value?.phase === 'main'")
        assert "出牌" in await p.locator(".room-clocks").inner_text()
    opening = await state(a)
    await a.reload(wait_until="domcontentloaded")
    await a.wait_for_function("window.__arcaneDebug?.gameState.value?.phase === 'main'")
    assert opening["turn_clock"]["deadline_ms"] == (await state(a))["turn_clock"]["deadline_ms"]
    print("PASS settings, conflict, lobby join, clock preserved after refresh")
    if os.environ.get("ARCANE_VERIFY_TIMEOUT"):
        await a.wait_for_function("rev=>window.__arcaneDebug.gameState.value.revision>rev",arg=opening["revision"],timeout=68000)
        assert (await state(a))["current_turn"] != opening["current_turn"]
        print("PASS turn automatically ended")
        await b.close()
        await a.wait_for_function("document.querySelector('.room-clocks')?.innerText.includes('断线')")
        await a.wait_for_selector("[data-save-replay]",timeout=37000)
        assert "断线超时" in await a.locator(".result-center").inner_text()
        print("PASS 30s disconnect timeout")
    else:
        await b.click("button.surrender")
        await commit(b)
        await b.get_by_text("不保存",exact=True).click()
        assert await b.evaluate("ArcaneReplays.list()") == []
    await a.wait_for_selector("[data-save-replay]")
    final = await state(a)
    await a.click("[data-save-replay]")
    sockets = []
    a.on("websocket", lambda ws: sockets.append(ws.url))
    await a.get_by_text("观看回放",exact=True).click()
    await a.wait_for_function("window.__arcaneDebug?.gameState.value?.phase === 'mulligan'")
    await a.get_by_label("跳转回合").select_option(label="回合 1")
    assert (await state(a))["you"]["hand"] == opening["you"]["hand"]
    await a.get_by_label("上一步",exact=True).click()
    await a.locator("[data-replay-play]").click()
    await a.wait_for_function("window.__arcaneDebug.gameState.value.phase==='main'")
    await a.get_by_label("跳转回合").select_option(label="终局")
    assert (await state(a))["winner"] == final["winner"]
    assert not sockets
    await a.goto(BASE + "/replays.html", wait_until="domcontentloaded")
    await a.wait_for_selector(".archive-entry")
    assert await a.locator(".archive-entry").count() == 1
    await a.get_by_role("button",name="删除",exact=True).click()
    await a.get_by_role("button",name="确认删除").click()
    await a.wait_for_selector(".archive-empty")
    assert not errors, errors
    print("PASS record, playback, timeline, private hand, isolation and deletion")


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get("ARCANE_CHROMIUM","/usr/bin/chromium"),headless=True)
        try:
            await exercise(browser)
        finally:
            await browser.close()


if __name__ == "__main__":
    asyncio.run(run())
