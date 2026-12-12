"""Check the lethal batch rule in both 1v1 clients."""
import asyncio
import os
from pathlib import Path

from playwright.async_api import async_playwright
from frontend_match import add, api, commit, payment, select_cast, start, state


async def exercise(browser, companion, name):
    room, pages, errors = await start(browser)
    actor = (await state(pages[0]))['current_turn']
    attacker, defender = pages[actor], pages[1 - actor]
    print("Lethal batch room", room, name, flush=True)

    def set_one_life(seat, card):
        api('/api/test-room/card-state', dict(room_id=room, player=seat,
                                             instance_id=card['instance_id'], life=1))

    for seat, page in enumerate(pages):
        set_one_life(seat, (await state(page))['you']['hero'])
    await add(room, 1 - actor, companion, 'unit', col=1, row=0)
    await defender.wait_for_function('window.__arcaneDebug.gameState.value.you.units[1][0]')
    set_one_life(1 - actor, (await state(defender))['you']['units'][1][0])
    api('/api/test-room/elements', dict(room_id=room, player=actor, mode='set', elements={'气': 4}))
    await add(room, actor, '3321011', 'skill_slot')
    await select_cast(attacker, '撕裂长空')
    await attacker.locator('.opponent-board').get_by_alt_text(name, exact=True).click()
    await payment(attacker)
    await commit(attacker)
    await defender.get_by_role('button', name='不防御', exact=True).click()
    await commit(defender)
    for page in pages:
        await page.locator('.result-scene').wait_for()
        view = await state(page)
        assert view['phase'] == 'game_over' and view['winner'] == actor
        assert not view.get('pending_action') and not view.get('pending_spell')
    assert (await state(attacker))['you']['hero']['current_life'] == 1
    assert not errors, errors
    print('PASS', name, 'both clients agree on winner, no retargeting or retaliation', flush=True)
    for page in pages:
        await page.close()


async def main():
    async with async_playwright() as pw:
        exe = os.environ.get('ARCANE_CHROMIUM')
        if not exe and Path('/usr/bin/chromium').is_file():
            exe = '/usr/bin/chromium'
        browser = await pw.chromium.launch(executable_path=exe)
        try:
            await exercise(browser, '1621016', '复仇死者')
            await exercise(browser, '1621112', '谧语精灵猎手')
        finally:
            await browser.close()


if __name__ == '__main__':
    asyncio.run(main())
