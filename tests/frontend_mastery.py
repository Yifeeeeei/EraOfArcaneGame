"""Issue 194. Two real clients, with test-room APIs only for setup."""
import asyncio
import os

from playwright.async_api import async_playwright
from frontend_match import add, api, commit, payment, select_cast, start, state


def button(page, name):
    return page.get_by_role("button", name=name, exact=True)


def cell(page, col, row):
    return page.locator(f'.opponent-board .unit-cell[data-col="{col}"][data-row="{row}"].spell-target')


async def duel(browser, number):
    room, pages, errors = await start(browser)
    actor = (await state(pages[0]))["current_turn"]
    a, b = pages[actor], pages[1 - actor]
    await add(room, actor, number, "skill_slot")
    api("/api/test-room/elements", dict(room_id=room, player=actor, mode="set", elements={"地": 4, "火": 4}))
    await a.wait_for_function("window.__arcaneDebug.gameState.value.you.elements['地'] === 4")
    return room, actor, a, b, errors


async def burrow(browser, level, count):
    room, actor, a, b, errors = await duel(browser, "3421107")
    for col, row in [(1, 0), (0, 2), (2, 1)]:
        await add(room, 1-actor, "1021001", "unit", col=col, row=row)
    skill = next(c for c in (await state(a))["you"]["skills"] if c and c["number"] == "3421107")
    api("/api/test-room/card-state", dict(room_id=room, player=actor, instance_id=skill["instance_id"],
                                         statuses={"精通": level}, mode="replace"))
    await a.wait_for_function("n=>window.__arcaneDebug.gameState.value.you.skills.some(c=>c?.extra_splash_limit===n)", arg=level)
    await select_cast(a, "破土而出")
    await cell(a, 1, 0).click()
    for col in [0, 2][:count]:
        assert not await cell(a, 1, 0).count()
        await cell(a, col, 1).click()
    if count < level:
        await button(a, "结束追加" if count else "跳过追加目标").click()
    await payment(a)
    await commit(a)
    await b.wait_for_function("window.__arcaneDebug.gameState.value.phase==='defense_window'")
    spell = (await state(b))["pending_spell"]
    extra = spell.get("extra_targets") or []
    affected = {(p["col"], p["row"]) for p in spell["affected_positions"]}
    assert ((0, 2) in affected) == (count > 0)
    assert ((2, 2) in affected) == (count == 2)
    assert [t["position"] for t in extra] == [{"col": c, "row": 1} for c in [0, 2][:count]], extra
    before = (await state(b))["you"]["units"][1][1]["current_life"]
    await button(b, "不防御").click()
    await commit(b)
    await b.wait_for_function("window.__arcaneDebug.gameState.value.phase==='main'")
    after = (await state(b))["you"]["units"][1][1]["current_life"]
    assert before - after == 1 + count, (level, count, before, after)
    assert not errors, errors
    await a.close()
    await b.close()
    print("PASS burrow", level, count, flush=True)


async def choose(page, side, col, row):
    await page.locator(f'.{side}-board [data-col="{col}"][data-row="{row}"] [data-pick]').click()
    await page.locator(".choice-submit").click()
    await commit(page)


async def fox(browser, other=False, decline=False):
    room, actor, a, b, errors = await duel(browser, "3121001")
    await add(room, 1-actor, "1221114", "unit", col=1, row=0)
    await add(room, 1-actor, "1021001", "unit", col=2, row=0)
    if other:
        await add(room, 1-actor, "3221008", "skill_slot")
    water = 4 if other else 0
    api("/api/test-room/elements", dict(room_id=room, player=1-actor, mode="set", elements={"水": water}))
    await select_cast(a, "火球术")
    await cell(a, 2 if decline else 1, 0).click()
    await payment(a)
    await commit(a)
    react = button(b, "选择响应牌")
    await react.wait_for()
    if decline:
        await button(b, "不防御").click()
        await commit(b)
        await b.wait_for_function("window.__arcaneDebug.gameState.value.phase==='main'")
        you = (await state(b))["you"]
        assert not you["units"][1][0]["ultimate_used"] and not you["elements"].get("水")
    else:
        await react.click()
        you = (await state(b))["you"]
        def candidate(card):
            return b.locator(f'[data-defense-card="{card["instance_id"]}"][data-defense-status=eligible]:visible').first
        if other:
            await candidate(next(c for c in you["skills"] if c and c["number"] == "3221008")).wait_for()
        await b.locator('.my-board [data-col="1"][data-row="0"] [data-pick].react').click()
        await button(b, "确认响应").click()
        await choose(b, "my", 0, 2)
        await choose(a, "opponent", 2, 0)
        await b.wait_for_function("window.__arcaneDebug.gameState.value.pending_spell?.target.position.col===2")
        you = (await state(b))["you"]
        assert you["units"][0][2]["ultimate_used"] and you["elements"]["水"] == water+2
        assert not you["units"][0][2].get("can_react")
        if not other:
            assert not await react.is_visible()
    assert not errors, errors
    await a.close()
    await b.close()
    print("PASS fox", other, decline, flush=True)


async def main():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get("ARCANE_CHROMIUM", "/usr/bin/chromium"))
        for level, count in [(0, 0), (1, 1), (2, 2), (2, 1), (1, 0)]:
            await burrow(browser, level, count)
        await fox(browser)
        await fox(browser, other=True)
        await fox(browser, decline=True)
        await browser.close()


if __name__ == "__main__":
    asyncio.run(main())
