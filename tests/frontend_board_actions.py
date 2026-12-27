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
        assert not await a.locator('[data-command="consume"]').count()
        assert await lion.locator('.has-aura .field-load').count() == 2
        enemy_lion = b.locator('.opponent-board .unit-cell[data-col="0"][data-row="0"]')
        await enemy_lion.locator('.has-aura .field-load').nth(1).wait_for()
        assert await enemy_lion.locator('.has-aura .field-load').count() == 2
        assert not await b.locator('.opponent-board [data-command]').count()
        assert not await a.locator('[data-command="cast"]').count()
        reserve = lion.locator('.field-reserve')
        assert await reserve.locator('.field-load').count() == 2
        cast = a.locator('[data-slot-lane="my-skills"] .slot.occupied').first
        assert '缺' in await cast.get_attribute('title')
        for w, h in [(390, 844), (920, 760), (1366, 768), (1920, 1080)]:
            await a.set_viewport_size(dict(width=w, height=h))
            for page, side in [(a, ".my-board"), (b, ".opponent-board")]:
                # Hero and companion values share a scale. Equipment can use smaller digits.
                values = page.locator(side+' .unit-cell :is(.unit-life-badge strong, .field-load, .load-total):visible')
                styles = await values.evaluate_all("""nodes=>[...new Set(nodes.map(node=>{
                    const s=getComputedStyle(node);
                    return [s.fontFamily, s.fontSize, s.fontWeight, s.lineHeight, s.fontVariantNumeric].join('|');
                }))]""")
                assert len(styles) == 1, (w, side, styles)
                assert await page.locator(side+" .unit-cell.occupied").evaluate_all("""nodes=>nodes.every(node=>{
                    const bounds=node.getBoundingClientRect();
                    const life=node.querySelector('.unit-life-badge').getBoundingClientRect();
                    const load=node.querySelector('.field-reserve')?.getBoundingClientRect();
                    return life.left - bounds.left < 4 && (!load || (bounds.right - load.right < 4 && life.right <= load.left));
                })""")
                equip = page.locator(side+' .slot .field-reserve').first
                assert await equip.evaluate("r=>r.closest('.slot').getBoundingClientRect().right-r.getBoundingClientRect().right<4")
            assert await a.locator('.my-board :is(.unit-cell,.slot).occupied').evaluate_all("""nodes=>nodes.every(node=>{
                const r=node.getBoundingClientRect();
                return !document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)?.closest('[data-command]');
            })""")
        before = await reserve.bounding_box()
        await lion.hover()
        assert '消耗' in await lion.locator('.unit-img').get_attribute('title')
        assert await reserve.bounding_box() == before
        await lion.click()
        await commit(a)
        await a.wait_for_function('window.__arcaneDebug.gameState.value.you.units[0][0].is_horizontal')
        await lion.locator('.unit-img.horizontal').wait_for()
        assert not await lion.locator('.status-badge', has_text='横置').count()
        await lion.click(button='right')
        await a.locator('.detail-status-badges .status-badge', has_text='横置').wait_for()
        await a.keyboard.press('Escape')
        assert not await lion.locator('.unit-img').get_attribute('title')
        assert await reserve.bounding_box() == before
        api('/api/test-room/elements', dict(room_id=room, player=seat, mode='set', elements={'光':5, '气':5, '无':5}))
        await a.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["光"]===5')
        await cast.click()
        await a.locator('.opponent-board .spell-target').first.wait_for()
        assert not await a.locator('.my-board [data-command]').count()
        await a.locator('#decision').get_by_role('button',name='取消选择',exact=True).click()
        assert not await a.locator('.spell-target, .context-menu, .card-detail-modal').count()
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
