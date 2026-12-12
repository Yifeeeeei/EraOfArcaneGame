"""Select a non-default payment for a fixed-cost ultimate through the real action menu."""
import asyncio
import os
import re

from playwright.async_api import async_playwright
from frontend_match import add, api, commit, start, state


async def exercise(browser):
    room, pages, errors = await start(browser)
    owner = (await state(pages[0]))['current_turn']
    page = pages[owner]
    await add(room, owner, '2521007', 'equipment')
    api('/api/test-room/elements', dict(room_id=room, player=owner, mode='set', elements={'光':5, '无':5}))
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["光"]===5')
    lamp = page.locator('[data-slot-lane="my-equipment"] .slot.occupied', has_text='蓝晶灯盏')
    ultimate = page.get_by_role('menuitem', name=re.compile('绝技'))
    token = page.locator('.payment-token').filter(has=page.locator('span', has_text='奥术'))
    await lamp.click()
    await ultimate.click()
    await token.click()
    await page.get_by_role('button', name='取消', exact=True).click()
    assert not await page.evaluate('window.__sent.some(r=>r.action==="use_ability")')
    await lamp.click()
    await ultimate.click()
    for _ in range(5):
        await token.click()
    await page.get_by_role('button', name='支付并提交', exact=True).click()
    await commit(page)
    await page.wait_for_function('window.__arcaneDebug.gameState.value.you.equipment[0].ultimate_used')
    pool = (await state(page))['you']['elements']
    assert pool['光'] == 5 and not pool.get('无'), pool
    assert await page.evaluate('window.__sent.filter(r=>r.action==="use_ability").length') == 1
    assert not errors, errors
    print('PASS lamp ultimate: cancel, pay 5 arcane exactly once, preserve 5 light')


async def main():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM'))
        try:
            await exercise(browser)
        finally:
            await browser.close()


if __name__ == '__main__':
    asyncio.run(main())
