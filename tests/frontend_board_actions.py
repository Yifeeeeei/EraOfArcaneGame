"""Real card commands, including disabled actions and the opponent's view."""
from frontend_match import add, api, async_playwright, asyncio, commit, os, start, state


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM', '/usr/bin/chromium'))
        room, pages, errors = await start(browser)
        seat = (await state(pages[0]))['current_turn']
        a, b = pages[seat], pages[1-seat]
        await add(room, seat, '1121004', 'unit', col=0, row=0)
        await add(room, seat, '1211002', 'unit', col=2, row=0)
        await add(room, seat, '3321002', 'skill_slot')
        await add(room, seat, '2521007', 'equipment')
        await a.wait_for_function('window.__arcaneDebug.gameState.value.you.equipment[0]?.number==="2521007"')
        lion = a.locator('.my-board .unit-cell[data-col="0"][data-row="0"]')
        consume = lion.locator('[data-command="consume"]')
        assert await lion.locator('.has-aura .field-load').count() == 2
        assert await b.locator('.opponent-board .has-aura .field-load').count() == 2
        assert not await b.locator('.opponent-board [data-command]').count()
        cast = a.locator('.my-board [data-command="cast"]')
        assert await cast.is_disabled() and '缺' in await cast.get_attribute('title')
        for w, h in [(920, 760), (1366, 768), (1920, 1080)]:
            await a.set_viewport_size(dict(width=w, height=h))
            assert await a.locator('.my-board :is(.unit-cell,.slot).occupied').evaluate_all("""nodes=>nodes.every(node=>{
                const r=node.getBoundingClientRect();
                return !document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)?.closest('[data-command]');
            })""")
        await consume.click()
        await commit(a)
        await a.wait_for_function('window.__arcaneDebug.gameState.value.you.units[0][0].is_horizontal')
        assert await consume.is_disabled() and '横置' in await consume.get_attribute('title')
        api('/api/test-room/elements', dict(room_id=room, player=seat, mode='set', elements={'光':5, '气':5, '无':5}))
        await a.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["光"]===5')
        await cast.click()
        await a.locator('.opponent-board .spell-target').first.wait_for()
        assert not await a.locator('.my-board [data-command]').count()
        await a.keyboard.press('Escape')
        ultimate = a.locator('[data-slot-lane="my-equipment"] [data-command="ultimate"]')
        await ultimate.click()
        await a.locator('.payment-token').first.wait_for()
        await a.get_by_role('button', name='取消', exact=True).click()
        await a.locator('.my-board [data-command="per_turn"]').click()
        await commit(a)
        await a.locator('.my-board .field-picks [data-pick]').first.click()
        await a.locator('.choice-submit').click()
        await commit(a)
        await b.locator('.vfx-label').filter(has_text='利维坦').first.wait_for()
        assert not errors, errors
        print('PASS field controls, both seats, cast and payment, staged ability and public feedback')
        await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
