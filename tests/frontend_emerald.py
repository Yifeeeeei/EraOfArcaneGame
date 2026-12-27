"""Equip Emerald Immortality, break its shield and hit again in two real web clients."""
import asyncio
import os
import re

from playwright.async_api import async_playwright
from frontend_match import OUT, add, api, commit, payment, select_cast, start, state


async def exercise(browser):
    room, pages, errors = await start(browser)
    owner = (await state(pages[0]))['current_turn']
    defender, caster = pages[owner], pages[1-owner]
    life = (await state(defender))['you']['hero']['current_life']
    for p in pages:
        await p.evaluate("""() => {
            window.crystalEffects = [];
            new MutationObserver(records => {
                for (const r of records) for (const n of r.addedNodes) {
                    if (n.matches?.("canvas.vfx-crystal")) window.crystalEffects.push(n.className);
                }
            }).observe(document.querySelector(".vfx-layer"), {childList:true});
        }""")
    api('/api/test-room/elements', dict(room_id=room,player=owner,mode='set',elements={'地':4}))
    await add(room, owner, '2411101', 'hand')
    await defender.locator('.hand-card[data-card-number="2411101"]').click()
    await defender.locator('[data-placing-equipment]').click()
    await payment(defender)
    await commit(defender)
    await defender.wait_for_function('window.__arcaneDebug.gameState.value.you.shield === 2')
    hero = (await state(defender))['you']['hero']
    api('/api/test-room/card-state', dict(room_id=room, player=owner, instance_id=hero['instance_id'],
                                          statuses={'眩晕':3}, mode='replace'))
    unit = defender.locator('.my-board .unit-cell.occupied').first
    await unit.locator('.status-badge.is-suppressed').first.wait_for()
    await unit.locator('.unit-img').click(button="right")
    await defender.locator('.detail-actions').get_by_role('button', name=re.compile('^消耗')).first.wait_for()
    await defender.keyboard.press('Escape')
    await defender.get_by_role('button', name='结束回合', exact=True).click()
    await commit(defender)
    await caster.wait_for_function('window.__arcaneDebug.isMyTurn.value')
    await defender.wait_for_function('window.__arcaneDebug.gameState.value.you.shield === 1')
    await defender.evaluate("""() => {
        window.shieldLabels = [];
        new MutationObserver(records => {
            for (const r of records) for (const node of r.addedNodes) {
                if (node.matches?.('.vfx-shield')) window.shieldLabels.push(node.textContent);
            }
        }).observe(document.querySelector('.vfx-layer'), {childList:true});
    }""")
    api('/api/test-room/elements', dict(room_id=room,player=1-owner,mode='set',elements={'火':3,'气':3}))
    await add(room, 1-owner, '3121001', 'skill_slot')
    await add(room, 1-owner, '3321002', 'skill_slot')
    for index, name in enumerate(['火球术','雷击']):
        await select_cast(caster, name)
        await caster.locator('.opponent-board .unit-cell.occupied').click()
        await payment(caster)
        await commit(caster)
        await defender.wait_for_function('window.__arcaneDebug.showDefenseWindow.value')
        await defender.get_by_role('button', name='不防御', exact=True).click()
        await commit(defender)
        for p in pages:
            await p.wait_for_function('window.__arcaneDebug.gameState.value.phase === "main"')
        for p, key in [(defender,'you'), (caster,'opponent')]:
            board = (await state(p))[key]
            assert board['shield'] == 0
            assert board['hero']['statuses']['眩晕'] > 0
            assert '眩晕' not in board['hero'].get('suppressed_statuses', [])
            assert board['hero']['current_life'] == life - index, (name, key, board['hero']['current_life'])
    assert await defender.evaluate('window.shieldLabels') == ['破盾 −1']
    for page in pages:
        assert await page.evaluate('window.crystalEffects.map(c=>c.split("-").at(-1))') == ['gain','break']
        assert not await page.evaluate('window.__sent.some(r=>r.action==="client_log" && r.data.message.startsWith("presentation_"))')
    assert await defender.locator('#battle-log .public-log').is_visible()
    await defender.get_by_text('护盾破裂', exact=False).first.wait_for()
    assert await defender.locator('.public-log .log-entry[data-tone="loss"]').count() == 1
    assert '生命 −1' in await defender.locator('.public-log .log-entry[data-tone="loss"]').inner_text()
    await defender.get_by_role('button',name='操作记录',exact=True).click()
    text = await defender.locator('.local-log').inner_text()
    assert '获得护盾 2' in text and 'undefined' not in text
    await defender.get_by_role('button',name='公开事件',exact=True).click()
    await defender.wait_for_timeout(1000)
    await defender.screenshot(path=str(OUT/'emerald-result.png'),animations='disabled')
    assert not errors, errors
    print('PASS Emerald Immortality in both views: equip 2, stun suppressed, decay 1, break 0, stun active, next hit −1 life')


async def main():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM','/usr/bin/chromium'),headless=True)
        try:
            await exercise(browser)
        finally:
            await browser.close()


if __name__ == '__main__':
    asyncio.run(main())
