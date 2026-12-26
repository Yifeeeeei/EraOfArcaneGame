"""Play a trainer and choose how to spend the two-point discount on Celtic Lion."""
import asyncio
import os
import re

from playwright.async_api import async_playwright, expect

from frontend_match import add, api, start, state


async def exercise(browser, with_earth):
    room, pages, errors = await start(browser)
    owner = (await state(pages[0]))["current_turn"]
    page = pages[owner]
    api("/api/test-room/elements", dict(room_id=room, player=owner, mode="set",
                                       elements={"火": 5, "地": int(with_earth)}))
    await add(room, owner, "1121106", "hand")
    await add(room, owner, "1121004", "hand")

    async def place(number, col):
        card = page.locator(f'.hand-card[data-card-number="{number}"]')
        await card.click()
        await page.get_by_role("menuitem", name="选择召唤位置", exact=True).click()
        await page.locator(f'.my-board .unit-cell[data-col="{col}"][data-row="0"]').click()

    await place("1121106", 0)
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.units[0][0]?.number === "1121106"')
    badge = page.locator('.hand-card[data-card-number="1121004"] .fan-card-cost')
    assert "自选 3" in await badge.inner_text()
    await place("1121004", 2)
    if with_earth:
        choices = page.locator(".payment-presets button")
        await choices.first.wait_for()
        assert await choices.count() == 2
        assert await choices.locator(".cost-pip img").count() == 3
        await expect(page.get_by_role("button", name="火焰3", exact=True)).to_be_enabled()
        await choices.filter(has_text="地脉1").click()
        assert await page.locator('[data-payment-element="地"] strong').inner_text() == "1"
        await choices.filter(has_text="火焰3").click()
        assert await page.locator('[data-payment-element="地"] strong').inner_text() == "0"
        assert not await page.evaluate("window.__sent.filter(m => m.action === 'summon').length > 1")
        await page.get_by_role("button", name="确认支付", exact=True).click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.units[2][0]?.number === "1121004"')
    sent = await page.evaluate("window.__sent.filter(m => m.action === 'summon').at(-1).data.payment")
    assert sent == {"火": 3}, sent
    pool = (await state(page))["you"]["elements"]
    assert not pool.get("火") and pool.get("地", 0) == int(with_earth), pool
    assert not errors, errors
    for client in pages:
        await client.close()


async def exercise_light_marker(browser, full=False):
    room, pages, errors = await start(browser)
    owner = (await state(pages[0]))["current_turn"]
    page = pages[owner]
    api("/api/test-room/elements", dict(room_id=room, player=owner, mode="set", elements={"无": 10}))
    await add(room, owner, "2511102", "hand")
    await page.locator('.hand-card[data-card-number="2511102"]').click()
    await page.get_by_role("menuitem", name="使用 / 装备", exact=True).click()
    await page.wait_for_function("window.__arcaneDebug.gameState.value.you.equipment[0]?.bound_skills?.length")
    ring = (await state(page))["you"]["equipment"][0]
    api("/api/test-room/card-state", dict(room_id=room, player=owner,
                                          instance_id=ring["bound_skills"][0]["instance_id"], horizontal=False))
    markers = {"火":1, "水":2, "地":1, "气":1, "光":1} if full else {"光":1}
    if full:
        for col in (0, 2):
            await add(room, 1-owner, "1121102", "unit", col=col, row=0)
    api("/api/test-room/card-state", dict(room_id=room, player=owner, instance_id=ring["instance_id"],
                                          statuses={"五虹标记:"+key:n for key,n in markers.items()}, mode="replace"))
    api("/api/test-room/elements", dict(room_id=room, player=owner, mode="set", elements={"无": 0}))
    await page.wait_for_function("window.__arcaneDebug.gameState.value.you.equipment[0].bound_skills[0].rainbow_light_markers === 1")
    skills = page.locator('[data-slot-lane="my-skills"]')
    await skills.get_by_role("button", name="下一页").click()
    await skills.locator(".slot").filter(has_text="五虹之束").click()
    await page.get_by_role("menuitem", name="施放", exact=True).click()
    await page.get_by_role("button", name="增加光标记").click()
    await page.get_by_text("当前费用 免费", exact=True).wait_for()
    hero = page.locator('.opponent-board .unit-cell[data-col="1"][data-row="1"]')
    if full:
        await expect(hero).not_to_have_class(re.compile("spell-target"))
        for elem in "火地气水":
            await page.get_by_role("button", name=f"增加{elem}标记").click()
        await expect(page.locator(".attack-power strong")).to_have_text("14")
        await expect(page.locator('[data-attack-summary="attack"]')).to_have_text("攻击 3")
        await page.get_by_role("button", name="减少地标记").click()
        await expect(page.locator(".attack-power strong")).to_have_text("4")
        await page.get_by_role("button", name="增加地标记").click()
        await page.get_by_role("button", name="增加水标记").click()
    await hero.click()
    if full:
        for col in (0, 2):
            await page.locator(f'.opponent-board .unit-cell[data-col="{col}"][data-row="0"]').click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.phase === "defense_window"')
    sent = await page.evaluate("window.__sent.filter(m => m.action === 'cast_spell').at(-1).data")
    assert sent["rainbow_markers"] == markers and not sent.get("payment"), sent
    if full:
        spell = (await state(page))["pending_spell"]
        assert len(spell["extra_targets"]) == 2 and spell["power"] == 14 and spell["attack"] == 3
    ring = (await state(page))["you"]["equipment"][0]
    assert not ring["bound_skills"][0].get("rainbow_light_markers"), ring
    assert not errors, errors
    for client in pages:
        await client.close()


async def main():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(
            executable_path=os.environ.get("ARCANE_CHROMIUM", "/usr/bin/chromium"), headless=True)
        for with_earth in (True, False):
            await exercise(browser, with_earth)
        await exercise_light_marker(browser)
        await exercise_light_marker(browser, full=True)
        await browser.close()
    print("PASS flexible mixed-element discount, payment selection, light marker and five-color attack")


if __name__ == "__main__":
    asyncio.run(main())
