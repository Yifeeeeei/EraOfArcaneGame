"""Life Flower targets a unit, then Holy Child offers a private choice of bonuses."""
import asyncio
import os
from urllib.parse import urlencode

from frontend_board_drag import drag
from frontend_match import BASE, add, api, async_playwright, start, state


async def private_choice(actor, other, observer, kind):
    await actor.wait_for_function(
        'kind => window.__arcaneDebug.gameState.value.pending_action?.type === kind', arg=kind)
    view = await state(actor)
    for page in (other, observer):
        await page.wait_for_function(
            'rev => window.__arcaneDebug.gameState.value.revision === rev', arg=view['revision'])
        pending = (await state(page))['pending_action']
        if page is other:
            assert pending is None
        else:
            assert pending['kind'] == 'choice'
            assert pending['player_id'] == view['decision_player']
            assert not {'type', 'candidates', 'context'} & pending.keys()
            assert pending['prompt'] != view['pending_action']['prompt']
        assert not await page.locator('.field-picks, .choice-guide, .pending-card').count()
    assert not await actor.locator('.choice-submit, #decision .pending-actions button').count(), kind
    return view


async def exercise(browser):
    room, pages, errors = await start(browser)
    seat = (await state(pages[0]))['current_turn']
    actor, other = pages[seat], pages[1-seat]
    observer = await browser.new_page(ignore_https_errors=True)
    observer.on('pageerror', lambda e: errors.append(str(e)))
    await observer.goto(BASE + '/game.html?' + urlencode(
        dict(room=room, player_id='choice-observer', role='spectator')), wait_until='domcontentloaded')
    await observer.wait_for_function('window.__arcaneDebug?.gameState.value?.phase === "main"')
    api('/api/test-room/elements', dict(room_id=room, player=seat, mode='set', elements={'光': 2}))
    await add(room, seat, '1521102', 'unit', col=0, row=0)
    await add(room, seat, '1521102', 'unit', col=2, row=0)
    expected = []
    decisions = actor.locator('#decision')
    options = {
        key: decisions.get_by_role('button', name=label).and_(
            decisions.locator(f'.pending-card[data-instance-id="{key}"]'))
        for key, label in [('gain_light_load', '负载'), ('gain_life', '生命')]
    }
    for col, reward, life, load, viewport in [
        (0, 'gain_light_load', 2, 2, (1440, 1000)),
        (2, 'gain_life', 3, 1, (1280, 720)),
    ]:
        await actor.set_viewport_size(dict(width=viewport[0], height=viewport[1]))
        await add(room, seat, '1521006', 'hand')
        await drag(actor, actor.locator('.hand-card[data-card-number="1521006"]'),
                   actor.locator(f'.my-board .unit-cell[data-col="{col}"][data-row="2"]'))
        view = await private_choice(actor, other, observer, 'life_flower_buff')
        child = view['you']['units'][col][0]
        flower = view['you']['units'][col][2]
        targets = {item['instance_id'] for item in view['pending_action']['candidates']}
        assert child['instance_id'] in targets and flower['instance_id'] not in targets
        # The card's highlight must leave its art clear, with the prompt in the decision panel.
        cell = actor.locator(f'.my-board .unit-cell[data-col="{col}"][data-row="0"]')
        pick = cell.locator('[data-pick]')
        assert not (await pick.inner_text()).strip()
        assert '神圣之子' in await pick.get_attribute('aria-label')
        assert '友方' in await decisions.inner_text()
        await cell.click(position={'x': 18, 'y': 30})
        view = await private_choice(actor, other, observer, 'holy_child_bonus')
        assert view['you']['units'][col][0]['current_life'] == 2
        assert not await actor.locator('.field-picks, .choice-guide').count()
        assert '神圣之子' in await decisions.locator('.choice-source').inner_text()
        assert not await decisions.locator('.pending-card-img, .pending-position-tile').count()
        assert await actor.locator('.pending-card').count() == 2
        for option in options.values():
            assert await option.is_visible()
        target = options[reward]
        if reward == 'gain_life':
            # Deliver a second click in the same task, before the WebSocket can reply.
            await target.evaluate('el => el.addEventListener("click", () => el.click(), {once:true, capture:true})')
        await target.click()
        await actor.wait_for_function('!window.__arcaneDebug.gameState.value.pending_action')
        revision = (await state(actor))['revision']
        for client, side in [(actor, 'you'), (other, 'opponent'), (observer, 'you' if seat == 0 else 'opponent')]:
            await client.wait_for_function('rev => window.__arcaneDebug.gameState.value.revision === rev', arg=revision)
            result = (await state(client))[side]['units'][col][0]
            assert result['ultimate_used']
            assert (result['current_life'], result['elements_gain']['光']) == (life, load)
        expected.extend([[child['instance_id']], [reward]])
        sent = await actor.evaluate('window.__sent.filter(e => e.action === "resolve_action").map(e => e.data.selected)')
        assert sent == expected, sent
    assert not errors, errors
    print('PASS Life Flower and both Holy Child bonuses, private decisions, duplicate clicks ignored')


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM', '/usr/bin/chromium'))
        await exercise(browser)
        await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
