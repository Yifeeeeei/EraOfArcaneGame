"""Simultaneous public effects resolve automatically in live games."""
import asyncio
import os

from playwright.async_api import async_playwright
from frontend_match import add, commit, start, state


async def exercise(browser):
    room, pages, errors = await start(browser)
    print("Trigger order room", room, flush=True)
    seat = (await state(pages[0]))["current_turn"]
    first, next_player = pages[seat], pages[1 - seat]
    for page in pages:
        assert (await state(page))["you"]["manual_trigger_order"] is False
    initial = (await state(first))["revision"]
    # Simulate the first verified snapshot of a save with a legacy preference.
    await next_player.evaluate("""() => {
        const data = JSON.parse(JSON.stringify(window.__arcaneDebug.gameState.value));
        data.you.manual_trigger_order = true;
        window.__testSocket.dispatchEvent(new MessageEvent("message", {
            data: JSON.stringify({ type: "game_event", event: { type: "state_sync", data } })
        }));
    }""")
    await next_player.wait_for_function("""() =>
        window.__sent.some(m => m.action === 'set_trigger_order' && m.data.manual === false) &&
        window.__arcaneDebug.gameState.value.you.manual_trigger_order === false
    """)
    await next_player.locator("[data-open-settings]").click()
    assert not await next_player.locator("[name=triggerOrder]").count()
    await next_player.locator("[data-save]").click()
    assert (await state(next_player))["revision"] == initial
    assert "manual_trigger_order" not in (await state(first))["opponent"]
    for _ in range(2):
        await add(room, 1 - seat, "2421011", "equipment")
    await first.get_by_role("button", name="结束回合", exact=True).click()
    await commit(first)
    await first.wait_for_function("""() => {
        const s = window.__arcaneDebug.gameState.value;
        return s.pending_action || s.current_turn !== window.__arcaneDebug.mySlot.value;
    }""")
    pending = (await state(first)).get("pending_action")
    if pending and pending.get("type") == "discard":
        for _ in range(pending["min_select"]):
            await first.locator(".pending-card:not(.selected)").first.click()
        await first.get_by_role("button", name="确认选择", exact=True).click()
        await commit(first)
    await next_player.wait_for_function("""() => {
        const s = window.__arcaneDebug.gameState.value;
        return s.phase === 'main' && s.current_turn === window.__arcaneDebug.mySlot.value;
    }""")
    for page in pages:
        assert not await page.locator(".trigger-order").count()
        assert (await state(page))["you"]["manual_trigger_order"] is False
    assert not errors, errors
    print("PASS automatic simultaneous triggers without a setting or choice")


async def main():
    async with async_playwright() as p:
        browser = await p.chromium.launch(executable_path=os.environ.get("ARCANE_CHROMIUM", "/usr/bin/chromium"), headless=True)
        try:
            await exercise(browser)
        finally:
            await browser.close()


if __name__ == "__main__":
    asyncio.run(main())
