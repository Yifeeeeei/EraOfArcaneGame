"""Bound spells, scrolls and an unsubmitted defense across real WebSocket reconnects."""
import asyncio
import os
from pathlib import Path

from playwright.async_api import async_playwright

from frontend_match import add, api, commit, payment, select_cast, start, state

OUT = Path("agent-data/overhaul/defense-edges")


async def end_turn(page, opponent):
    await page.get_by_role("button", name="结束回合", exact=True).click()
    await commit(page)
    while (pending := (await state(page)).get("pending_action")):
        assert pending["type"] == "discard", pending["type"]
        for _ in range(pending["min_select"]):
            await page.locator(".pending-card:not(.selected)").first.click()
        await page.get_by_role("button", name="确认选择", exact=True).click()
        await commit(page)
    await opponent.wait_for_function("window.__arcaneDebug.isMyTurn.value")


async def exercise(browser):
    room, pages, errors = await start(browser)
    print("Defense edges room", room, flush=True)
    owner = (await state(pages[0]))["current_turn"]
    defender, attacker = pages[owner], pages[1 - owner]
    OUT.mkdir(parents=True, exist_ok=True)

    def button(name):
        return defender.get_by_role("button", name=name, exact=True)

    def staff(board):
        return next(c for c in board["equipment"] if c and c["number"] == "2011001")

    # Equip through the real menu, then take the stored skill from the skill pool.
    api("/api/test-room/elements", dict(room_id=room, player=owner, mode="set", elements={"无": 10}))
    await add(room, owner, "2011001", "hand")
    await defender.locator('.hand-card[data-card-number="2011001"]').click()
    await defender.get_by_role("menuitem", name="使用 / 装备", exact=True).click()
    await payment(defender)
    await commit(defender)
    await defender.locator(".pending-card-name", has_text="雷击").click()
    await button("确认选择").click()
    await commit(defender)
    host = staff((await state(defender))["you"])
    bound = host["bound_skills"][0]
    assert bound["number"] == "3321002"
    await defender.locator(f'[data-slot-lane="my-equipment"] [data-instance-id="{host["instance_id"]}"] .slot-img').click()
    await defender.get_by_role("menuitem", name="放大查看", exact=True).click()
    detail = defender.get_by_role("dialog", name="大法师之杖")
    await detail.get_by_role("button", name="雷击", exact=True).wait_for()
    await detail.locator(".close-btn").click()
    await end_turn(defender, attacker)

    # Add the scroll after end-of-turn discards, and fund both players after the reset.
    await add(room, owner, "2121011", "hand")
    await add(room, 1 - owner, "3321002", "skill_slot")
    for player in range(2):
        api("/api/test-room/elements", dict(room_id=room, player=player, mode="set",
                                             elements={"气": 3, "火": 2, "无": 1}))
    await attacker.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["气"] === 3')
    await select_cast(attacker, "雷击")
    await attacker.locator(".opponent-board .unit-img").first.click()
    await payment(attacker)
    await commit(attacker)
    await defender.wait_for_function("window.__arcaneDebug.showDefenseWindow.value")
    before = await state(defender)
    you = before["you"]
    hero_id = you["hero"]["instance_id"]
    bound_id = bound["instance_id"]
    scroll_id = next(c["instance_id"] for c in you["hand"] if c["number"] == "2121011")
    lane = defender.locator('[data-slot-lane="my-skills"]')
    original = lane.locator(f'.slot[data-defense-card="{bound_id}"]')
    scroll = defender.locator(f'.hand-card[data-defense-card="{scroll_id}"]')
    hero = defender.locator(f'.my-board [data-defense-card="{hero_id}"]')
    submit = defender.locator('[data-defense-action="submit"]')
    dock = await defender.locator("#hand").bounding_box()
    assert dock and not you["hero"]["is_horizontal"]
    assert not staff(you)["bound_skills"][0]["is_horizontal"]
    await defender.evaluate("window.__sent = []")

    async def gameplay_messages():
        # A new socket sends an authentication frame before resuming the game.
        return await defender.evaluate("""window.__sent
            .filter(m => m.type !== "join" && m.action !== "client_log")
            .map(m => ({action: m.action, data: m.data}))""")

    async def expect_draft(skill=False, hand=False, boost=None, overexert=False):
        draft = await defender.evaluate("""() => {
            const d = window.__arcaneDebug;
            return [d.defenseSelected.value, d.defenseScrollSelected.value,
                    d.defenseBoostSelected.value, d.defenseOverexertSelected.value];
        }""")
        assert draft == [[bound_id] if skill else [], [scroll_id] if hand else [],
                         [boost] if boost else [], [hero_id] if overexert else []], draft

    async def check_unspent():
        current = (await state(defender))["you"]
        assert current["elements"] == you["elements"]
        assert not current["hero"]["is_horizontal"]
        assert any(c["instance_id"] == scroll_id for c in current["hand"])
        stored = staff(current)["bound_skills"][0]
        assert stored["instance_id"] == bound_id and not stored["is_horizontal"]

    async def locate_bound():
        assert await button("1 · 主防").get_attribute("aria-current") == "step"
        assert await defender.locator(".defense-fallback button").count() == 0
        await defender.locator(".defense-locate-button").click()
        await original.wait_for()
        assert "绑定技能" in await lane.locator(".slot-heading").inner_text()
        assert await original.get_attribute("data-defense-status") == "eligible"
        assert await original.get_attribute("data-defense-located") == "true"
        assert await original.evaluate("el => el === document.activeElement")

    async def prepare_scroll():
        await scroll.click()
        await expect_draft(hand=True)
        await original.focus()
        await defender.keyboard.press("Enter")
        await expect_draft(hand=True, boost=bound_id)
        assert await original.get_attribute("data-defense-role") == "强化"
        assert await scroll.get_attribute("data-defense-role") == "主防"
        await button("完成强化 → 透支").click()
        await hero.click()
        await expect_draft(hand=True, boost=bound_id, overexert=True)
        await button("核对付款 →").click()
        assert await submit.is_enabled()
        assert await defender.locator("#hand").bounding_box() == dock
        assert not await defender.locator(".context-menu").count()
        assert not await gameplay_messages()

    async def check_restored():
        await defender.wait_for_function("""() => window.__arcaneDebug?.showDefenseWindow.value &&
            document.querySelector('.game-layout')?.inert === false""")
        await expect_draft()
        await check_unspent()
        assert (await state(defender))["revision"] == before["revision"]
        assert not await gameplay_messages()

    await locate_bound()
    await defender.screenshot(path=str(OUT / "bound-choice-1440.png"), animations="disabled")
    await defender.keyboard.press("Enter")
    await expect_draft(skill=True)
    assert await original.get_attribute("data-defense-role") == "主防"
    await scroll.click()
    await expect_draft(skill=True, boost=scroll_id)
    await button("4 · 付款").click()
    assert await submit.is_enabled()
    await defender.screenshot(path=str(OUT / "bound-payment-1440.png"), animations="disabled")
    await button("1 · 主防").click()
    assert await scroll.get_attribute("data-defense-status") == "eligible"
    await prepare_scroll()
    await button("减少气").click()
    assert await submit.is_disabled()

    # A transient loss must discard the edited payment and selections without replay.
    await defender.evaluate("""() => {
        window.__oldSocket = window.__testSocket;
        window.__oldSocket.close(4100, "test transient loss");
    }""")
    await defender.wait_for_function("""() => window.__testSocket !== window.__oldSocket &&
        window.__testSocket.readyState === WebSocket.OPEN""")
    await check_restored()
    await locate_bound()
    await prepare_scroll()

    # A clean close leaves the manual reconnect button available. A fresh page
    # must see the same defense window with no old draft or element expenditure.
    await defender.evaluate("window.__testSocket.close(1000)")
    reconnect = button("重连并同步")
    await reconnect.wait_for()
    await expect_draft()
    async with defender.expect_navigation(wait_until="domcontentloaded"):
        await reconnect.click()
    await check_restored()
    await locate_bound()
    await prepare_scroll()
    await button("不防御").click()
    await commit(defender)
    for page in pages:
        await page.wait_for_function('window.__arcaneDebug.gameState.value.phase === "main"')
    assert await gameplay_messages() == [{"action": "no_defend", "data": {}}]
    await check_unspent()
    assert (await state(defender))["you"]["hero"]["current_life"] < you["hero"]["current_life"]
    await end_turn(attacker, defender)
    await defender.locator(".my-board .unit-img").first.click()
    await defender.locator(".context-menu").wait_for()
    assert not errors, errors
    print("PASS bound skill and scroll exchange, automatic and manual reconnect, no-defense cost and restored menus", room, flush=True)


async def run():
    async with async_playwright() as pw:
        exe = os.getenv("ARCANE_CHROMIUM")
        if not exe and Path("/usr/bin/chromium").is_file():
            exe = "/usr/bin/chromium"
        browser = await pw.chromium.launch(executable_path=exe)
        try:
            await exercise(browser)
        finally:
            await browser.close()


if __name__ == "__main__":
    asyncio.run(run())
