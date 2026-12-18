"""Two clients allocate Natural Communion loads using only eligible companions."""
import asyncio
import os

from playwright.async_api import async_playwright, expect
from frontend_match import add, api, commit, payment, start, state


async def exercise(browser):
    room, pages, errors = await start(browser)
    owner = (await state(pages[0]))['current_turn']
    a, b = pages[owner], pages[1 - owner]
    api('/api/test-room/elements', dict(room_id=room, player=owner, mode='set', elements={'地': 2}))
    for col, number in enumerate(('1421101', '1421102', '1421005')):
        await add(room, owner, number, 'unit', col=col, row=0)
    await a.locator('.my-board .unit-cell[data-col="2"][data-row="0"] .unit-img').click()
    await a.get_by_role('menuitem', name='消耗', exact=True).click()
    await commit(a)
    await add(room, owner, '2421105', 'hand')
    await a.locator('.hand-card[data-card-number="2421105"]').click()
    await a.get_by_role('menuitem', name='使用 / 装备', exact=True).click()
    await payment(a)
    await commit(a)
    choices = a.locator('.pending-card:visible')
    await expect(choices).to_have_count(2)
    one = choices.filter(has_text='岩壁刺球')
    two = choices.filter(has_text='翡翠守卫')
    await one.click()
    await two.click()
    row = a.locator('.communion-row')
    await expect(row.locator('b')).to_have_text(['2', '1'])
    await row.get_by_role('button', name='向左转移1点地脉负载').click()
    await expect(row.locator('b')).to_have_text(['3', '0'])
    await expect(row.locator('button').first).to_be_disabled()
    await two.click()
    await expect(row).to_have_count(0)
    await two.click()
    await expect(row.locator('b')).to_have_text(['2', '1'])
    await row.get_by_role('button', name='向右转移1点地脉负载').click()
    await expect(row.locator('b')).to_have_text(['1', '2'])
    await a.locator('.pending-actions .btn-success:visible').click()
    await commit(a)
    for page, side in [(a, 'you'), (b, 'opponent')]:
        await page.wait_for_function(f'__arcaneDebug.gameState.value.{side}.units[0][0].elements_gain["地"] === 1')
        units = (await state(page))[side]['units']
        assert [col[0]['elements_gain']['地'] for col in units] == [1, 2, 3]
        assert units[2][0]['is_horizontal']
    assert not errors, errors
    print('PASS upright partners and redistribution on both clients', room)


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM'))
        try:
            await exercise(browser)
        finally:
            await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
