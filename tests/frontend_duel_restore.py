"""Run against an isolated local server with ARCANE_URL and ARCANE_TEST_DUEL_DIR
(the same absolute directory used by the server's -duel-dir). Needs Python
Playwright, Go, and optionally ARCANE_CHROMIUM for an installed browser.
"""
import asyncio
import os
from pathlib import Path
import subprocess
from urllib.parse import parse_qs, urlencode, urlsplit

from playwright.async_api import async_playwright
from frontend_match import BASE, DECK, api, commit, state

SERVER = Path(__file__).resolve().parents[1] / "server"
NAMES = ["千风", "白石"]


def restore(room):
    def command(*args):
        result = subprocess.run(
            ["go", "run", "./cmd/duel-restore", "-dir", os.environ["ARCANE_TEST_DUEL_DIR"], *args],
            cwd=SERVER, stdout=subprocess.PIPE, encoding="utf-8", check=True, timeout=90)
        return result.stdout.splitlines()

    rows = command("-list", "-room", room)
    save = next(line.split()[0] for line in rows if line.split()[1:2] == [room])
    output = command("-restore", save, "-turn", "2", "-side", "first", "-base-url", BASE)
    links = [line for line in output if line.startswith(BASE + "/game.html?room=")]
    assert len(links) == 2
    seats = [parse_qs(urlsplit(url).fragment) for url in links]
    assert all(s.get("resume") == ["1"] and "deck_code" not in s for s in seats)
    assert seats[0]["player_id"] != seats[1]["player_id"]
    return links


async def wait_turn(pages, number, active):
    for slot, page in enumerate(pages):
        await page.wait_for_function("""([slot, number, active]) => {
            const app = window.__arcaneDebug, s = app?.gameState.value;
            return app?.mySlot.value === slot && !s?.restore_waiting && s?.phase === 'main' &&
                s.turn_number === number && s.current_turn === active && !app.actionBusy.value &&
                !!document.querySelector('.game-layout');
        }""", arg=[slot, number, active])


async def act(page, label):
    await page.get_by_role("button", name=label, exact=True).click()
    await commit(page)


async def end_turn(page):
    await act(page, "结束回合")
    action = (await state(page)).get("pending_action")
    if action and action["type"] == "discard":
        for i in range(action["min_select"]):
            await page.locator(".pending-card").nth(i).click()
        await act(page, "确认选择")


async def checkpoint(page):
    data = await state(page)
    assert "hand" not in data["opponent"] and "skill_pool" not in data["opponent"]
    own = data["you"]
    assert own["hand"] and own["skill_pool"]
    return {k: own[k] for k in ("player_name", "hand", "skill_pool", "deck_count", "hero", "elements")}


async def test_match(browser):
    room = api("/api/room/create", {"mode": "1v1", "turn_seconds": 60})["room_id"]
    errors, exposed = [], []

    async def client():
        page = await browser.new_page(viewport={"width": 1440, "height": 1000})
        page.set_default_timeout(12000)
        await page.route("https://raw.githubusercontent.com/**", lambda route: route.abort())
        page.on("pageerror", lambda error: errors.append(error))
        for event in ("request", "websocket"):
            page.on(event, lambda request: exposed.append(True) if "player_id=" in request.url else None)
        return page

    pages = [await client(), await client()]
    for i, page in enumerate(pages):
        fields = urlencode(dict(player_id=f"original-{room}-{i}", player_name=NAMES[i], deck_code=DECK))
        await page.goto(f"{BASE}/game.html?room={room}#{fields}", wait_until="domcontentloaded")
        await page.locator("[data-room-ready]").click()
    for page in pages:
        await act(page, "保留手牌")
    first = (await state(pages[0]))["first_player"]
    await wait_turn(pages, 1, first)
    await end_turn(pages[first])
    await wait_turn(pages, 1, 1-first)
    await end_turn(pages[1-first])
    await wait_turn(pages, 2, first)
    saved = [await checkpoint(page) for page in pages]
    # Advance beyond the requested position to distinguish rewind from reconnect.
    await end_turn(pages[first])
    await wait_turn(pages, 2, 1-first)
    for page in pages:
        await page.context.close()

    links = restore(room)
    url = links[first].split("#")[0]
    new_room = parse_qs(urlsplit(url).query)["room"][0]
    assert new_room != room and links[1-first].split("#")[0] == url
    stranger = await client()
    await stranger.goto(url, wait_until="domcontentloaded")
    await stranger.locator(".connection-overlay .error-msg").wait_for()
    assert await state(stranger) is None
    await stranger.goto(url + f"#player_id=original-{room}-{first}&resume=1", wait_until="domcontentloaded")
    await stranger.wait_for_url(BASE + "/?notice=seat_expired")
    assert not await stranger.locator(".game-layout, [data-duel-waiting]").count()
    await stranger.context.close()

    pages = [await client(), await client()]
    waiting = pages[first]
    await waiting.goto(links[first], wait_until="domcontentloaded")
    for step in ("entry", "refresh", "lobby"):
        if step == "refresh":
            await waiting.reload(wait_until="domcontentloaded")
        if step == "lobby":
            await waiting.locator("[data-duel-waiting] a").click()
            await waiting.locator(".hall-resume").get_by_text(NAMES[first]).wait_for()
            await waiting.locator(".hall-resume").get_by_text("返回对局").click()
        await waiting.locator("[data-duel-waiting]").wait_for()
        assert not urlsplit(waiting.url).fragment
        assert not await waiting.locator(".game-layout, .mobile-jump, .mobile-vitals").count()
        assert "turn_clock" not in await state(waiting)
        assert await waiting.evaluate("window.__arcaneDebug.sendAction('end_turn')") is False
    await pages[1-first].goto(links[1-first], wait_until="domcontentloaded")
    await wait_turn(pages, 2, first)
    for slot, page in enumerate(pages):
        data = await state(page)
        assert data["game_id"] == new_room and data["turn_clock"]
        assert not urlsplit(page.url).fragment
        assert await checkpoint(page) == saved[slot]
    await end_turn(pages[first])
    await wait_turn(pages, 2, 1-first)
    assert not exposed and not errors
    print("PASS: round 2 restored, old identity refused, seats private, refresh/lobby rejoin and play resumed")


async def main():
    if (not os.getenv("ARCANE_TEST_DUEL_DIR") or not os.getenv("ARCANE_URL")
            or urlsplit(BASE).hostname not in ("localhost", "127.0.0.1")):
        raise SystemExit("Use ARCANE_URL and ARCANE_TEST_DUEL_DIR for an isolated local server")
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.getenv("ARCANE_CHROMIUM"))
        try:
            await test_match(browser)
        finally:
            await browser.close()


if __name__ == "__main__":
    asyncio.run(main())
