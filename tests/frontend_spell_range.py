"""Playwright targeting checks on a local test-room server with two players."""
import asyncio
import os

from playwright.async_api import async_playwright, expect

from frontend_match import add, api, commit, payment, select_cast, start, state


async def exercise(browser):
    room, pages, errors = await start(browser)
    actor = (await state(pages[0]))['current_turn']
    a, b = pages[actor], pages[1 - actor]
    enemy = 1 - actor
    api('/api/test-room/elements', dict(room_id=room, player=actor, mode='set',
                                        elements={e: 30 for e in '火水气地光暗无'}))

    def cell(col, row):
        return a.locator(f'.opponent-board .unit-cell[data-col="{col}"][data-row="{row}"]')

    async def highlight(col, row, enabled=True):
        locator = a.locator(f'.opponent-board .spell-target[data-col="{col}"][data-row="{row}"]')
        await expect(locator).to_have_count(1 if enabled else 0)

    async def setup(col, row, zone, statuses):
        await add(room, enemy, '1121102' if zone == 'unit' else '2021018', zone, col=col, row=row)
        grid = 'units' if zone == 'unit' else 'terrain'
        await a.wait_for_function(f'__arcaneDebug.gameState.value.opponent.{grid}[{col}][{row}] != null')
        item = (await state(a))['opponent'][grid][col][row]
        api('/api/test-room/card-state', dict(room_id=room, player=enemy,
                                              instance_id=item['instance_id'], statuses=statuses))

    async def submit():
        await payment(a)
        await commit(a)
        await b.locator('.defense-incoming').wait_for()
        return (await state(b))['pending_spell']

    async def resolve():
        await b.get_by_role('button', name='不防御', exact=True).click()
        await commit(b)
        await a.wait_for_function('__arcaneDebug.gameState.value.phase === "main"')

    # An ordinary item in the test-room terrain layer supplies the future marker.
    await setup(0, 0, 'unit', {'隐蔽': 2})
    await setup(2, 2, 'unit', {'引魔': 1})
    await setup(0, 2, 'unit', {'引魔': 1, '隐蔽': 2})
    await setup(1, 0, 'terrain', {'可摧毁': 1})
    await setup(2, 0, 'terrain', {})
    for number in ('3121109', '3321011', '3221106', '3121004', '3321001'):
        await add(room, actor, number, 'skill_slot')

    await select_cast(a, '烈焰闪')
    for x, y, valid in [(0, 0, False), (1, 0, True), (2, 0, False), (1, 1, True), (0, 2, False), (2, 2, True)]:
        await highlight(x, y, valid)
    await cell(1, 0).hover()
    await expect(a.locator('[data-attack-summary="attack"]')).to_have_text('攻击 0')
    await cell(1, 0).click()
    spell = await submit()
    assert spell['power'] == 5 and spell['attack'] == 0, spell['attack']
    before = (await state(a))['you']['elements']['火']
    await resolve()
    view = await state(a)
    assert view['opponent']['terrain'][1][0] is None and view['opponent']['terrain'][2][0]
    assert view['you']['elements']['火'] == before + 3
    print('PASS targeting and a terrain-only hit with an on-hit reward', room)

    await select_cast(a, '撕裂长空')
    await highlight(0, 1)
    await highlight(0, 2, False)
    await cell(0, 1).hover()
    await expect(a.locator('.opponent-board .spell-area-preview')).to_have_count(3)
    await cell(0, 1).click()
    spell = await submit()
    assert len(spell['affected_positions']) == 3
    await resolve()
    defender = (await state(b))['you']
    assert [defender['units'][0][row]['current_life'] for row in (0, 2)] == [3, 3]

    await select_cast(a, '暗流涌动')
    await highlight(0, 2)
    await cell(1, 1).hover()
    await expect(a.locator('.attack-power strong')).to_have_text('4')
    await cell(0, 2).hover()
    await expect(a.locator('.attack-power strong')).to_have_text('6')
    await cell(0, 2).click()
    spell = await submit()
    assert spell['power'] == 6
    await resolve()

    await select_cast(a, '燃烧大地')
    await expect(a.locator('.opponent-board .spell-target')).to_have_count(3)
    await highlight(0, 0, False)
    await highlight(0, 1)
    await cell(0, 1).click()
    spell = await submit()
    assert {p['row'] for p in spell['affected_positions']} == {1}
    await expect(b.locator('.defense-incoming')).to_contain_text('前排（第2排）')
    await resolve()

    await select_cast(a, '闪电链')
    await cell(1, 1).click()
    await highlight(0, 2, False)
    await highlight(2, 2)
    await cell(2, 2).click()
    spell = await submit()
    assert len(spell['affected_positions']) == 2
    await resolve()
    assert not errors, errors
    print('PASS column, hidden units, explicit exception, front row and extra targets', room)


async def choose_area(browser):
    room, pages, errors = await start(browser)
    actor = (await state(pages[0]))['current_turn']
    a, b = pages[actor], pages[1 - actor]
    api('/api/test-room/elements', dict(room_id=room, player=actor, mode='set',
                                        elements={e: 30 for e in '火水气地光暗无'}))
    await add(room, actor, '3511101', 'skill_slot')
    await add(room, 1 - actor, '1121102', 'unit', col=2, row=2)
    await select_cast(a, '神辉驭空')
    choices = a.get_by_role('group', name='法术范围')
    await expect(choices.get_by_role('button', name='前排')).to_have_attribute('aria-pressed', 'true')
    await choices.get_by_role('button', name='纵列').click()
    await expect(choices.get_by_role('button', name='纵列')).to_have_attribute('aria-pressed', 'true')
    await a.locator('.opponent-board .spell-target[data-col="2"][data-row="0"]').click()
    await payment(a)
    await commit(a)
    await b.locator('.defense-incoming').wait_for()
    spell = (await state(b))['pending_spell']
    assert spell['target']['area'] == 'column'
    assert sorted((p['col'], p['row']) for p in spell['affected_positions']) == [(2, 0), (2, 1), (2, 2)]
    assert not errors, errors
    print('PASS choosing a column instead of the default front row', room)


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM'))
        try:
            await exercise(browser)
            await choose_area(browser)
        finally:
            await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
