"""One main spell per side and multiple boosts, using real 1v1 clients."""
import asyncio
import os
from pathlib import Path

from playwright.async_api import async_playwright

from frontend_match import add, api, commit, confirm_card_action, payment, select_cast, start, state


async def exercise(browser):
    room, pages, errors = await start(browser)
    print("Single defense room", room, flush=True)
    actor = (await state(pages[0]))["current_turn"]
    attacker, defender = pages[actor], pages[1 - actor]
    await add(room, actor, "3321002", "skill_slot")
    await add(room, 1 - actor, "3321002", "skill_slot")
    await add(room, 1 - actor, "2121011", "hand")
    for owner in range(2):
        api("/api/test-room/elements", dict(room_id=room, player=owner, mode="set",
                                             elements={element: 30 for element in "火水气地光暗无"}))
    await attacker.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["气"] === 30')
    await select_cast(attacker, "雷击")
    await attacker.locator(".opponent-board .unit-img").first.click()
    await payment(attacker)
    await commit(attacker)
    await defender.wait_for_function("window.__arcaneDebug.showDefenseWindow.value")
    before = await state(defender)
    await defender.evaluate("window.__sent=[]")
    you = before["you"]
    skill = next(c for c in you["skills"] if c and c["number"] == "3321002")
    scroll = next(c for c in you["hand"] if c["number"] == "2121011")
    hero = you["hero"]

    def button(name):
        return defender.get_by_role("button", name=name, exact=True)

    def card(c):
        return defender.locator(f'[data-defense-card="{c["instance_id"]}"]:visible').first

    async def verify(main=None, boost=None, overexert=None):
        draft = await defender.evaluate("""() => {
            const d = window.__arcaneDebug;
            return [d.defenseSelected.value, d.defenseScrollSelected.value,
                    d.defenseBoostSelected.value, d.defenseOverexertSelected.value];
        }""")
        assert draft == [[c["instance_id"]] if c else [] for c in
                         (main if main is skill else None, main if main is scroll else None, boost, overexert)], draft
        main_text = await defender.locator('[data-defense-summary="main"]').inner_text()
        boost_text = await defender.locator('[data-defense-summary="boost"]').inner_text()
        assert main_text == "主防：" + (main["name"] if main else "未选"), main_text
        assert boost_text == "强化：" + (boost["name"] if boost else "未选"), boost_text

    submit = defender.locator('[data-defense-action="submit"]')
    cost = defender.locator('[data-defense-summary="cost"] strong').first
    async def charges():
        return await cost.locator('.cost-pip').evaluate_all('nodes => nodes.map(n=>n.title)')
    power = defender.locator('[data-defense-summary="power"] strong').first
    await verify()
    await card(skill).click()
    assert await button("2 · 强化").get_attribute("aria-current") == "step"
    assert await card(skill).get_attribute("data-defense-role") == "主防"
    await card(skill).click()
    await verify(skill)
    skill_cost = await charges()
    await card(scroll).focus()
    await defender.keyboard.press("Enter")
    await verify(skill, scroll)
    assert await card(scroll).get_attribute("data-defense-role") == "强化"
    assert await card(scroll).locator(".fan-face .hand-spell-role").inner_text() == "防御强化"
    assert not await card(scroll).locator(".card-confirm").count()
    assert await power.inner_text() == "8"
    combined = await charges()
    assert all(token in combined for token in ("大气1", "奥术1", "火焰2")), combined
    await card(scroll).click()
    await verify(skill)
    assert await charges() == skill_cost
    await card(scroll).click()
    await button("完成强化 → 透支").click()
    await card(hero).click()
    await verify(skill, scroll, hero)
    await button("减少气").click()
    assert await submit.is_disabled()
    await button("1 · 主防").click()
    assert await card(scroll).get_attribute("aria-pressed") == "false"
    await card(scroll).click()
    await verify(scroll)
    assert await card(scroll).locator(".fan-face .hand-spell-role").inner_text() == "主防"
    await card(scroll).click()
    await verify()
    assert not await card(scroll).locator(".hand-spell-role,.card-confirm").count()
    await card(scroll).click()
    await verify(scroll)
    assert set(await charges()) == {"火焰2", "奥术1"}
    await card(skill).click()
    await verify(scroll, skill)
    assert await power.inner_text() == "8"
    await card(skill).click()
    await verify(scroll)
    await button("3 · 透支").click()
    assert await submit.is_enabled()
    await button("1 · 主防").click()
    await card(scroll).click()
    await verify()
    assert await power.inner_text() == "0"
    assert await button("3 · 透支").is_disabled()
    await card(skill).click()
    await card(scroll).click()
    await button("取消选择").click()
    await verify()
    assert (await state(defender))["revision"] == before["revision"]
    assert not await defender.evaluate('window.__sent.some(m => m.action === "defend")')

    await card(skill).click()
    await card(scroll).click()
    await button("3 · 透支").click()
    assert await submit.is_enabled()
    await submit.dblclick()
    await defender.wait_for_function('window.__arcaneDebug.gameState.value.phase === "main"')
    sent = await defender.evaluate('window.__sent.filter(m => m.action === "defend")')
    assert len(sent) == 1, sent
    data = sent[0]["data"]
    assert data["skill_ids"] == [skill["instance_id"]] and data["scroll_ids"] == [], data
    assert data["boost_ids"] == [scroll["instance_id"]] and data["overexert_ids"] == [], data
    assert sum(data["payment"].values()) == 4, data
    assert not errors, errors
    print("PASS single defense, role swap, cancel, pricing and single submission", room, flush=True)


async def exercise_multiple_boosts(browser):
    room, pages, errors = await start(browser)
    print("Multiple boosts room", room, flush=True)
    actor = (await state(pages[0]))["current_turn"]
    attacker, defender = pages[actor], pages[1 - actor]
    for owner, spells in [(actor, ("3221002", "3221003")), (1 - actor, ("3221106", "3221003", "3221103"))]:
        for number in spells:
            await add(room, owner, number, "skill_slot")
        api("/api/test-room/elements", dict(room_id=room, player=owner, mode="set",
                                             elements={element: 30 for element in "水火无"}))
    await add(room, actor, "2121011", "hand")
    scroll = attacker.locator('.hand-card[data-card-number="2121011"]')
    await scroll.wait_for()
    before = (await state(attacker))["you"]
    spells = {c["number"]: c["instance_id"] for c in before["skills"] + before["hand"] if c}
    await attacker.evaluate("window.__sent = []")
    await select_cast(attacker, "冰锥术")
    assert await attacker.locator('[data-attack-summary="main"]').inner_text() == "主攻 · 冰锥术"
    total = attacker.locator('[data-attack-summary="power"] strong')
    assert await total.inner_text() == "3"
    assert not await attacker.locator(f'.my-board [data-instance-id="{spells["3221002"]}"][data-can-boost]').count()
    boost = attacker.locator(f'.my-board [data-instance-id="{spells["3221003"]}"]')
    assert await boost.get_attribute("aria-pressed") == "false"
    assert not await boost.locator("button").count()
    await boost.click()
    assert "威5" in await boost.inner_text()
    assert await total.inner_text() == "8"
    await scroll.focus()
    await attacker.locator(".fan-boost").click()
    ledger = attacker.locator(".attack-boost-list")
    assert await ledger.locator("button").count() == 2
    assert await total.inner_text() == "13"
    assert "主攻 3 ＋ 强化 10" in await attacker.locator(".attack-power").inner_text()
    await ledger.get_by_role("button", name="取消强化 火流星卷轴").click()
    assert await ledger.locator("button").count() == 1
    assert await total.inner_text() == "8"
    assert await boost.get_attribute("aria-pressed") == "true"
    await scroll.focus()
    await attacker.locator(".fan-boost").click()
    assert await total.inner_text() == "13"
    assert not await attacker.evaluate('window.__sent.some(m => m.action === "cast_spell")')
    await attacker.locator(".opponent-board .unit-img").first.click()
    if await attacker.evaluate("!!window.__arcaneDebug.paymentRequest.value"):
        assert await total.inner_text() == "13"
    await payment(attacker)
    await commit(attacker)
    await defender.wait_for_function("window.__arcaneDebug.showDefenseWindow.value")
    await total.wait_for(state="detached")
    cast = await attacker.evaluate('window.__sent.filter(m => m.action === "cast_spell").at(-1).data')
    assert cast["instance_id"] == spells["3221002"] and cast["boost_ids"] == [spells["3221003"], spells["2121011"]], cast
    assert await defender.evaluate("window.__arcaneDebug.pendingSpellView.value.power") == 13

    before = (await state(defender))["you"]
    skills = {c["number"]: c["instance_id"] for c in before["skills"] if c}
    power = defender.locator('[data-defense-summary="power"] strong').first

    def slot(number):
        return defender.locator(f'.my-board [data-defense-card="{skills[number]}"]')

    await slot("3221106").click()  # 暗流涌动
    assert "威5" in await slot("3221003").inner_text()  # 激冻寒流 adds 2 for a water main
    await slot("3221003").click()
    assert await power.inner_text() == "9"
    await slot("3221103").click()  # 水镜壁 grants a shield only as a successful main
    assert await power.inner_text() == "13"
    await defender.get_by_role("button", name="3 · 透支", exact=True).click()
    await defender.locator('[data-defense-action="submit"]').click()
    await defender.wait_for_function('window.__arcaneDebug.gameState.value.phase === "main"')
    data = await defender.evaluate('window.__sent.filter(m => m.action === "defend").at(-1).data')
    assert data["skill_ids"] == [skills["3221106"]] and data["scroll_ids"] == [], data
    assert data["boost_ids"] == [skills["3221003"], skills["3221103"]], data
    assert sum(data["payment"].values()) == 5, data
    after = (await state(defender))["you"]
    assert after["shield"] == before["shield"] == 0
    assert after["hero"]["current_life"] == before["hero"]["current_life"]
    assert all(c["is_horizontal"] for c in after["skills"] if c and c["instance_id"] in skills.values())
    assert not errors, errors
    print("PASS 13 vs 13, multiple boosts, mixed scroll, water bonus and no shield from a boost", room, flush=True)


async def exercise_free_boost(browser):
    room, pages, errors = await start(browser)
    print("Free boost room", room, flush=True)
    actor = (await state(pages[0]))["current_turn"]
    attacker, defender = pages[actor], pages[1 - actor]
    await add(room, actor, "2021015", "hand")  # 法力增强剂 C 型
    for number in ("3321002", "3321003"):
        await add(room, actor, number, "skill_slot")
    api("/api/test-room/elements", dict(room_id=room, player=actor, mode="set", elements={"无": 2}))
    await attacker.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["无"] === 2')
    await confirm_card_action(attacker.locator('.hand-card[data-card-number="2021015"]'), '使用')
    await payment(attacker)
    await commit(attacker)
    assert sum((await state(attacker))["you"]["elements"].values()) == 0
    await select_cast(attacker, "雷击")
    await attacker.locator(".my-board .slot").filter(has_text="静电脉冲").click()
    assert await attacker.locator('[data-attack-summary="power"] strong').inner_text() == "6"
    await attacker.locator(".opponent-board .unit-img").first.click()
    assert not await attacker.evaluate("window.__arcaneDebug.paymentRequest.value")
    await commit(attacker)
    await defender.wait_for_function("window.__arcaneDebug.showDefenseWindow.value")
    assert await defender.evaluate("window.__arcaneDebug.pendingSpellView.value.power") == 6
    skills = [c for c in (await state(attacker))["you"]["skills"] if c and c["number"] in ("3321002", "3321003")]
    assert len(skills) == 2 and all(c["statuses"]["冷却"] == 2 for c in skills), skills
    assert not errors, errors
    print("PASS free main and boost with empty pool, both pay cooldown", room, flush=True)


async def exercise_oracle_support(browser, companion, bonus, *, boost=False):
    room, pages, errors = await start(browser)
    actor = (await state(pages[0]))["current_turn"]
    attacker, defender = pages[actor], pages[1 - actor]
    await add(room, actor, "3321002", "skill_slot")
    await add(room, 1 - actor, "3321002", "skill_slot")
    if companion:
        await add(room, 1 - actor, companion, "unit", col=0, row=0)
    await add(room, 1 - actor, "2521111", "hand")
    for owner in range(2):
        api("/api/test-room/elements", dict(room_id=room, player=owner, mode="set",
                                             elements={element: 30 for element in "火水气地光暗无"}))
    await attacker.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["气"] === 30')
    await select_cast(attacker, "雷击")
    if companion:
        await attacker.locator('.opponent-board .unit-cell[data-col="0"][data-row="0"]').click()
    else:
        await attacker.locator(".opponent-board .unit-img").first.click()
    await payment(attacker)
    await commit(attacker)
    await defender.wait_for_function("window.__arcaneDebug.showDefenseWindow.value")
    before = (await state(defender))["you"]
    scroll = next(c for c in before["hand"] if c["number"] == "2521111")
    main = next(c for c in before["skills"] if c and c["number"] == "3321002")
    eligible = bonus > 5
    card = defender.locator(f'[data-defense-card="{scroll["instance_id"]}"]:visible').first
    await card.wait_for()
    statuses = {"main": await card.get_attribute("data-defense-status")}
    if boost or not eligible:
        await defender.locator(f'[data-defense-card="{main["instance_id"]}"]:visible').first.click()
        assert await defender.get_by_role("button", name="2 · 强化", exact=True).get_attribute("aria-current") == "step"
        statuses["boost"] = await card.get_attribute("data-defense-status")
    assert set(statuses.values()) == {"eligible" if eligible else None}, (companion, statuses)
    assert bool(scroll.get("can_defend")) == eligible
    assert bool(scroll.get("can_defense_boost")) == eligible
    if not eligible:
        assert not errors, errors
        print("PASS Oracle Glory unavailable as main or boost with support", bonus, flush=True)
        for page in pages:
            await page.context.close()
        return
    await card.click()
    assert await card.get_attribute("data-defense-role") == ("强化" if boost else "主防")
    await defender.get_by_text("待选择支援", exact=True).first.wait_for()
    await defender.get_by_role("button", name="3 · 透支", exact=True).click()
    await defender.locator('[data-defense-action="submit"]').click()
    unit = before["units"][0][0]
    support = defender.locator(f'.my-board .unit-cell[data-instance-id="{unit["instance_id"]}"] [data-pick]')
    await support.wait_for()
    assert not (await support.inner_text()).strip()
    label = await support.get_attribute("aria-label")
    assert unit["name"] in label and f"+{bonus} 威" in label
    assert (await state(defender))["you"]["elements"]["光"] == 30
    await support.click()
    assert f"+{bonus} 威" in await defender.locator("#decision").inner_text()
    await defender.locator("#decision .choice-submit").click()
    await commit(defender)
    await defender.wait_for_function('window.__arcaneDebug.gameState.value.phase === "main"')
    you = (await state(defender))["you"]
    assert you["elements"]["光"] == 26
    assert you["units"][0][0]["current_life"] == unit["current_life"]
    assert not errors, errors
    print("PASS Oracle Glory chose support before payment and blocked the attack", room, bonus, flush=True)
    for page in pages:
        await page.context.close()


async def exercise_surplus_load(browser):
    # Moonlight costs two light. A spare light is not another way to pay.
    room, pages, errors = await start(browser)
    actor = (await state(pages[0]))["current_turn"]
    attacker, defender = pages[actor], pages[1 - actor]
    await add(room, actor, "3121015", "skill_slot")
    await add(room, 1 - actor, "3521013", "skill_slot")
    await add(room, 1 - actor, "1521006", "unit", col=0, row=0)
    await add(room, 1 - actor, "1521002", "unit", col=2, row=0)
    api("/api/test-room/elements", dict(room_id=room, player=1-actor, mode="set", elements={"光": 0}))
    api("/api/test-room/elements", dict(room_id=room, player=actor, mode="set", elements={"气": 1, "火": 1}))
    await attacker.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["火"] === 1')
    await select_cast(attacker, "焚风")
    await attacker.locator('.opponent-board .unit-cell[data-col="0"][data-row="0"]').click()
    await payment(attacker)
    await commit(attacker)
    await defender.wait_for_function("window.__arcaneDebug.showDefenseWindow.value")
    flower = defender.locator('.my-board .unit-cell[data-col="0"][data-row="0"]')
    titan = defender.locator('.my-board .unit-cell[data-col="2"][data-row="0"]')
    moon = defender.locator('.my-board .slot', has_text="月之辉")
    submit = defender.locator('[data-defense-action="submit"]')
    assert await titan.locator(".board-commands.has-aura").count() == 1
    await moon.click()
    await flower.click()
    assert await submit.is_disabled()
    assert not await defender.locator(".defense-payment").count()
    await titan.click()
    for step, available in enumerate((3, 2, 3)):
        if step:
            await flower.click()
        assert await submit.is_enabled()
        assert not await defender.locator(".defense-payment").count()
        assert await defender.locator('[data-defense-summary="cost"] strong').last.locator(f'[title="光辉{available}"]').count()
    await submit.click()
    await defender.wait_for_function('window.__arcaneDebug.gameState.value.phase === "main"')
    sent = await defender.evaluate('window.__sent.filter(m=>m.action==="defend")')
    assert len(sent) == 1 and sent[0]["data"]["payment"] == {"光": 2}, sent
    assert len(sent[0]["data"]["overexert_ids"]) == 2
    you = (await state(defender))["you"]
    assert not you["elements"].get("光", 0)
    assert you["units"][0][0]["is_horizontal"] and you["units"][2][0]["is_horizontal"]
    assert not errors, errors
    print("PASS exact and surplus light pay two, shortage blocks, no unused load retained", room, flush=True)
    for page in pages:
        await page.context.close()


async def run():
    async with async_playwright() as pw:
        exe = os.getenv("ARCANE_CHROMIUM")
        if not exe and Path("/usr/bin/chromium").is_file():
            exe = "/usr/bin/chromium"
        browser = await pw.chromium.launch(executable_path=exe)
        try:
            await exercise(browser)
            await exercise_surplus_load(browser)
            await exercise_multiple_boosts(browser)
            await exercise_free_boost(browser)
            await exercise_oracle_support(browser, None, 0)
            await exercise_oracle_support(browser, "1021005", 5)  # 内阁巫师 · 2 血 3 负载
            await exercise_oracle_support(browser, "1021003", 6, boost=True)  # 誓约巫师 · 3 血 3 负载
            await exercise_oracle_support(browser, "1121102", 8)  # 火山谷底巨兽 · 5 血 3 负载
        finally:
            await browser.close()


if __name__ == "__main__":
    asyncio.run(run())
