"""Drag from the hand and pool against a local two-client test room."""
import asyncio
import os

from frontend_match import add, api, async_playwright, start, state


async def drag(page, card, target, *, cancel=False, valid=True, interrupt=None):
    await card.wait_for()
    src, dst = await card.bounding_box(), await target.bounding_box()
    await page.mouse.move(src['x'] + src['width'] * .42, src['y'] + src['height'] * .45)
    await page.mouse.down()
    await page.mouse.move(dst['x'] + dst['width'] / 2, dst['y'] + dst['height'] / 2, steps=8)
    assert await page.locator('.board-carry').count() == 1
    assert await page.locator('[data-drop-here="active"]').count() == int(valid)
    if cancel:
        await page.keyboard.press('Escape')
    if interrupt:
        interrupt()
        await page.locator('.board-carry').wait_for(state='detached')
    await page.mouse.up()
    assert not await page.locator('.board-carry, [data-drop-here], .context-menu').count()


async def exercise(browser):
    room, pages, errors = await start(browser)
    actor = (await state(pages[0]))['current_turn']
    page, other = pages[actor], pages[1-actor]
    api('/api/test-room/elements', dict(room_id=room, player=actor, mode='set', elements={'气':9,'暗':9}))
    await add(room, actor, '1021004', 'hand')
    knight = page.locator('.hand-card[data-card-number="1021004"][data-drag-action="summon"]').last
    cell = page.locator('.my-board [data-col="2"][data-row="2"]')
    assert not await other.locator('[data-drag-action]').count()
    await drag(page, knight, page.locator('.opponent-board [data-col="0"][data-row="0"]'), valid=False)
    await drag(page, knight, page.locator('.my-board [data-col="1"][data-row="1"]'), valid=False)
    await drag(page, knight, cell, cancel=True)
    await drag(page, knight, cell, interrupt=lambda: api('/api/test-room/elements',
        dict(room_id=room, player=actor, mode='set', elements={'气':8})))
    assert not await page.evaluate('window.__arcaneDebug.paymentRequest.value || window.__sent.some(e=>e.action==="summon")')
    await drag(page, knight, cell)
    await page.wait_for_function('window.__arcaneDebug.paymentRequest.value?.action==="summon"')
    token = page.locator('.payment-token').first
    await token.click()
    await token.click()
    await page.get_by_role('button', name='确认支付', exact=True).click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.units[2][2]?.number==="1021004"')
    print('PASS invalid targets, Escape and ambiguous payment')

    await add(room, actor, '1621002', 'unit', col=1, row=0)
    await add(room, actor, '1621108', 'hand')
    demon = page.locator('.hand-card[data-card-number="1621108"]')
    await drag(page, demon, page.locator('.my-board [data-col="2"][data-row="0"]'))
    await page.locator('.interaction-panel').get_by_role('button', name='取消', exact=True).click()
    assert await page.evaluate('window.__sent.filter(e=>e.action==="summon").length') == 1
    await drag(page, demon, page.locator('.my-board [data-col="0"][data-row="0"]'))
    await page.locator('.interaction-panel .pending-card').filter(has_text='元素躯壳').click()
    await page.locator('.interaction-panel').get_by_role('button', name='确认', exact=True).click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.units[0][0]?.number==="1621108"')
    assert not (await state(page))['you']['units'][1][0]
    print('PASS devour preserves drop position')

    # Remove the flexible element gained from the devour to test exact payment.
    api('/api/test-room/elements', dict(room_id=room, player=actor, mode='set', elements={'无':0}))
    await add(room, actor, '2621105', 'hand')
    await drag(page, page.locator('.hand-card[data-card-number="2621105"]'),
               page.locator('[data-slot-lane="my-equipment"]'))
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.equipment.some(c=>c?.number==="2621105")')
    await page.locator('.dock-tabs').get_by_role('button', name='技能池', exact=True).click()
    lane = page.locator('[data-slot-lane="my-skills"]')
    await drag(page, page.locator('.sp-card[data-card-number="3321002"]'), lane)
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.skills[0]?.number==="3321002"')
    for number in ['3221001','3121001','3621011','3021001']:
        await add(room, actor, number, 'skill_slot')
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.skills.filter(Boolean).length===5')
    old = lane.locator('[data-slot-index="2"]')
    replace = await old.get_attribute('data-instance-id')
    await drag(page, page.locator('.sp-card[data-card-number="3321003"]'), old)
    assert await page.evaluate('window.__arcaneDebug.skillReplaceRequest.value?.replaceId') == replace
    assert await page.evaluate('window.__sent.filter(e=>e.action==="learn_skill").length') == 1
    await page.get_by_role('button', name='确认替代', exact=True).click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.skills[2]?.number==="3321003"')
    assert not errors, errors
    print('PASS equipment, learning, explicit replacement')


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM','/usr/bin/chromium'))
        await exercise(browser)
        await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
