"""Drag from the hand and pool against a local two-client test room."""
import asyncio
import os
from urllib.parse import urlencode

from frontend_match import BASE, DECK, add, api, async_playwright, commit, start, state


async def drag(page, card, target, *, cancel=False, valid=True, interrupt=None,
               expanded=False, blocked=None, replacing=False):
    await card.wait_for()
    src, dst = await card.bounding_box(), await target.bounding_box()
    await page.mouse.move(src['x'] + src['width'] * .42, src['y'] + src['height'] * .45)
    face = card.locator('.fan-face, .sp-face')
    if expanded:
        # Start on the part of the raised artwork that lies above the rack.
        await page.wait_for_timeout(230)
        raised = await face.bounding_box()
        y = raised['y'] + raised['height'] * .15
        assert y < src['y']
        await page.mouse.move(raised['x'] + raised['width'] * .4, y, steps=6)
    await page.mouse.down()
    x, y = dst['x'] + dst['width'] / 2, dst['y'] + dst['height'] / 2
    await page.mouse.move(x - 36, y, steps=8)
    carried = page.locator('.board-carry')
    assert await carried.count() == 1
    first = await carried.bounding_box()
    await page.mouse.move(x, y)
    last = await carried.bounding_box()
    assert abs(last['x'] - first['x'] - 36) < 1 and last['x'] + last['width'] < x
    assert last['width'] >= 90 and last['height'] > last['width']
    assert await carried.locator('.fan-card-cost, .sp-cost').count() == 1
    assert await carried.locator('.fan-art img, .sp-art img').get_attribute('alt') == await face.locator('.fan-art img, .sp-art img').get_attribute('alt')
    assert await page.locator('[data-drop-here="active"]').count() == int(valid and not blocked)
    if blocked:
        assert blocked in await carried.locator('.carry-hint').inner_text()
        assert not await page.locator('[data-drop-here]').count()
    if replacing:
        assert await target.get_attribute('data-drop-replacement') == 'active'
    if cancel:
        await page.keyboard.press('Escape')
        assert not await carried.count()
    if interrupt:
        interrupt()
        await page.locator('.board-carry').wait_for(state='detached')
    await page.mouse.up()
    assert not await page.locator('.board-carry, [data-drop-here], [data-drop-replacement], .context-menu').count()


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
    # Escape only puts down a card while dragging. Once released, cancelling
    # the summon is an explicit action in the decision panel.
    await page.keyboard.press('Escape')
    await page.locator('#decision').get_by_role('button', name='取消', exact=True).click()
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
    await page.locator('#decision').get_by_role('button', name='取消', exact=True).click()
    assert await page.evaluate('window.__sent.filter(e=>e.action==="summon").length') == 1
    await drag(page, demon, page.locator('.my-board [data-col="0"][data-row="0"]'))
    assert not await page.locator('.summon-target').count()
    await page.locator('.my-board [data-devour-card][aria-label*="元素躯壳"]').click()
    assert await page.evaluate('window.__sent.filter(e=>e.action==="summon").length') == 1
    await page.locator('.my-board .summon-target[data-col="2"][data-row="0"]').click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.units[2][0]?.number==="1621108"')
    assert not (await state(page))['you']['units'][1][0]
    print('PASS dragging starts devour without preselecting a landing cell')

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
    await drag(page, page.locator('.sp-card[data-card-number="3321003"]'), old, replacing=True)
    assert await page.evaluate('window.__arcaneDebug.skillReplaceRequest.value?.replaceId') == replace
    assert await page.evaluate('window.__sent.filter(e=>e.action==="learn_skill").length') == 1
    await page.get_by_role('button', name='确认替代', exact=True).click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.skills[2]?.number==="3321003"')
    assert not errors, errors
    print('PASS equipment, learning, explicit replacement')


async def equipment(browser):
    room, pages, errors = await start(browser)
    actor = (await state(pages[0]))['current_turn']
    page = pages[actor]
    await page.set_viewport_size({'width':2560, 'height':1600})
    lane = page.locator('[data-slot-lane="my-equipment"]')
    skills = page.locator('[data-slot-lane="my-skills"]')
    await add(room, actor, '2121010', 'hand')
    weapon = page.locator('.hand-card[data-card-number="2121010"]')
    await drag(page, weapon, lane, expanded=True, blocked='缺火焰')
    assert not await page.evaluate('window.__sent.some(e=>e.action==="equip")')
    await page.locator('.dock-tabs').get_by_role('button', name='技能池', exact=True).click()
    await drag(page, page.locator('.sp-card[data-card-number="3321002"]'), skills, expanded=True, blocked='缺大气')
    assert not await page.evaluate('window.__sent.some(e=>e.action==="learn_skill")')
    await page.locator('.dock-tabs button').filter(has_text='手牌').click()
    api('/api/test-room/elements', dict(room_id=room, player=actor, mode='set', elements={'火':9}))
    await drag(page, weapon, skills, expanded=True, valid=False)
    await drag(page, weapon, page.locator('[data-slot-lane="opponent-equipment"]'), valid=False)
    assert not await page.evaluate('window.__sent.some(e=>e.action==="equip")')
    # The engine supplies legal replacements. A tapped weapon cannot be
    # replaced, even when all four cards of other subtypes are upright.
    for number in ['2121004', '2121013', '2121106', '2621105', '2111002']:
        await add(room, actor, number, 'equipment')
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.equipment.filter(Boolean).length===5')
    first = lane.locator('[data-slot-index="0"]')
    old = await first.get_attribute('data-instance-id')
    for tapped in [True, False]:
        api('/api/test-room/card-state', dict(room_id=room, player=actor, instance_id=old, horizontal=tapped))
        await page.wait_for_function('(tapped)=>window.__arcaneDebug.gameState.value.you.equipment[0].is_horizontal===tapped', arg=tapped)
        await drag(page, weapon, first, expanded=True, blocked='没有可替换' if tapped else None, replacing=not tapped)
        assert not await page.evaluate('window.__sent.some(e=>e.action==="equip")')
    assert await page.evaluate('window.__arcaneDebug.equipmentReplaceRequest.value?.replaceId') == old
    await page.get_by_role('button', name='确认替换', exact=True).click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.equipment[0]?.number==="2121010"')
    assert await page.evaluate('window.__sent.filter(e=>e.action==="equip").length') == 1
    await add(room, actor, '2021022', 'hand')
    await add(room, actor, '2121005', 'hand')
    await page.locator('.hand-card[data-card-number="2121005"]').wait_for()
    assert not await page.locator('.hand-card[data-card-number="2121005"][data-drag-action]').count()
    await drag(page, page.locator('.hand-card[data-drag-action="set"]'), lane.locator('[data-slot-index="1"]'), replacing=True)
    assert not await page.evaluate('window.__sent.some(e=>e.action==="use_item")')
    await page.get_by_role('button', name='确认替换', exact=True).click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.equipment[1]?.is_set_counter')
    assert not errors, errors
    print('PASS raised artwork, wide table, blocked payment and replacement, equipment and counter cards')


async def team_racks(browser):
    # Empty team racks hide their individual slots. Their entire panel,
    # including the label, must remain a target for the owning seat only.
    room = api('/api/test-room/create', {'mode':'2v2'})['room_id']
    pages = []
    for seat in range(4):
        page = await browser.new_page(viewport={'width':1440, 'height':900}, ignore_https_errors=True)
        page.set_default_timeout(10000)
        params = dict(room=room, player_id=f'drag-{seat}', player_name=f'法师 {seat+1}', deck_code=DECK, seat=seat)
        await page.goto(BASE + '/game.html?' + urlencode(params), wait_until='domcontentloaded')
        pages.append(page)
    for page in pages:
        await page.get_by_role('button', name='准备', exact=True).click()
    for page in pages:
        await page.get_by_role('button', name='保留手牌', exact=True).click()
        await commit(page)
    await pages[0].wait_for_function('window.__arcaneDebug.gameState.value.phase==="main"')
    actor = (await state(pages[0]))['active_team'] * 2 + 1
    page = pages[actor]
    api('/api/test-room/elements', dict(room_id=room, player=actor, mode='set', elements={'暗':9, '气':9}))
    await add(room, actor, '2621105', 'hand')
    pendant = page.locator('.hand-card[data-card-number="2621105"]')
    await drag(page, pendant, page.locator('.team-board:not(.my-board,.opponent-board) [data-rack="equipment"]'), valid=False)
    await drag(page, pendant, page.locator('.my-board [data-rack="equipment"]'), expanded=True)
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.equipment[0]?.number==="2621105"')
    await page.locator('.dock-tabs').get_by_role('button', name='技能池', exact=True).click()
    await drag(page, page.locator('.sp-card[data-card-number="3321002"]'), page.locator('.my-board [data-rack="skills"]'))
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.skills[0]?.number==="3321002"')
    print('PASS full empty team rack accepts drops for the owning seat only')

    await page.locator('.dock-tabs').get_by_role('button', name='手牌').click()
    await add(room, actor - 1, '1621002', 'unit', col=1, row=0)
    await add(room, actor, '1621002', 'unit', col=1, row=0)
    await add(room, actor, '1621108', 'hand')
    cell = page.locator('.my-board .team-unit[data-col="1"][data-row="0"]')
    await drag(page, page.locator('.hand-card[data-card-number="1621108"]'), cell)
    await page.locator('.my-board [data-devour-card]').wait_for()
    assert await page.locator('[data-devour-card]').count() == 1
    await cell.click()
    await page.get_by_role('heading', name='选择召唤位置').wait_for()
    await cell.click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.units[1][0]?.number==="1621108"')
    assert (await state(pages[actor - 1]))['you']['units'][1][0]['number'] == '1621002'
    print('PASS team devour targets only the summoning seat and reuses the occupied cell')


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM','/usr/bin/chromium'))
        await exercise(browser)
        await equipment(browser)
        await team_racks(browser)
        await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
