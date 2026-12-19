"""Two-client regression for spell previews, declared stats, and once-per-turn resets."""
import asyncio
import os

from playwright.async_api import async_playwright, expect

from frontend_match import add, api, commit, payment, select_cast, start, state


async def exercise(browser):
    room, pages, errors = await start(browser)
    actor = (await state(pages[0]))['current_turn']
    a, b = pages[actor], pages[1 - actor]

    def skill(page, board, name):
        return page.locator(f'.{board}-board .slot').filter(has=page.get_by_text(name, exact=True))

    def mine(name):
        return skill(a, 'my', name)

    def cell(board, col=0):
        return a.locator(f'.{board}-board .unit-cell[data-col="{col}"][data-row="0"]')

    def mana():
        api('/api/test-room/elements', dict(room_id=room, player=actor, mode='set',
                                             elements={e: 30 for e in '火水气地光暗无'}))

    async def cast(name, board='opponent', boost=None):
        await select_cast(a, name)
        if boost:
            await mine(boost).locator('.boost-btn').click()
            await expect(a.locator('.attack-power')).to_contain_text('主攻 4 ＋ 强化 3')
        await cell(board).click()
        await payment(a)
        await commit(a)

    async def pass_defense():
        await b.get_by_role('button', name='不防御', exact=True).click()
        await commit(b)
        await a.wait_for_function('__arcaneDebug.gameState.value.phase === "main"')

    mana()
    for number in ('3621101', '3421013', '3121001', '3421104', '3621007'):
        await add(room, actor, number, 'skill_slot')
    await expect(mine('大地共鸣').locator('.combat-stat')).to_have_text(['攻1', '威9'])
    await add(room, actor, '1121102', 'unit', col=0, row=0)
    await add(room, 1 - actor, '1121102', 'unit', col=0, row=0)
    await add(room, actor, '1421108', 'unit', col=2, row=0)
    await expect(mine('大地共鸣').locator('.combat-stat')).to_have_text(['攻2', '威9'])

    punishment = (mine('安迪斯的惩罚'), skill(b, 'opponent', '安迪斯的惩罚'))
    await expect(punishment[0].locator('.combat-stat')).to_have_text(['攻2', '威4'])
    await cast('歃血', 'my')
    for slot in punishment:
        await expect(slot.locator('.combat-stat')).to_have_text(['攻2', '威5'])
        await expect(slot.locator('.combat-stat').last).to_have_attribute('title', '下次使用威力 5（+1）')
    await expect(mine('歃血').locator('.combat-stat')).to_have_text(['攻2', '威4'])
    for page in (a, b):
        await page.locator('.btn-end-turn').click()
        await commit(page)
    mana()
    await cast('歃血', boost='火球术')
    incoming = b.locator('.defense-incoming')
    await expect(incoming).to_contain_text('威力 7 · 攻击 2')
    for slot in (mine('歃血'), skill(b, 'opponent', '歃血')):
        await expect(slot.locator('.combat-stat')).to_have_text(['攻2', '威4'])
    await incoming.click()
    await expect(b.locator('.card-detail-modal .combat-stat')).to_have_text(['攻击 2（+1）', '威力 4（+2）'])
    await b.locator('.card-detail-overlay').click(position={'x': 4, 'y': 4})
    await pass_defense()
    await expect(mine('歃血').locator('.combat-stat')).to_have_text(['攻1', '威2'])
    assert (await state(b))['you']['units'][0][0]['current_life'] == 3

    await cast('大地共鸣')
    await expect(incoming).to_contain_text('威力 9 · 攻击 2')
    await pass_defense()
    assert (await state(b))['you']['units'][0][0]['current_life'] == 1
    deer = (await state(a))['you']['units'][2][0]
    assert not deer['is_horizontal'] and not deer.get('used_this_turn')
    await cell('my', 2).locator('.unit-img').click()
    await a.get_by_role('menuitem', name='消耗', exact=True).click()
    await commit(a)
    assert (await state(a))['you']['units'][2][0]['is_horizontal']
    await cast('自然回响')
    await incoming.wait_for()
    deer = (await state(a))['you']['units'][2][0]
    assert not deer['is_horizontal'] and deer['used_this_turn'] == 1
    await pass_defense()
    await add(room, 1 - actor, '1121102', 'unit', col=1, row=0)
    await select_cast(a, '安迪斯的惩罚')
    await expect(a.locator('.attack-power')).to_contain_text('主攻 5')
    await cell('opponent', 1).click()
    await payment(a)
    await commit(a)
    await expect(incoming).to_contain_text('威力 5 · 攻击 2')
    await incoming.click()
    await expect(b.locator('.card-detail-modal .combat-stat')).to_have_text(['攻击 2', '威力 5（+1）'])
    await b.locator('.card-detail-overlay').click(position={'x': 4, 'y': 4})
    await pass_defense()
    for slot in punishment:
        await expect(slot.locator('.combat-stat')).to_have_text(['攻2', '威4'])
    assert not errors, errors
    print('PASS', room, 'Blood Pledge, Earth Resonance, Celtic Deer, Andis on two clients')


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM'))
        try:
            await exercise(browser)
        finally:
            await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
