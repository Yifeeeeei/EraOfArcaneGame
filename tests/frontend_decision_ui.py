"""Exercise play, cancellation and inspection without bypassing turn ownership."""
import asyncio
import os
from urllib.parse import urlencode

from playwright.async_api import async_playwright
from frontend_match import BASE, add, api, commit, payment, start, state


async def check_detail(page, card, name):
    revision = (await state(page))["revision"]
    await card.click(button="right")
    await page.get_by_role("dialog", name=name, exact=True).wait_for()
    assert not await page.locator(".context-menu").count()
    await page.keyboard.press("Escape")
    await page.locator(".card-detail-modal").wait_for(state="hidden")
    assert (await state(page))["revision"] == revision


async def check(browser):
    room, pages, errors = await start(browser, init_script="""
        new MutationObserver(() => {
            if (document.querySelector('[data-mode="mulligan"] .decision-needed [data-decision-cue]'))
                window.sawMulliganCue = true;
        }).observe(document, {childList: true, subtree: true});
    """)
    actor = (await state(pages[0]))["current_turn"]
    a, b = pages[actor], pages[1 - actor]
    for seat, page in enumerate(pages):
        assert await page.evaluate("!!window.sawMulliganCue")
        assert not await page.locator(".decision-needed").count()
        api("/api/test-room/elements", dict(room_id=room, player=seat, mode="set",
                                            elements={e: 30 for e in "火水气地光暗无"}))

    await add(room, actor, "3221002", "skill_slot")
    await add(room, actor, "3221003", "skill_slot")
    await add(room, actor, "3601101", "skill_slot")
    await add(room, actor, "3021003", "skill_slot")
    await add(room, actor, "2621101", "equipment")
    await add(room, actor, "2021018", "hand")
    await add(room, 1 - actor, "3221106", "skill_slot")
    await a.wait_for_function("window.__arcaneDebug.gameState.value.opponent.skills.some(c => c?.number === '3221106')")

    main = a.locator(".my-board .slot", has_text="冰锥术")
    await main.click(button="middle")
    assert not await a.locator(".card-detail-modal,.context-menu,.spell-target").count()
    await check_detail(a, main, "冰锥术")
    gear = a.locator('.my-board [data-slot-lane="my-equipment"] .slot.occupied').first
    await check_detail(a, gear, "黑松木魔杖")
    assert not await gear.locator('[data-command="consume"]').count()
    await gear.click()
    await a.wait_for_function("window.__arcaneDebug.gameState.value.you.equipment[0].is_horizontal")
    assert (await state(a))["you"]["elements"]["暗"] == 31
    await gear.click()
    assert not await a.locator(".card-detail-modal").count()
    await check_detail(a, gear, "黑松木魔杖")
    await check_detail(a, a.locator(".my-board .unit-img").first, (await state(a))["you"]["hero"]["name"])
    await a.locator(".dock-tabs").get_by_text("技能池", exact=True).click()
    pool_card = a.locator(".sp-card").first
    await check_detail(a, pool_card, await pool_card.locator(".sp-name").inner_text())
    await a.locator(".dock-tabs button").first.click()
    trap = a.locator('.hand-card[data-card-number="2021018"]')
    await trap.focus()
    await check_detail(a, trap, "奥术符文")
    await trap.click()
    assert await trap.locator('.card-confirm').inner_text() == '盖放'
    assert not await b.locator(".opponent-board .set-card-back").count()
    await trap.click()
    hidden = b.locator(".opponent-board .set-card-back")
    for button in ("left", "middle", "right"):
        await hidden.click(button=button)
        assert not await b.locator(".card-detail-modal,.context-menu").count()

    # Binding and its target selection require two deliberate gestures.
    await a.locator(".my-board .slot", has_text="鲜血盛宴").locator('[data-command="ultimate"]').click()
    await commit(a)
    cue = a.locator("#decision.decision-needed [data-decision-cue]")
    await cue.wait_for()
    assert not await b.locator(".decision-needed").count()
    # Inspecting a pending target keeps it selected. The list controls still work.
    await a.get_by_role("button",name="从列表选择").click()
    candidate = a.locator(".pending-candidates .pending-card").first
    await candidate.click()
    assert await candidate.get_attribute("aria-pressed") == "true"
    await check_detail(a, candidate, (await state(a))["you"]["hero"]["name"])
    assert await candidate.get_attribute("aria-pressed") == "true"
    await a.keyboard.press("Escape")
    assert await candidate.get_attribute("aria-pressed") == "true"
    await a.locator("#decision").get_by_role("button", name="取消选择", exact=True).click()
    assert not await a.locator(".context-menu").count()
    assert not await a.locator(".pending-card.selected").count()
    await a.locator("#decision").get_by_role("button", name="收起列表", exact=True).click()
    assert not await candidate.count()
    await a.get_by_role("button",name="从列表选择").click()
    await candidate.click()
    await a.locator("#decision").get_by_role("button", name="确认发动", exact=True).click()
    await payment(a)
    await commit(a)
    lane = a.locator('[data-slot-lane="my-skills"]')
    await lane.get_by_role("button", name="绑定技能").click()
    await check_detail(a, lane.locator(".slot.occupied").first, "鲜血盛宴")
    await lane.get_by_role("button", name="技能", exact=True).click()

    watcher = await browser.new_page(ignore_https_errors=True)
    watcher.on("pageerror", lambda error: errors.append(str(error)))
    await watcher.goto(BASE + "/game.html?" + urlencode(
        dict(room=room, player_id="menu-watcher", role="spectator")), wait_until="domcontentloaded")
    watched = watcher.locator(".slot.occupied", has_text="冰锥术")
    await watched.click()
    assert not await watcher.locator(".card-detail-modal").count()
    await watched.click(button="right")
    await watcher.locator(".card-detail-modal").wait_for()
    assert not await watcher.locator(".context-menu,.decision-needed").count()
    await watcher.keyboard.press("Escape")

    # The first click arms a targetless sorcery. Canceling it cannot spend a use.
    sorcery = lane.locator(".slot", has_text="冥想")
    before = (await state(a))["you"]["elements"]["无"]
    await a.evaluate("window.__sent=[]")
    assert not await lane.locator('[data-command="cast"]').count()
    await sorcery.click()
    assert await sorcery.locator(".sorcery-confirm").inner_text() == "释放"
    assert not await a.locator(".context-menu,.card-detail-modal").count()
    await check_detail(a, sorcery, "冥想")
    assert await sorcery.locator(".sorcery-confirm").is_visible()
    await a.locator("#decision").get_by_role("button", name="取消选择", exact=True).click()
    assert not await a.locator(".context-menu,.card-detail-modal,.sorcery-confirm").count()
    assert not await a.evaluate("window.__sent.some(m => m.action === 'cast_spell')")
    await sorcery.click()
    assert await sorcery.locator(".sorcery-confirm").is_visible()
    assert not await a.evaluate("window.__sent.some(m => m.action === 'cast_spell')")
    await sorcery.click()
    await a.wait_for_function("n => window.__arcaneDebug.gameState.value.you.elements['无'] === n + 1", arg=before)
    assert await a.evaluate("window.__sent.filter(m => m.action === 'cast_spell').length") == 1
    assert not await a.locator(".action-review").count()
    await sorcery.click()
    assert not await a.locator(".card-detail-modal,.sorcery-confirm").count()
    await check_detail(a, sorcery, "冥想")

    # A ready sorcery and a tapped attack spell are both invalid boosts.
    await add(room, actor, "3021002", "skill_slot")
    await add(room, actor, "3121001", "skill_slot")
    ready = lane.locator(".slot", has_text="预见")
    tapped = lane.locator(".slot", has_text="火球术")
    api("/api/test-room/card-state", dict(room_id=room, player=actor,
                                         instance_id=await tapped.get_attribute("data-instance-id"), horizontal=True))
    await tapped.locator(".slot-img.horizontal").wait_for()
    assert await ready.locator(".slot-img:not(.horizontal)").count() == 1
    for card in (a.locator(".opponent-board .slot.occupied").first, a.locator(".opponent-board .unit-img").first):
        await card.click()
        assert not await a.locator(".card-detail-modal").count()

    # Ineligible left clicks are inert. Right-click inspection keeps the attack draft.
    await a.evaluate("window.__sent=[]")
    total = a.locator('[data-attack-summary="power"] strong')
    enemy = a.locator(".opponent-board .unit-img").first
    boost = lane.locator(".slot", has_text="激冻寒流")
    await main.click()
    assert not await cue.count()  # the next input is on the battlefield
    assert await total.inner_text() == "3"
    await boost.click()
    assert await total.inner_text() == "8"
    for invalid in (ready, tapped, main, a.locator(".hand-card").first, a.locator(".opponent-board .slot.occupied").first):
        await invalid.click()
        assert not await a.locator(".card-detail-modal,.sorcery-confirm,.context-menu").count()
        assert await total.inner_text() == "8"
        assert await main.get_attribute("data-spell-role") == "主攻"
        assert await boost.get_attribute("data-spell-role") == "强化"
        assert await a.locator(".opponent-board .spell-target").count()
    assert not await a.evaluate("window.__sent.some(m => m.action === 'cast_spell')")
    await check_detail(a, ready, "预见")
    await check_detail(a, tapped, "火球术")
    await check_detail(a, enemy, await enemy.get_attribute("alt"))
    assert await total.inner_text() == "8"
    assert await main.get_attribute("data-spell-role") == "主攻"
    assert await boost.get_attribute("data-spell-role") == "强化"
    assert await a.locator(".opponent-board .spell-target").count()
    await enemy.click(button="middle")
    await a.keyboard.press("Escape")
    assert await total.inner_text() == "8"
    assert await a.locator(".opponent-board .spell-target").count()
    assert not await a.locator(".card-detail-modal,.context-menu").count()
    await a.locator("#decision").get_by_role("button", name="取消选择", exact=True).click()
    assert not await a.locator(".card-detail-modal,.context-menu,.spell-target").count()
    assert not await total.count()
    assert not await a.evaluate("window.__sent.some(m => m.action === 'cast_spell')")
    await main.click()
    assert await total.inner_text() == "3"
    await boost.click()
    assert await total.inner_text() == "8"
    await enemy.click()
    assert not await a.locator(".card-detail-modal,.context-menu").count()
    if await a.evaluate("!!window.__arcaneDebug.paymentRequest.value"):
        assert await cue.inner_text() == "支付费用"
    await payment(a)
    await commit(a)

    await b.wait_for_function("window.__arcaneDebug.showDefenseWindow.value")
    panel = b.locator("#decision.decision-needed")
    await panel.wait_for()
    assert await panel.locator("[data-decision-cue]").inner_text() == "选择防御"
    assert await panel.locator(".decision-callout").inner_text() == "待你操作"
    assert await b.locator(".match-status > .decision-attention").inner_text() == "待你操作：选择防御"
    # The border and banner must stay prominent after the arrival animation
    # finishes, even when the player takes time to examine their cards.
    await panel.evaluate("el => Promise.all(el.getAnimations().map(animation => animation.finished))")
    assert await panel.evaluate("el => getComputedStyle(el).borderTopColor") == "rgb(255, 209, 125)"
    assert await panel.locator(".workspace-heading").evaluate(
        "el => getComputedStyle(el).backgroundImage !== 'none'")
    await a.wait_for_function("!window.__arcaneDebug.actionBusy.value")
    assert not await a.locator(".decision-needed,.decision-attention").count()
    await watcher.wait_for_function("window.__arcaneDebug.gameState.value.phase === 'defense_window'")
    assert not await watcher.locator(".decision-needed,.decision-attention").count()
    await watcher.close()

    await b.set_viewport_size({"width": 390, "height": 844})
    await b.emulate_media(reduced_motion="reduce")
    mobile_cue = b.locator('.mobile-jump .decision-needed[href="#decision"]')
    await mobile_cue.wait_for()
    assert await mobile_cue.inner_text() == "待操作"
    assert await mobile_cue.evaluate("el => getComputedStyle(el).backgroundColor") == "rgb(255, 209, 125)"
    assert await panel.evaluate("el => getComputedStyle(el).animationName === 'none'")
    assert await panel.evaluate("el => getComputedStyle(el).borderTopColor") == "rgb(255, 209, 125)"
    assert not await a.locator(".decision-needed,.decision-attention").count()
    defense = b.locator(".my-board .slot.occupied").first
    await check_detail(b, defense, "暗流涌动")
    assert not await b.evaluate("window.__arcaneDebug.defenseSelected.value.length")
    # In a defense window, the same left click selects a spell instead of inspecting it.
    await defense.click()
    assert await defense.get_attribute("data-defense-role") == "主防"
    assert not await b.locator(".card-detail-modal,.context-menu").count()
    await check_detail(b, defense, "暗流涌动")
    assert await defense.get_attribute("data-defense-role") == "主防"
    await b.keyboard.press("Escape")
    assert await defense.get_attribute("data-defense-role") == "主防"
    await panel.get_by_role("button", name="取消选择", exact=True).click()
    assert not await b.locator(".card-detail-modal,.context-menu").count()
    assert not await b.evaluate("window.__arcaneDebug.defenseSelected.value.length")
    await b.get_by_role("button", name="不防御", exact=True).click()
    await b.locator(".decision-needed").first.wait_for(state="hidden")
    assert not await b.locator(".decision-attention").count()
    assert await b.locator('.mobile-jump a[href="#decision"]').inner_text() == "决策"
    assert not errors, errors
    print("PASS direct consumption, right-click inspection, side-panel cancellation, binding, private cards, sorceries, targeting and mobile defense")


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(
            executable_path=os.getenv("ARCANE_CHROMIUM", "/usr/bin/chromium"), headless=True)
        try:
            await check(browser)
        finally:
            await browser.close()


if __name__ == "__main__":
    asyncio.run(run())
