"""Exercise printed devour costs and a full-board revival with two real 1v1 clients."""
import asyncio
import os
from pathlib import Path

from playwright.async_api import async_playwright

from frontend_match import add, api, commit, payment, start, state


async def exercise(browser):
    room, pages, errors = await start(browser)
    print("Devour test room", room, flush=True)
    owner = (await state(pages[0]))["current_turn"]
    page = pages[owner]
    panel = page.locator(".interaction-panel").filter(has=page.get_by_role("heading", name="选择吞噬对象"))
    confirm = panel.get_by_role("button", name="选择落点", exact=True)
    placing = page.locator(".interaction-panel").filter(has=page.get_by_role("heading", name="选择召唤位置"))
    board = page.locator(".my-board")

    async def select(number, requirement, count):
        await page.locator(f'.hand-card[data-card-number="{number}"]').click()
        await panel.wait_for()
        assert await panel.locator(".payment-cost").inner_text() == requirement
        assert await panel.locator(".pending-card").count() == count
        assert await board.locator("[data-devour-card]").count() == count
        assert not await page.locator(".opponent-board [data-devour-card], .summon-target").count()
        if await confirm.count():
            assert await confirm.is_disabled()

    def candidate(name):
        return panel.locator(".pending-card").filter(has_text=name)

    def material(name):
        return board.locator(f'[data-devour-card][aria-label*="{name}"]')

    async def summon(number, col, row, ids):
        await placing.wait_for()
        assert not await board.locator("[data-devour-card]").count()
        cell = board.locator(f'.unit-cell.summon-target[data-col="{col}"][data-row="{row}"]')
        await cell.locator(".unit-img").click()
        await payment(page)
        await commit(page)
        await page.wait_for_function("""([number,col,row]) =>
            window.__arcaneDebug.gameState.value.you.units[col][row]?.number === number""",
            arg=[number, col, row])
        sent = await page.evaluate("window.__sent.filter(m => m.action === 'summon').at(-1).data")
        assert sent["devour_ids"] == ids, sent
        grave = (await state(page))["you"]["graveyard"]
        assert all(any(card["instance_id"] == key for card in grave) for key in ids)

    api("/api/test-room/elements", dict(room_id=room, player=owner, mode="set", elements={"暗": 1, "气": 3}))
    await add(room, owner, "1611002", "unit", col=0, row=0)
    await add(room, owner, "1621002", "unit", col=1, row=0)
    await add(room, owner, "1021004", "unit", col=2, row=0)
    await add(room, owner, "2621007", "equipment")
    await add(room, owner, "1621108", "hand")
    await select("1621108", "选择 1 个暗影伙伴", 2)
    await board.locator('.unit-cell[data-col="0"][data-row="1"]').click()
    assert await panel.is_visible()
    await material("黑袍执行官").click()
    await placing.get_by_role("button", name="取消", exact=True).click()
    assert not await page.evaluate("window.__sent.some(m => m.action === 'summon')")
    await select("1621108", "选择 1 个暗影伙伴", 2)
    await candidate("黑袍执行官").click()
    await placing.get_by_role("button", name="调整吞噬").click()
    shell = await material("元素躯壳").get_attribute("data-devour-card")
    await material("元素躯壳").press("Enter")
    assert await board.locator(".summon-target").count() == 6
    await board.locator('.unit-cell[data-col="0"][data-row="0"]').click()
    assert await placing.is_visible()
    assert not await page.evaluate("window.__sent.some(m => m.action === 'summon' || m.action === 'consume')")
    await summon("1621108", 1, 0, [shell])

    wounded = (await state(page))["you"]["units"][2][0]
    api("/api/test-room/card-state", dict(room_id=room, player=owner, instance_id=wounded["instance_id"], life=1))
    await add(room, owner, "1621003", "hand")
    await select("1621003", "当前生命合计至少 3", 3)
    assert await candidate("守护骑士").locator(".pending-card-side").inner_text() == "当前生命 1"
    knight = await material("守护骑士").get_attribute("data-devour-card")
    demon = await material("恶魔之子").get_attribute("data-devour-card")
    await material("守护骑士").click()
    assert await candidate("守护骑士").get_attribute("aria-pressed") == "true"
    assert await material("守护骑士").get_attribute("data-defense-status") == "selected"
    await material("守护骑士").click()
    assert await candidate("守护骑士").get_attribute("aria-pressed") == "false"
    await candidate("守护骑士").click()
    assert await confirm.is_disabled()
    await material("恶魔之子").click()
    assert await panel.locator(".pending-info").inner_text() == "当前生命 3 / 3"
    await confirm.click()
    await summon("1621003", 2, 0, [knight, demon])

    await add(room, owner, "1021002", "unit", col=1, row=0)
    await add(room, owner, "2321013", "equipment")
    await add(room, owner, "1321010", "hand")
    await select("1321010", "大气负载合计至少 3", 2)
    mage = await material("学院导师").get_attribute("data-devour-card")
    staff = await material("驭风杖").get_attribute("data-devour-card")
    await material("学院导师").click()
    assert await confirm.is_disabled()
    await material("驭风杖").click()
    assert await panel.locator(".pending-info").inner_text() == "大气负载 4 / 3"
    await confirm.click()
    await placing.get_by_role("button", name="调整吞噬").click()
    assert await board.locator('[data-devour-card][aria-pressed="true"]').count() == 2
    await confirm.click()
    await summon("1321010", 1, 0, [mage, staff])
    await pages[1-owner].wait_for_function("""() =>
        window.__arcaneDebug.gameState.value.opponent.units[1][0]?.number === '1321010'""")
    assert not errors, errors
    print("PASS exact companion, current life, mixed load and occupied placement", room, flush=True)


async def fill_board(room, owner, page):
    units = (await state(page))["you"]["units"]
    for col, column in enumerate(units):
        for row, unit in enumerate(column):
            if not unit:
                await add(room, owner, "1021002" if (col, row) == (1, 0) else "1021001", "unit", col=col, row=row)
    await add(room, owner, "2321013", "equipment")


async def exercise_full_hand(browser):
    room, pages, errors = await start(browser)
    owner = (await state(pages[0]))["current_turn"]
    page = pages[owner]
    await fill_board(room, owner, page)
    api("/api/test-room/elements", dict(room_id=room, player=owner, mode="set", elements={"气": 3}))
    await add(room, owner, "1321010", "hand")
    await page.set_viewport_size({"width": 412, "height": 915})
    await page.locator('.mobile-jump a[href="#hand"]').click()
    await page.locator('.hand-card[data-card-number="1321010"]').click()
    board = page.locator(".my-board")
    guide = page.locator(".action-guide.choice-guide")
    confirm = guide.get_by_role("button", name="选择落点", exact=True)
    await board.locator('[data-devour-card][aria-label*="驭风杖"]').click()
    assert "大气负载 3 / 3 · 还需腾出入场位置" in await guide.inner_text()
    assert await confirm.is_disabled() and not await board.locator(".summon-target").count()
    await board.locator('[data-devour-card][aria-label*="学院导师"]').click()
    await confirm.click()
    assert await board.locator(".summon-target").count() == 1
    assert not await page.evaluate("window.__sent.some(m => m.action === 'summon' || m.action === 'consume')")
    await board.locator('.summon-target[data-col="1"][data-row="0"] .unit-img').click()
    await payment(page)
    await commit(page)
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.units[1][0]?.number === "1321010"')
    assert not errors, errors
    print("PASS mobile full board requires a companion even when equipment covers the cost", room, flush=True)


async def exercise_entry(browser):
    room, pages, errors = await start(browser)
    print("Revival test room", room, flush=True)
    owner = (await state(pages[0]))["current_turn"]
    page = pages[owner]
    panel = page.locator(".pending-action-panel")
    confirm = panel.get_by_role("button", name="确认选择", exact=True)
    await fill_board(room, owner, page)
    await add(room, owner, "1321010", "graveyard")
    await add(room, owner, "2211001", "equipment")
    await page.locator('[data-slot-lane="my-equipment"] .slot.occupied', has_text="人鱼之泪").locator('[data-command=ultimate]').click()
    await commit(page)
    await panel.locator(".pending-card", has_text="风暴奇美拉").click()
    await confirm.click()
    await commit(page)
    await page.wait_for_function('window.__arcaneDebug.pendingAction.value?.type === "entry_devour"')
    assert await panel.locator(".pending-card").count() == 2
    consume = panel.get_by_role("button", name="确认吞噬", exact=True)
    progress = panel.locator(".pending-info")
    assert await consume.is_disabled()
    staff = panel.locator(".pending-card", has_text="驭风杖")
    mage = panel.locator(".pending-card", has_text="学院导师")
    assert await staff.locator(".pending-card-side").inner_text() == "大气负载 3"
    assert await mage.locator(".pending-card-side").inner_text() == "大气负载 1 · 可腾出位置"
    staff_id = await staff.get_attribute("data-instance-id")
    mage_id = await mage.get_attribute("data-instance-id")
    mage_on_board = page.locator(f'[data-devour-card="{mage_id}"]')
    await staff.click()
    assert await progress.inner_text() == "大气负载 3 / 3 · 还需腾出入场位置"
    assert await consume.is_disabled()
    await mage_on_board.focus()
    await page.keyboard.press("Enter")
    assert await mage.get_attribute("aria-pressed") == "true"
    await staff.click()
    assert await progress.inner_text() == "大气负载 1 / 3 · 可腾出入场位置"
    assert await consume.is_disabled()
    await page.locator(f'[data-devour-card="{staff_id}"]').click()
    assert await progress.inner_text() == "大气负载 4 / 3 · 可腾出入场位置"
    assert await consume.is_enabled()
    await consume.click()
    await commit(page)
    await page.wait_for_function('window.__arcaneDebug.pendingAction.value?.type === "mermaid_tear_position"')
    stored = (await state(page))["you"]
    assert stored["units"][1][0]["instance_id"] == mage_id
    assert any(card and card["instance_id"] == staff_id for card in stored["equipment"])
    sent = await page.evaluate('window.__sent.filter(m => m.action === "resolve_action").at(-1).data')
    assert sent["selected"] == [mage_id, staff_id], sent
    assert await page.locator('.my-board [data-pick]').count() == 1
    await page.locator('.my-board [data-col="1"][data-row="0"] [data-pick]').click()
    await page.locator('.choice-submit').click()
    await commit(page)
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.units[1][0]?.number === "1321010"')
    after = (await state(page))["you"]
    assert after["units"][1][0]["current_life"] == 1
    assert {staff_id, mage_id}.issubset({card["instance_id"] for card in after["graveyard"]})
    assert all(not card or card["number"] != "2211001" for card in after["equipment"])
    assert not errors, errors
    print("PASS effect entry, real card selection, load, free space and delayed spending", room, flush=True)


async def run():
    async with async_playwright() as pw:
        exe = os.getenv("ARCANE_CHROMIUM")
        if not exe and Path("/usr/bin/chromium").is_file():
            exe = "/usr/bin/chromium"
        browser = await pw.chromium.launch(executable_path=exe)
        try:
            await exercise(browser)
            await exercise_full_hand(browser)
            await exercise_entry(browser)
        finally:
            await browser.close()


if __name__ == "__main__":
    asyncio.run(run())
