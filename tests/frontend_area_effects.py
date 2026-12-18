"""Verify a four-cell spell from both perspectives, with and without a defense."""
import asyncio
import os

from playwright.async_api import async_playwright

from frontend_match import add, api, commit, payment, select_cast, start, state


# Record the actual inputs to the production Canvas renderer. Counting canvas
# elements alone misses duplicate shields painted into a single canvas.
OBSERVE = """owner => {
    window.impacts = [];
    for (const name of ['ward', 'hit']) {
        const paint = ArcaneSpellVFX[name];
        ArcaneSpellVFX[name] = (scene, points, ...args) => {
            const cells = Array.from(document.querySelectorAll(
                '.unit-cell[data-owner-id="' + owner + '"]'));
            const positions = points.map(p => {
                const cell = cells.find(c => {
                    const r = c.getBoundingClientRect();
                    return r.left < p.x && p.x < r.right && r.top < p.y && p.y < r.bottom;
                });
                return cell && [Number(cell.dataset.col), Number(cell.dataset.row)];
            });
            window.impacts.push({name, positions});
            return paint(scene, points, ...args);
        };
    }
}"""


async def exercise(browser, defend, empty_center=False):
    room, pages, errors = await start(browser, from_workbench=True)
    actor = (await state(pages[0]))['current_turn']
    attacker, defender = pages[actor], pages[1 - actor]
    number, name = ('3121005', '烈焰风暴') if empty_center else ('3621011', '次元爆诞')
    await add(room, actor, number, 'skill_slot')
    # Either leave the whole row empty, or put a blocker OUTSIDE the selected
    # square, so the only unit inside it is one row behind spell range.
    if not empty_center or not defend:
        await add(room, 1 - actor, '1121102', 'unit', col=2 if empty_center else 1, row=0)
    await add(room, 1 - actor, '3321002', 'skill_slot')
    await add(room, 1 - actor, '2121011', 'hand')
    for seat, page in enumerate(pages):
        api('/api/test-room/elements', dict(room_id=room, player=seat, mode='set',
                                             elements={e: 30 for e in '火水气地光暗无'}))
        await page.evaluate(OBSERVE, 1 - actor)
    await select_cast(attacker, name)
    center = attacker.locator('.opponent-board .spell-target[data-col="1"][data-row="0"]')
    if empty_center:
        assert not await center.get_attribute('data-instance-id')
        if not defend:
            assert not await attacker.locator('.opponent-board .spell-target[data-col="1"][data-row="1"]').count()
    await center.click()
    choice = attacker.get_by_role('button', name='1–2列 · 1–2排方阵', exact=True)
    await choice.hover()
    cells = await attacker.locator('.opponent-board .spell-area-preview').evaluate_all(
        'cells => cells.map(c => [Number(c.dataset.col), Number(c.dataset.row)])')
    assert sorted(cells) == [[0, 0], [0, 1], [1, 0], [1, 1]], cells
    await choice.click()
    await payment(attacker)
    await commit(attacker)
    await defender.locator('.defense-area-grid').wait_for()
    pending = (await state(defender))['pending_spell']
    assert pending['target']['area_origin'] == {'col': 0, 'row': 0}
    assert pending['target']['position'] == {'col': 1, 'row': 0}
    assert len(pending['affected_positions']) == 4
    if empty_center:
        assert '落点（2列1排）' in await defender.locator('.defense-incoming').inner_text()

    if defend:
        you = (await state(defender))['you']
        for zone, number in [('skills', '3321002'), ('hand', '2121011')]:
            card = next(c for c in you[zone] if c and c['number'] == number)
            await defender.locator(f'[data-defense-card="{card["instance_id"]}"]:visible').first.click()
        await defender.get_by_role('button', name='4 · 付款', exact=True).click()
        await defender.locator('[data-defense-action="submit"]').click()
    else:
        await defender.get_by_role('button', name='不防御', exact=True).click()
        await commit(defender)

    expected = {'name': 'ward', 'positions': [[1, 0]]} if defend else {
        'name': 'hit', 'positions': [[1, 1]] if empty_center else [[1, 0], [1, 1]]}
    for page in pages:
        await page.wait_for_function('window.impacts.length && __arcaneDebug.gameState.value.phase === "main"')
        impacts = await page.evaluate('window.impacts')
        assert impacts == [expected], impacts
        await page.close()
    assert not errors, errors
    print('PASS', room, expected, 'on both clients', flush=True)


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM'))
        try:
            await exercise(browser, defend=True)
            await exercise(browser, defend=False)
            await exercise(browser, defend=True, empty_center=True)
            await exercise(browser, defend=False, empty_center=True)
        finally:
            await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
