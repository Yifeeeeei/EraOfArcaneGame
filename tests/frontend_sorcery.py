"""Board casts confirm sorceries on the card, retaining real target and cost choices."""
import asyncio
import os

from frontend_match import add, api, async_playwright, start, state


async def exercise(browser):
    room, pages, errors = await start(browser)
    owner = (await state(pages[0]))['current_turn']
    actor = pages[owner]
    for number in ('3611101', '3521011', '3021002', '3001002', '3321002'):
        await add(room, owner, number, 'skill_slot')
    await add(room, owner, '1121004', 'unit', row=0, col=0)
    api('/api/test-room/elements', dict(room_id=room, player=owner, mode='set',
                                       elements={'暗': 1, '光': 2, '气': 2, '水': 2}))
    await actor.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["暗"] === 1')

    def slot(name):
        return actor.locator('.my-board .slot').filter(has=actor.get_by_text(name, exact=True))

    async def casts():
        return await actor.evaluate("window.__sent.filter(x => x.action === 'cast_spell').length")

    hint = actor.locator('.sorcery-confirm')
    await actor.set_viewport_size(dict(width=1024, height=768))
    cancel = actor.locator('#decision').get_by_role('button', name='取消选择', exact=True)
    await slot('红月').click(button='right')
    await actor.locator('.card-detail-modal').wait_for()
    await actor.locator('.card-detail-overlay').click(position={'x': 4, 'y': 4})
    await slot('红月').click()
    assert await slot('红月').locator('.sorcery-confirm').is_visible()
    await slot('预见').click(button='right')
    await actor.get_by_role('dialog', name='预见', exact=True).wait_for()
    await actor.keyboard.press('Escape')
    assert await slot('红月').locator('.sorcery-confirm').is_visible()
    assert await casts() == 0
    await actor.keyboard.press('Escape')
    assert await slot('红月').locator('.sorcery-confirm').is_visible()
    await cancel.click()
    assert not await actor.locator('.sorcery-confirm, .context-menu').count()
    await slot('红月').click()
    await slot('预见').click()
    assert await hint.count() == 1 and await slot('预见').locator('.sorcery-confirm').is_visible()
    await slot('预见').click()
    await actor.locator('.payment-token').first.wait_for()
    assert not await hint.count() and await casts() == 0
    token = actor.locator('.payment-token').first
    await token.click()
    assert await token.locator('strong').inner_text() == '1'
    await slot('预见').click(button='right')
    await actor.get_by_role('dialog', name='预见', exact=True).wait_for()
    await actor.keyboard.press('Escape')
    assert await token.locator('strong').inner_text() == '1'
    assert await casts() == 0
    await actor.keyboard.press('Escape')
    assert await token.locator('strong').inner_text() == '1'
    await actor.locator('#decision').get_by_role('button', name='取消', exact=True).click()

    await slot('雷击').click()
    await actor.locator('.opponent-board .spell-target').first.wait_for()
    assert not await hint.count()
    await actor.keyboard.press('Escape')
    assert await actor.locator('.opponent-board .spell-target').count()
    await cancel.click()
    await actor.locator('.opponent-board .spell-target').first.wait_for(state='detached')

    await slot('光之庇护').click()
    assert await hint.count() == 1 and not await actor.locator('.my-board .spell-target').count()
    await slot('光之庇护').click()
    ally = actor.locator('.my-board .unit-cell[data-col="0"][data-row="0"].spell-target')
    await ally.wait_for()
    assert await casts() == 0
    await ally.click()
    await actor.wait_for_function('window.__arcaneDebug.gameState.value.you.units[0][0].statuses["防止致命"] === 1')
    assert await casts() == 1

    await actor.set_viewport_size(dict(width=1440, height=1000))
    await slot('红月').click()
    assert await casts() == 1 and await hint.count() == 1
    await slot('红月').click()
    await actor.wait_for_function('window.__arcaneDebug.gameState.value.you.skills[0].is_horizontal')
    assert not await hint.count() and await casts() == 2
    assert not await actor.evaluate('window.__arcaneDebug.actionDraft.value')
    await slot('纯净奥术').click()
    await slot('纯净奥术').click()
    await actor.locator('.pending-card[data-instance-id="水:2"]').wait_for()
    assert not await hint.count() and await casts() == 3
    assert not errors, errors
    print('PASS on-card confirmation, cancellation, switching, manual payment, target and direct casts')


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM', '/usr/bin/chromium'))
        await exercise(browser)
        await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
