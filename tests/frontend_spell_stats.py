"""Two-client regression for spell previews, declared stats, and once-per-turn resets."""
import asyncio
import os

from playwright.async_api import async_playwright, expect

from frontend_match import add, api, commit, payment, select_cast, start, state


def skill(page, board, name):
    return page.locator(f'.{board}-board .slot').filter(has=page.get_by_text(name, exact=True))


async def exercise(browser):
    room, pages, errors = await start(browser)
    actor = (await state(pages[0]))['current_turn']
    a, b = pages[actor], pages[1 - actor]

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
    await expect(b.locator('.spell-sources')).to_contain_text('火球术')
    for page in [a,b]:
        await expect(page.locator('.slot[data-spell-role="主攻"]')).to_contain_text('歃血')
        await expect(page.locator('.slot[data-spell-role="强化"]')).to_contain_text('火球术')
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

    # Reset the spent spell via its own ability. The next-use bonus belongs to
    # this card, and must remain visible to both players even before selecting it.
    echo = (mine('自然回响'), skill(b, 'opponent', '自然回响'))
    await echo[0].click()
    await a.get_by_role('menuitem', name='回响', exact=True).click()
    await commit(a)
    await a.locator('.my-board .unit-cell').filter(has_text='凯尔特灵鹿').locator('[data-pick]').click()
    await a.locator('.choice-submit').click()
    await commit(a)
    for page, slot in zip((a, b), echo):
        await expect(slot.locator('.combat-stat')).to_have_text(['攻1', '威5'])
        await slot.click(button='right')
        if page is a:
            await page.get_by_role('menuitem', name='放大查看', exact=True).click()
        await expect(page.locator('.card-detail-modal .combat-stat')).to_have_text(
            ['攻击 1', '下次使用威力 5（+2）'])
        await page.locator('.card-detail-overlay').click(position={'x': 4, 'y': 4})
    await select_cast(a, '自然回响')
    await expect(a.locator('.attack-power')).to_contain_text('主攻 5')
    await cell('opponent', 1).click()
    await a.get_by_role('button', name='跳过追加目标', exact=True).click()
    await payment(a)
    await commit(a)
    await expect(incoming).to_contain_text('威力 5 · 攻击 1')
    await pass_defense()
    for slot in echo:
        await expect(slot.locator('.combat-stat')).to_have_text(['攻1', '威3'])
    assert not errors, errors
    print('PASS', room, 'Blood Pledge, Earth Resonance, Celtic Deer, Andis and Natural Echo on two clients')


async def exercise_shared_bonus(browser):
    room, pages, errors = await start(browser)
    first = (await state(pages[0]))['current_turn']
    defender, attacker = pages[first], pages[1 - first]
    for number in ('3001002', '3221004', '3221002'):
        await add(room, first, number, 'skill_slot')
    api('/api/test-room/elements', dict(room_id=room, player=first, mode='set', elements={'水': 2}))
    await defender.wait_for_function('__arcaneDebug.gameState.value.you.elements["水"] === 2')
    await select_cast(defender, '纯净奥术')
    await defender.get_by_role('button', name='准备施放', exact=True).click()
    await commit(defender)
    await defender.locator('.pending-card[data-instance-id="水:2"]').click()
    await defender.get_by_role('button', name='确认选择', exact=True).click()
    await commit(defender)
    await defender.locator('.btn-end-turn').click()
    await commit(defender)
    await attacker.locator('.btn-end-turn').wait_for()

    for number in ('3101002', '3421008', '3221001'):
        await add(room, 1 - first, number, 'skill_slot')
    await add(room, 1 - first, '2221110', 'hand')
    for player in (first, 1 - first):
        api('/api/test-room/elements', dict(room_id=room, player=player, mode='set',
                                             elements={e: 10 for e in '火水地无'}))
    await attacker.wait_for_function('__arcaneDebug.gameState.value.you.elements["火"] === 10')
    await select_cast(attacker, '万火合一术')
    main = skill(attacker, 'my', '万火合一术')
    await expect(main.locator('.combat-stat')).to_have_text(['攻2', '威5'])
    await skill(attacker, 'my', '联合施法').locator('.boost-btn').click()
    await expect(main.locator('.combat-stat')).to_have_text(['攻3', '威5'])
    await skill(attacker, 'my', '冰雹术').locator('.boost-btn').click()
    await expect(main.locator('.combat-stat')).to_have_text(['攻4', '威5'])
    await expect(attacker.locator('[data-attack-summary="attack"]')).to_contain_text('攻击 4')
    await expect(attacker.locator('.attack-power')).to_contain_text('主攻 5 ＋ 强化 5')
    await attacker.locator('.opponent-board .unit-img').first.click()
    await payment(attacker)
    await commit(attacker)
    await expect(defender.locator('.defense-incoming')).to_contain_text('威力 10 · 攻击 4')

    # 4 + 2 from Pure Arcane, then 3. Counting the same charge twice
    # incorrectly predicts 11 and a successful defense against 10.
    wall, ice = (skill(defender, 'my', name) for name in ('寒冰屏障', '冰锥术'))
    await wall.click()
    await ice.click()
    await expect(wall.locator('.combat-stat').last).to_have_text('威6')
    await expect(ice.locator('.combat-stat').last).to_have_text('威3')
    await expect(defender.locator('[data-defense-summary="power"] strong')).to_have_text(['9', '10'])
    await expect(defender.locator('[data-defense-summary="result"]')).to_contain_text('威力不足')
    await defender.get_by_role('button', name='3 · 透支', exact=True).click()
    await defender.locator('[data-defense-action="submit"]').click()
    await defender.wait_for_function('__arcaneDebug.gameState.value.phase === "main"')
    assert (await state(defender))['you']['hero']['current_life'] == 2
    await attacker.wait_for_function('__arcaneDebug.gameState.value.phase === "main"')
    # Hail was the only water spell used this turn, as an attack boost.
    await attacker.locator('.hand-card[data-card-number="2221110"]').click(button='right')
    await attacker.get_by_role('menuitem', name='放大查看', exact=True).click()
    await expect(attacker.locator('.card-detail-modal .combat-stat').last).to_have_text('威力 3（+3）')
    assert not errors, errors
    print('PASS', room, 'attack by final power, joint casting, shared defense bonus and hand scroll')


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM'))
        try:
            await exercise(browser)
            await exercise_shared_bonus(browser)
        finally:
            await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
