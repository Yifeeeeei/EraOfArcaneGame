"""Two real clients exercise Ice Dissolve and follow-up boosts in test rooms.

Run with ARCANE_URL pointing to a local test server and ARCANE_CHROMIUM
pointing to Chromium. Only setup uses test-room APIs.
"""
import asyncio
import os

from playwright.async_api import async_playwright, expect

from frontend_match import add, api, commit, payment, select_cast, start, state


# Each source costs one element and contributes 3 power. Distinct names and
# elements let us catch both duplicated contributions and duplicated payments.
SOURCES = (
    ('3121001', '火球术', '火'),
    ('3221002', '冰锥术', '水'),
    ('3321002', '雷击', '气'),
    ('3621001', '暗影冲击', '暗'),
)


async def click(page, label):
    await page.get_by_role('button', name=label, exact=True).click()


async def pick_defense(page, number):
    skills = (await state(page))['you']['skills']
    card = next(c for c in skills if c and c['number'] == number)
    await page.locator(
        f'[data-defense-card="{card["instance_id"]}"][data-defense-status=eligible]:visible'
    ).first.click()


async def sync(page, revision):
    await page.wait_for_function(
        'rev => window.__arcaneDebug.gameState.value.revision >= rev', arg=revision
    )


async def pending(page, kind):
    await page.wait_for_function(
        'kind => window.__arcaneDebug.gameState.value.pending_action?.type === kind', arg=kind
    )
    return (await state(page))['pending_action']


async def show_list(page):
    # The battle now prioritizes the field. Expand the list to verify the
    # per-card cost and spell stats before testing an additional boost.
    button = page.get_by_role('button', name='从列表选择', exact=True)
    if await button.is_visible():
        await button.click()


async def choose(page, name, label):
    panel = page.locator('.pending-action-panel')
    revision = (await state(page))['revision']
    if name:
        await panel.locator('.pending-card-name').filter(has_text=name).click()
    confirm = panel.locator('.pending-actions .btn-success')
    await expect(confirm).to_have_text(label)
    await confirm.click()
    await payment(page)
    await commit(page)
    await sync(page, revision + 1)


async def battle(browser, extra_count, *, initial=False, defend=True):
    room, pages, errors = await start(browser)
    actor = (await state(pages[0]))['current_turn']
    a, b = pages[actor], pages[1 - actor]
    # With no initial boost the only source dissolves automatically. With a
    # declared boost the defender must choose which source loses its power.
    for number, _, _ in SOURCES:
        await add(room, actor, number, 'skill_slot')
    for number in ('3221008', '3221004'):
        await add(room, 1 - actor, number, 'skill_slot')
    for seat, pool in ((actor, {e: 1 for _, _, e in SOURCES}), (1 - actor, {'水': 3})):
        api('/api/test-room/elements', dict(room_id=room, player=seat, mode='set', elements=pool))
    await a.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["暗"] === 1')
    await b.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["水"] === 3')
    life = (await state(b))['you']['hero']['current_life']

    await select_cast(a, '火球术')
    if initial:
        ice = a.locator('.my-board .slot').filter(has=a.get_by_text('冰锥术', exact=True))
        await ice.locator('.boost-btn').click()
    await a.locator('.opponent-board .unit-cell[data-col="1"][data-row="1"]').click()
    await payment(a)
    await commit(a)
    incoming = b.locator('.defense-incoming')
    await expect(incoming).to_contain_text(f'威力 {6 if initial else 3} · 攻击 1')
    await click(b, '选择响应牌')
    await pick_defense(b, '3221008')
    await click(b, '确认响应')
    if initial:
        await pending(b, 'ice_dissolve_power_source')
        await show_list(b)
        await expect(b.locator('.pending-card-detail')).to_contain_text([
            '主法术 · 攻击 1 · 威力 3', '强化法术 · 攻击 1 · 威力 3',
        ])
        await choose(b, '火球术', '确认选择')

    boosts = [SOURCES[1]] if initial else []
    unused = SOURCES[len(boosts) + 1:]
    # Early exit needs the explicit finish button. Exhausting the candidates
    # must return to defense automatically, without another selection.
    for step, card in enumerate(unused):
        choice = await pending(a, 'ice_dissolve_boost')
        power = len(boosts) * 3
        assert choice['context']['power'] == power and not choice['context']['defending']
        assert not choice['can_overexert']
        panel = a.locator('.pending-action-panel')
        await expect(panel.locator('h2')).to_contain_text(f'主攻 火球术 · 当前 {power} 威')
        await sync(b, (await state(a))['revision'])
        assert not (await state(b)).get('pending_action')
        await expect(incoming).to_be_hidden()
        await expect(b.locator('.decision-workspace')).to_contain_text('等待对手完成选择')
        expected = {number for number, _, _ in unused[step:]}
        assert {c['number'] for c in choice['candidates']} == expected
        cost = {'水': '水纹', '气': '大气', '暗': '暗影'}[card[2]]
        await show_list(a)
        option = panel.locator('.pending-card').filter(has_text=card[1])
        await expect(option.locator('.cost-pip img')).to_have_count(1)
        await expect(option.locator('.pending-card-detail')).to_have_text(f'强化 +3 威 · 花费 {cost}1')
        if step == extra_count:
            await choose(a, None, '结束强化')
            break
        await choose(a, card[1], '追加强化')
        boosts.append(card)

    power = 3 * len(boosts)
    await a.wait_for_function('!window.__arcaneDebug.gameState.value.pending_action')
    await sync(b, (await state(a))['revision'])
    await expect(incoming).to_contain_text(f'威力 {power} · 攻击 1')
    for page in pages:
        spell = (await state(page))['pending_spell']
        assert spell['power'] == power and spell['skill']['power'] == 0
        assert [s['number'] for s in spell['boost_skills']] == [n for n, _, _ in boosts]
        assert [s['power'] for s in spell['power_sources']] == [0] + [3] * len(boosts)
    if defend:
        await pick_defense(b, '3221004')
        await click(b, '跳过强化 → 透支')
        await expect(b.locator('[data-defense-summary="power"] strong')).to_have_text(['4', str(power)])
        await click(b, '确认防御')
    else:
        # Zero power still hits an undefended target.
        await click(b, '不防御')
    await payment(b)
    await commit(b)
    for page in pages:
        await page.wait_for_function('window.__arcaneDebug.gameState.value.phase === "main"')
    attacker = (await state(a))['you']
    defender = (await state(b))['you']
    spent = {e for _, _, e in [SOURCES[0], *boosts]}
    for _, _, element in SOURCES:
        assert attacker['elements'].get(element, 0) == int(element not in spent)
    assert defender['elements'].get('水', 0) == (0 if defend else 1)
    assert defender['hero']['current_life'] == life - int(not defend or power > 4)
    assert not errors, errors
    print('PASS', room, 'Ice Dissolve follow-up boosts', extra_count, 'final power', power)
    for page in pages:
        await page.context.close()


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM'))
        try:
            await battle(browser, 0, defend=False)
            await battle(browser, 1)
            await battle(browser, 2, initial=True)
        finally:
            await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
