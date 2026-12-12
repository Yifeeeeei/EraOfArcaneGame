"""Exercise the 1v1 ordering preference, private decision and reconnect."""
import asyncio
import os
from pathlib import Path

from playwright.async_api import async_playwright
from frontend_match import add, commit, start, state

OUT = Path("agent-data/overhaul/trigger-order")


async def choose_order(page, manual):
    await page.locator("[data-open-settings]").click()
    await page.locator("[name=triggerOrder]").select_option("manual" if manual else "auto")
    await page.locator("[data-save]").click()
    await page.wait_for_function(
        "enabled => window.__arcaneDebug.gameState.value.you.manual_trigger_order === enabled",
        arg=manual,
    )


async def exercise(browser):
    room, pages, errors = await start(browser)
    print("Trigger order room", room, flush=True)
    seat = (await state(pages[0]))["current_turn"]
    first, next_player = pages[seat], pages[1 - seat]
    for page in pages:
        assert (await state(page))["you"]["manual_trigger_order"] is False
    initial = (await state(first))["revision"]
    await choose_order(next_player, True)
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
    panel = next_player.locator(".trigger-order")
    await panel.wait_for()
    action = (await state(next_player))["pending_action"]
    ids = [c["instance_id"] for c in action["candidates"]]
    assert len(set(ids)) == 2 and action["ui"]["kind"] == "trigger_order", action
    assert {c["slot_label"] for c in action["candidates"]} == {"装备 1", "装备 2"}
    assert not (await state(first)).get("pending_action")
    assert await first.locator(".trigger-order").count() == 0
    await next_player.reload(wait_until="domcontentloaded")
    await panel.wait_for()
    assert (await state(next_player))["pending_action"]["decision_id"] == action["decision_id"]
    OUT.mkdir(parents=True, exist_ok=True)
    for width, height in [(1440, 1000), (1024, 768), (390, 844)]:
        await next_player.set_viewport_size({"width": width, "height": height})
        await panel.scroll_into_view_if_needed()
        await panel.screenshot(path=OUT / f"order-{width}.png")
        assert await panel.evaluate("el => el.scrollWidth <= el.clientWidth + 1")
    await next_player.set_viewport_size({"width": 1440, "height": 1000})
    await panel.get_by_role("button", name="下移第1项").click()
    await panel.get_by_role("button", name="恢复默认").click()
    await panel.get_by_role("button", name="上移第2项").click()
    await choose_order(next_player, False)
    assert (await state(next_player))["pending_action"]["decision_id"] == action["decision_id"]
    await panel.get_by_role("button", name="确认顺序").click()
    for page in pages:
        await page.wait_for_function("window.__arcaneDebug.gameState.value.phase === 'main'")
    selections = await next_player.evaluate("window.__sent.filter(m=>m.action==='resolve_action').map(m=>m.data.selected)")
    assert selections == [ids[::-1]], selections
    assert not errors, errors
    print("PASS ordering, private state, responsive UI, reconnect, settings during choice")


async def main():
    async with async_playwright() as p:
        browser = await p.chromium.launch(executable_path=os.environ.get("ARCANE_CHROMIUM", "/usr/bin/chromium"), headless=True)
        try:
            await exercise(browser)
        finally:
            await browser.close()


if __name__ == "__main__":
    asyncio.run(main())
