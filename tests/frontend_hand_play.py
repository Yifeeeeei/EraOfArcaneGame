"""Play from the rack without opening a command menu. Real two-client room."""
import asyncio
import os

from frontend_board_drag import drag
from frontend_match import add, api, async_playwright, start, state


async def play(browser):
    room, pages, errors = await start(browser)
    seat = (await state(pages[0]))['current_turn']
    page, other = pages[seat], pages[1-seat]
    equipment = page.locator('[data-slot-lane="my-equipment"]')
    active = page.locator('[data-placing-equipment]')

    async def hand(number):
        await add(room, seat, number, 'hand')
        card = page.locator(f'.hand-card[data-card-number="{number}"]').last
        await card.wait_for()
        return card

    async def elements(amounts):
        api('/api/test-room/elements', dict(room_id=room, player=seat, mode='set', elements=amounts))
        await page.wait_for_function('''m => Object.entries(m).every(([k,n]) =>
            window.__arcaneDebug.gameState.value.you.elements[k]===n)''', arg=amounts)

    async def cancel():
        await page.keyboard.press('Escape')
        await page.locator('#decision').get_by_role('button', name='取消选择', exact=True).click()
        assert not await page.locator('.card-detail-modal, .context-menu, [data-placing-equipment], .summon-target').count()

    await elements({'暗':4})
    knight = await hand('1021004')
    await knight.click(button='middle')
    assert not await page.locator('.card-detail-modal, .context-menu, .summon-target').count()
    await knight.click(button='right')
    await page.locator('.card-detail-modal').wait_for()
    await page.keyboard.press('Escape')
    await knight.click()
    assert await page.locator('.my-board .summon-target').count() == 8
    assert not await page.locator('.context-menu').count()
    # Inspecting another card during targeting must not change the choice.
    another = page.locator('.hand-card:not([data-card-number="1021004"])').first
    name = await another.locator('.fan-art img').get_attribute('alt')
    await another.click(button='right')
    assert await page.locator('.card-detail-modal h3').inner_text() == name
    await page.keyboard.press('Escape')
    assert not await page.locator('.card-detail-modal').count()
    assert await knight.get_attribute('aria-pressed') == 'true'
    assert await page.locator('.my-board .summon-target').count() == 8
    await cancel()
    assert not await page.evaluate('window.__sent.some(m=>m.action==="summon")')
    await knight.click()
    await page.locator('.my-board .summon-target[data-col="0"][data-row="0"]').click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.units[0][0]?.number==="1021004"')

    pendant = await hand('2621105')
    await pendant.click()
    assert await active.count() == 1 and await equipment.get_attribute('data-placing-equipment')
    await cancel()
    assert not await page.evaluate('window.__sent.some(m=>m.action==="equip")')
    await pendant.click()
    await active.locator('.slot').last.click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.equipment[0]?.number==="2621105"')
    assert not await active.count()
    assert await page.evaluate('window.__sent.filter(m=>m.action==="equip").length') == 1
    print('PASS right-click inspect, select companion position, equip, cancel in sidebar')

    # Angel Prayer can always be set without paying the printed play cost.
    prayer = await hand('2521110')
    await prayer.click()
    assert await active.count() == 1 and not await page.locator('.context-menu').count()
    await cancel()
    await elements({'光':2})
    modes = page.get_by_role('menu', name='选择使用方式')
    await prayer.click()
    assert await modes.get_by_role('menuitem', name='立即使用').count() == 1
    assert await modes.get_by_role('menuitem', name='免费盖放').count() == 1
    assert await modes.locator('.cost-pip img').count() == 1
    await page.locator('.context-menu-backdrop').click(position={'x':32, 'y':32})
    assert not await modes.count()
    await prayer.click()
    await page.keyboard.press('Escape')
    assert not await modes.count()
    assert not await page.evaluate('window.__sent.some(m=>m.action==="use_item")')
    await prayer.click()
    await modes.get_by_role('menuitem', name='免费盖放').click()
    assert not await page.evaluate('window.__sent.some(m=>m.action==="use_item")')
    await active.locator('.slot').first.click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.equipment[1]?.is_set_counter')
    assert (await state(page))['you']['elements']['光'] == 2
    await other.wait_for_function('window.__arcaneDebug.gameState.value.opponent.equipment[1]?.is_hidden')
    assert not (await state(other))['opponent']['equipment'][1].get('number')
    prayer = await hand('2521110')
    await prayer.click()
    await modes.get_by_role('menuitem', name='立即使用').click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["光"]===1')
    prayer = await hand('2521110')
    await drag(page, prayer, equipment)
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.equipment[2]?.is_set_counter')
    sent = await page.evaluate('window.__sent.filter(m=>m.action==="use_item").map(m=>m.data)')
    assert len(sent) == 3 and sent[0]['set_counter'] and sent[1]['normal_use'] and sent[2]['set_counter']
    assert not (await state(page)).get('pending_action')
    print('PASS single or multiple uses, cancel without committing, private counter, normal payment, drag to set')

    await elements({'气':5, '火':8})
    await page.locator('.dock-tabs').get_by_role('button', name='技能池', exact=True).click()
    skill = page.locator('.sp-card[data-card-number="3321002"]')
    await skill.click(button='right')
    await page.locator('.card-detail-modal').wait_for()
    await page.keyboard.press('Escape')
    await skill.click()
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.skills[0]?.number==="3321002"')
    await page.locator('.dock-tabs button').filter(has_text='手牌').click()
    await add(room, seat, '3121001', 'skill_slot')
    scroll = await hand('2121003')
    await page.locator('[data-slot-lane="my-skills"] .slot', has_text='火球术').click()
    await scroll.click()
    assert await scroll.evaluate('n=>n.classList.contains("boost-selected")')
    await scroll.click()
    assert not await scroll.evaluate('n=>n.classList.contains("boost-selected")')
    assert not await page.locator('.context-menu, .card-detail-modal').count()
    assert not errors, errors
    print('PASS skill pool learning, scroll boost toggle')


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM', '/usr/bin/chromium'))
        await play(browser)
        await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
