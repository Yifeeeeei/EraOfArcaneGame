"""A real search reveals only the chosen card to the opponent and a spectator."""
import asyncio
import os
import urllib.parse

from frontend_match import BASE, add, api, async_playwright, commit, payment, start, state
from frontend_board_drag import drag


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM'))
        room, pages, errors = await start(browser)
        seat = (await state(pages[0]))['current_turn']
        actor, other = pages[seat], pages[1-seat]
        observer = await browser.new_page(viewport={'width': 1366, 'height': 768})
        observer.on('pageerror', lambda e: errors.append(str(e)))
        await observer.goto(BASE + '/game.html?' + urllib.parse.urlencode(
            dict(room=room, player_id='search-observer', role='spectator')), wait_until='domcontentloaded')
        await observer.wait_for_function('window.__arcaneDebug?.gameState.value?.phase==="main"')
        await add(room, seat, '1521012', 'deck_bottom')
        await add(room, seat, '1521012', 'deck_bottom')
        await add(room, seat, '1521009', 'hand')
        api('/api/test-room/elements', dict(room_id=room, player=seat, mode='set', elements={'光': 10}))
        await actor.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["光"]===10')
        await drag(actor, actor.locator('.hand-card[data-card-number="1521009"]'),
                   actor.locator('.my-board .unit-cell[data-col="0"][data-row="0"]'))
        await payment(actor)
        await commit(actor)
        choice = actor.locator('.pending-card').filter(has_text='独角天马')
        await choice.first.wait_for()
        assert await choice.count() == 2
        for client in [other, observer]:
            assert not await client.locator('.pending-card,.search-reveal,.search-notice').count()
        await choice.first.click()
        await actor.get_by_role('button', name='确认选择', exact=True).click()
        await commit(actor)
        for client in [actor, other, observer]:
            row = client.locator('.log-entry[data-tone="search"]')
            await row.wait_for()
            assert '独角天马' in await client.locator('.search-notice').inner_text()
            assert '天马骑士' in await row.inner_text()
            assert await row.count() == 1
            await row.get_by_role('button', name='查看检索牌 独角天马').click()
            await client.locator('.card-detail-modal').wait_for()
            assert await client.locator('.card-detail-modal .card-cost [title="光辉3"]').count() == 1
            assert await client.locator('.card-detail-modal .card-gain [title="光辉2"]').count() == 1
        for client in [other, observer]:
            view = await state(client)
            assert not view['opponent'].get('revealed_hand')
            assert not view['opponent'].get('hand')
        assert not errors, errors
        print('PASS selected card visible once to both players and spectator, private choices stay private')
        await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
