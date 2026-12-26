"""Exercise both mouse buttons without bypassing real selections or turn ownership."""
import asyncio
import os
from urllib.parse import urlencode

from playwright.async_api import async_playwright
from frontend_match import BASE, add, api, commit, payment, start, state


async def same_menu(page, card, expected="放大查看"):
    revision = (await state(page))["revision"]
    commands = []
    for mouse in ("left", "right"):
        await card.click(button=mouse)
        await page.get_by_role("menuitem", name=expected, exact=True).wait_for()
        commands.append(await page.get_by_role("menuitem").all_text_contents())
        await page.keyboard.press("Escape")
        await page.get_by_role("menu").wait_for(state="hidden")
    assert commands[0] == commands[1], commands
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
    await add(room, actor, "2621101", "equipment")
    await add(room, actor, "2021018", "hand")
    await add(room, 1 - actor, "3221106", "skill_slot")
    await a.wait_for_function("window.__arcaneDebug.gameState.value.opponent.skills.some(c => c?.number === '3221106')")

    main = a.locator(".my-board .slot", has_text="冰锥术")
    await same_menu(a, main, "施放")
    await same_menu(a, a.locator('.my-board [data-slot-lane="my-equipment"] .slot.occupied').first)
    await same_menu(a, a.locator(".my-board .unit-img").first)
    await a.locator(".dock-tabs").get_by_text("技能池", exact=True).click()
    await same_menu(a, a.locator(".sp-card").first, "学习技能")
    await a.locator(".dock-tabs button").first.click()
    trap = a.locator('.hand-card[data-card-number="2021018"]')
    await trap.focus()
    await same_menu(a, trap, "使用 / 装备")
    await trap.click(button="right")
    await a.get_by_role("menuitem", name="使用 / 装备").click()
    hidden = b.locator(".opponent-board .set-card-back")
    await hidden.click(button="right")
    assert not await b.locator(".card-detail-modal,.context-menu").count()

    # Binding and its target selection require two deliberate gestures.
    await a.locator(".my-board .slot", has_text="鲜血盛宴").click(button="right")
    await a.get_by_role("menuitem", name="绑定", exact=True).click()
    await commit(a)
    cue = a.locator("#decision.decision-needed [data-decision-cue]")
    await cue.wait_for()
    assert not await b.locator(".decision-needed").count()
    # Use the optional list here to exercise its inspection menu.
    await a.get_by_role("button",name="从列表选择").click()
    candidate = a.locator(".pending-candidates .pending-card").first
    await candidate.click(button="right")
    assert await a.get_by_role("menuitem").all_text_contents() == ["放大查看"]
    await a.keyboard.press("Escape")
    assert not await a.locator(".pending-card.selected").count()
    await candidate.click()
    await a.get_by_role("button", name="确认选择", exact=True).click()
    await payment(a)
    await commit(a)
    lane = a.locator('[data-slot-lane="my-skills"]')
    await lane.get_by_role("button", name="下一页").click()
    await same_menu(a, lane.locator(".slot.occupied").first)
    await lane.get_by_role("button", name="上一页").click()

    watcher = await browser.new_page(ignore_https_errors=True)
    watcher.on("pageerror", lambda error: errors.append(str(error)))
    await watcher.goto(BASE + "/game.html?" + urlencode(
        dict(room=room, player_id="menu-watcher", role="spectator")), wait_until="domcontentloaded")
    await watcher.locator(".slot.occupied", has_text="冰锥术").click(button="right")
    await watcher.locator(".card-detail-modal").wait_for()
    assert not await watcher.locator(".context-menu,.decision-needed").count()
    await watcher.keyboard.press("Escape")

    await a.evaluate("window.__sent=[]")
    await main.click(button="right")
    await a.get_by_role("menuitem", name="施放", exact=True).click()
    assert not await cue.count()  # the next input is on the battlefield
    await lane.locator(".slot:has(.boost-btn)").first.click(button="right")
    total = a.locator('[data-attack-summary="power"] strong')
    assert await total.inner_text() == "3"
    await a.get_by_role("menuitem", name="强化", exact=True).click()
    assert await total.inner_text() == "8"
    enemy = a.locator(".opponent-board .unit-img").first
    await enemy.click(button="right")
    await a.locator(".card-detail-modal").wait_for()
    await a.keyboard.press("Escape")
    assert await total.inner_text() == "8"
    assert not await a.evaluate("window.__sent.some(m => m.action === 'cast_spell')")
    await enemy.click()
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
    await defense.click(button="right")
    assert await b.get_by_role("menuitem").all_text_contents() == ["放大查看"]
    await b.keyboard.press("Escape")
    assert not await b.evaluate("window.__arcaneDebug.defenseSelected.value.length")
    await b.get_by_role("button", name="不防御", exact=True).click()
    await b.locator(".decision-needed").first.wait_for(state="hidden")
    assert not await b.locator(".decision-attention").count()
    assert await b.locator('.mobile-jump a[href="#decision"]').inner_text() == "决策"
    assert not errors, errors
    print("PASS menu parity, binding, hidden cards, spectator, boosts, targeting and mobile defense")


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
