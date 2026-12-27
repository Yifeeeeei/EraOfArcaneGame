"""Exercise public and private zones, including a real binding, on all four boards."""
import asyncio
import os
from urllib.parse import urlencode

from playwright.async_api import async_playwright
from frontend_match import BASE, DECK, OUT, add, api, commit, payment, state


async def check(browser):
    room = api('/api/test-room/create', {'mode':'2v2'})['room_id']
    pages, errors = [], []
    for seat in range(5):
        page = await browser.new_page(viewport={'width':1440,'height':900}, ignore_https_errors=True)
        page.set_default_timeout(9000)
        page.on('pageerror', lambda exc: errors.append(str(exc)))
        page.on('websocket', lambda ws: ws.on('socketerror', lambda exc: errors.append(str(exc))))
        params = dict(room=room, player_id=f'zones-{seat}', player_name=f'旅法师 {seat+1}')
        if seat == 4:
            params.update(role='spectator')
        else:
            params.update(deck_code=DECK, seat=seat)
        await page.goto(BASE + '/game.html?' + urlencode(params), wait_until='domcontentloaded')
        pages.append(page)
    players, viewer = pages[:4], pages[4]
    for p in players:
        await p.get_by_role('button', name='准备', exact=True).click()
    for p in players:
        await p.get_by_role('button', name='保留手牌', exact=True).click()
        await commit(p)
    for p in pages:
        await p.wait_for_function('window.__arcaneDebug?.gameState.value?.phase === "main"')
    actor = (await state(players[0]))['active_team'] * 2 + 1
    a = players[actor]
    for seat in range(4):
        await add(room, seat, '102100'+str(seat+4), 'graveyard')
    await a.wait_for_function('window.__arcaneDebug.gameState.value.players.every(p=>p.graveyard.length)')
    for seat, page in enumerate(pages):
        s = await state(page)
        for public in s['players']:
            assert 'deck_summary' not in public
        assert await page.locator('.team-board button.deck').count() == (0 if page is viewer else 1)
        assert await page.locator('.team-board button.grave').count() == 4
        if page is viewer:
            assert 'deck_summary' not in s['you']
            continue
        await page.locator(f'.team-board[data-seat="{seat}"] button.deck').click()
        await page.locator('.pile-modal').wait_for()
        counts = await page.locator('.pile-entry-count').all_text_contents()
        assert sum(int(c.strip().strip('×')) for c in counts) == s['you']['deck_count']
        await page.locator('.pile-entry').first.press('Enter')
        await page.locator('.card-detail-modal').wait_for()
        assert not await page.locator('.card-detail-modal .detail-actions').count()
        await page.keyboard.press('Escape')
        await page.get_by_role('button', name='关闭牌堆').click()
    for page in (a, viewer):
        for seat in range(4):
            await page.locator(f'.team-board[data-seat="{seat}"] button.grave').click()
            assert await page.locator('.pile-owner').inner_text() == f'旅法师 {seat+1}'
            expected = (await state(players[seat]))['you']['graveyard'][0]['name']
            assert await page.locator('.pile-entry-name').first.inner_text() == expected
            await page.keyboard.press('Escape')
    await viewer.locator('.team-board[data-seat="3"] button.grave').click()
    await add(room, 3, '1021007', 'graveyard')
    await viewer.locator('.pile-entry-count', has_text='×2').wait_for()
    await viewer.keyboard.press('Escape')
    print('PASS own deck counts, all public graveyards, live updates, spectator privacy', flush=True)

    api('/api/test-room/elements', dict(room_id=room,player=actor,mode='set',elements={'暗':30,'无':30}))
    await add(room, actor, '3601101', 'skill_slot')
    await a.locator('.my-board .team-slot', has_text='鲜血盛宴').click(button="right")
    await a.locator('.detail-actions').get_by_role('button',name='绑定',exact=True).click()
    await commit(a)
    await a.locator('.my-board .team-unit [data-pick]').click()
    await a.get_by_role('button', name='确认选择', exact=True).click()
    await payment(a)
    await commit(a)
    bound = f'.team-board[data-seat="{actor}"] [data-rack="bound"] .team-slot'
    for page in pages:
        await page.locator(bound).wait_for()
        assert await page.locator(bound).count() == 1
        assert '绑定于' in await page.locator(bound).get_attribute('title')
        if page is not a:
            await page.locator(bound).click()
            assert not await page.locator('.card-detail-modal').count()
            await page.locator(bound).click(button="right")
            await page.locator('.card-detail-modal').wait_for()
            assert not await page.locator('.card-detail-modal .detail-actions').count()
            await page.keyboard.press('Escape')
    skill_id = await a.locator(bound).get_attribute('data-instance-id')
    assert (await state(a))['you']['hero']['bound_skills'][0]['instance_id'] == skill_id
    api('/api/test-room/card-state', dict(room_id=room,player=actor,instance_id=skill_id,horizontal=True))
    await a.locator(bound+'.horizontal').wait_for()
    api('/api/test-room/card-state', dict(room_id=room,player=actor,instance_id=skill_id,horizontal=False))
    await a.wait_for_function('!document.querySelector(".my-board [data-rack=bound] .team-slot").classList.contains("horizontal")')
    await a.locator('.dock-tabs').get_by_role('button', name='测试', exact=True).click()
    await a.locator('.test-tools-panel').wait_for()
    await a.locator('.public-log').wait_for()
    await a.locator('.dock-tabs').get_by_role('button', name='手牌').click()
    assert not await a.locator('.test-tools-panel').count()
    for w,h in [(1440,900),(1280,720),(1100,720),(1024,768),(390,844),(360,800)]:
        await a.set_viewport_size(dict(width=w,height=h))
        await a.locator(bound).scroll_into_view_if_needed()
        await a.screenshot(path=str(OUT/f'team-zones-{w}.png'),animations='disabled')
        assert await a.evaluate('document.documentElement.scrollWidth <= innerWidth')
        if w < 1100:
            assert await a.locator('.team-board-tabs .seat-health').count() == 4
            assert await a.locator('.seat-tab-stats').evaluate_all('tabs=>tabs.every(t=>t.scrollWidth<=t.parentElement.clientWidth)')
        else:
            assert await a.evaluate('document.querySelector(".dock-tabs").getBoundingClientRect().right < document.querySelector(".hand-cards").getBoundingClientRect().left')
        assert await a.locator(bound).evaluate("""el => {
            const box = el.getBoundingClientRect();
            return [...el.querySelectorAll('.combat-stat')].every(stat => {
                const r = stat.getBoundingClientRect();
                return r.bottom <= box.bottom && r.top >= box.top;
            });
        }""")
        await a.locator(bound).click(button="right")
        await a.locator('.detail-actions').get_by_role('button',name='施放',exact=True).wait_for()
        await a.keyboard.press('Escape')
    await a.locator('.my-board button.deck').click()
    await a.locator('.pile-modal').wait_for()
    await a.keyboard.press('Escape')
    other = (actor + 2) % 4
    await a.locator(f'.team-board-tabs button[data-owner-id="{other}"]').click()
    await a.locator('.team-board-visible button.grave').click()
    assert await a.locator('.pile-owner').inner_text() == f'旅法师 {other+1}'
    await a.keyboard.press('Escape')
    await players[other].close()
    await a.locator(f'.team-board-tabs [data-owner-id="{other}"].is-offline').wait_for()
    await viewer.locator(f'.team-board[data-seat="{other}"] .offline-note').wait_for()
    await a.screenshot(path=str(OUT/'team-offline.png'), animations='disabled')
    back = await browser.new_page(ignore_https_errors=True)
    params = dict(room=room, seat=other, player_id=f'zones-{other}', player_name=f'旅法师 {other+1}', deck_code=DECK)
    await back.goto(BASE + '/game.html?' + urlencode(params), wait_until='domcontentloaded')
    await back.locator('.my-board').wait_for(timeout=9500)
    for page in (a, viewer, back):
        await page.locator('.team-board.is-offline').wait_for(state='detached', timeout=4500)
    print('PASS mobile life, test tab, live seat disconnect and rejoin for players and spectators', flush=True)
    assert not errors, errors
    print('PASS binding identity, owner actions and mobile board switching', flush=True)


async def main():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM','/usr/bin/chromium'),headless=True)
        try:
            await check(browser)
        finally:
            await browser.close()


if __name__ == '__main__':
    asyncio.run(main())
