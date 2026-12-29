"""Two real seats, both language orders. Requires a local test server like frontend_match.py."""
import asyncio
import os
import re
from pathlib import Path
from urllib.parse import urlencode, urlsplit
from playwright.async_api import async_playwright
from frontend_match import BASE, DECK, api, state, add

OUT = Path('agent-data/english')
PREF = 'eraofarcane.preferences.v1'
INIT = """window.__sent = [];
window.WebSocket = class extends WebSocket {
    constructor(...args) { super(...args); window.socket = this; }
    send(s) { window.__sent.push(JSON.parse(s)); super.send(s); }
};"""
SNAPSHOT = """() => {
    const d = window.__arcaneDebug;
    return [performance.timeOrigin, socket.readyState, d.gameState.value.revision,
        d.actionDraft.value, d.paymentRequest.value?.data, d.selectedSkill.value?.instance_id,
        d.defenseSelected.value, d.defenseBoostSelected.value, d.defenseOverexertSelected.value,
        [...document.querySelectorAll('[data-payment-element]')].map(e=>[e.dataset.paymentElement,e.querySelector('strong,b')?.innerText]),
        __sent.filter(x => x.action !== 'client_log')];
}"""


async def inspect(page, label):
    await page.locator('.arcane-toast').wait_for(state='detached')
    await page.wait_for_timeout(180)
    locale = await page.locator('html').get_attribute('lang')
    await page.screenshot(path=str(OUT / f'{label}-{locale}.png'), animations='disabled')
    assert await page.evaluate('document.documentElement.scrollWidth <= innerWidth + 1'), label
    if locale == 'en':
        fields = await page.evaluate("""() => [document.title, ...document.body.innerText.split('\\n'),
            ...[...document.querySelectorAll('[title],[alt],[aria-label],[placeholder]')].filter(el=>el.getClientRects().length)
              .flatMap(el=>[el.title,el.alt,el.getAttribute('aria-label'),el.placeholder])].filter(Boolean)""")
        mistakes = [s for s in fields if re.search(r'[\u3400-\u9fff]|undefined|\{[a-z]+\}', s.replace('星火', '').replace('月影', ''))]
        assert not mistakes, (label, mistakes[:20])


async def choose(page, en, large=False):
    await page.locator('[data-open-settings]').click()
    lang = 'en' if en else 'zh-CN'
    await page.locator('select[name=language]').select_option(lang)
    await page.locator('input[name=largeText]').set_checked(large)
    await page.locator('[data-save]').click()
    await page.locator(f'html[lang="{lang}"]').wait_for()


async def check_switch(page, en, label, big=False):
    snapshot = await page.evaluate(SNAPSHOT)
    for locale in (not en, en):
        await choose(page, locale, big)
        assert await page.evaluate(SNAPSHOT) == snapshot, label
        await inspect(page, label)


async def click(page, cn, en):
    name = en if await page.locator('html').get_attribute('lang') == 'en' else cn
    await page.get_by_role('button', name=name, exact=True).click()


async def commit(page, check=False):
    req = await page.evaluate('__arcaneDebug.paymentRequest.value')
    if req:
        for element, count in req['cost'].items():
            for _ in range(count):
                await page.locator(f'.payment-token[data-payment-element="{element}"]').click()
        if check:
            await check_switch(page, await page.evaluate('ArcaneI18n.english()'), 'attack-payment')
        await click(page, '确认支付', 'Pay')
    await page.wait_for_function('!__arcaneDebug.actionBusy.value')
    if await page.evaluate('__arcaneDebug.actionDraft.value'):
        revision = (await state(page))['revision']
        await click(page, '确认行动', 'Confirm Action')
        await page.wait_for_function('r=>__arcaneDebug.gameState.value.revision>r', arg=revision)
    await page.wait_for_function('!__arcaneDebug.actionBusy.value')


async def match(browser, first_en):
    room = api('/api/test-room/create', {})['room_id']
    print('Room', room, 'English first' if first_en else 'Chinese first', flush=True)
    pages, errors = [], []
    for seat, name in enumerate(['星火', '月影']):
        page = await browser.new_page(viewport=dict(width=1440, height=1000))
        pages.append(page)
        page.set_default_timeout(5500)
        page.on('pageerror', lambda e: errors.append(str(e)))
        await page.add_init_script(INIT)
        await page.route(re.compile('^https:'), lambda route: route.abort())
        params = urlencode(dict(room=room, player_id=f'local-{seat}', player_name=name, deck_code=DECK))
        await page.goto(f'{BASE}/game.html?{params}', wait_until='domcontentloaded')
    await pages[0].locator('[data-tutorial-keep]').wait_for()
    actor = (await state(pages[0]))['first_player']
    a, b = pages[actor], pages[1-actor]
    await choose(a if first_en else b, True)
    for page in pages:
        await inspect(page, 'opening')
        await click(page, '保留手牌', 'Keep Hand')
        await commit(page)
    await a.wait_for_function('__arcaneDebug.gameState.value.phase==="main"')
    assert (await state(a))['current_turn'] == actor
    for page in pages:
        await page.locator('.divider-text .turn-indicator').wait_for()
        assert await page.locator('.match-status .match-room').is_visible()
        assert not await page.locator('.match-status .match-turn').count()
    await a.locator('.my-board .unit-img').first.click()
    if await a.locator('.payment-token').count():
        await a.locator('.payment-token').first.click()
        await click(a, '确认消耗', 'Exhaust')
    await commit(a)
    for owner in range(2):
        api('/api/test-room/elements', dict(room_id=room, player=owner, mode='set', elements={e:30 for e in '火水气地光暗无'}))
    await a.wait_for_function('__arcaneDebug.gameState.value.you.elements["气"]===30')
    await add(room, actor, '1021001', 'hand')
    await a.locator('.hand-card[data-card-number="1021001"]').last.click()
    await a.locator('.my-board .unit-cell[data-col="0"][data-row="0"]').click()
    await commit(a)
    assert (await state(a))['you']['units'][0][0]['number']=='1021001'
    await a.locator('.dock-tabs button').nth(1).click()
    skill = a.locator('.sp-card[data-card-number="3321002"]')
    await skill.click()
    await skill.click()
    await commit(a)
    await a.locator('.dock-tabs button').first.click()
    learned = next(c for c in (await state(a))['you']['skills'] if c and c['number']=='3321002')['instance_id']
    api('/api/test-room/card-state', dict(room_id=room, player=actor, instance_id=learned, horizontal=False))
    await add(room, actor, '2621105', 'hand')
    await a.locator('.hand-card[data-card-number="2621105"]').click()
    await a.locator('[data-placing-equipment]').click()
    await commit(a)
    await add(room, 1-actor, '3321002', 'skill_slot')
    for owner in range(2):
        await add(room, owner, '2121011', 'hand')
    await a.locator(f'.my-board .slot[data-instance-id="{learned}"]').click()
    await a.locator('.hand-card[data-can-boost][data-card-number="2121011"]').click()
    await inspect(a, 'attack')
    await a.locator('.opponent-board .unit-img').first.click()
    await commit(a, True)
    await b.wait_for_function('__arcaneDebug.showDefenseWindow.value')
    you = (await state(b))['you']
    hero = you['hero']['instance_id']
    defense = next(c for c in you['skills'] if c and c['number']=='3321002')['instance_id']
    boost = next(c for c in you['hand'] if c['number']=='2121011')['instance_id']
    for id_ in [defense, boost, hero]:
        await b.locator(f'[data-defense-card="{id_}"]').click()
    submit = b.locator('[data-defense-action="submit"]')
    await b.locator('[data-payment-element="气"] button').first.click()
    assert await submit.is_disabled()
    await b.locator('[data-payment-element="无"] button').last.click()
    assert await submit.is_enabled()
    for w, h in [(1440,1000), (1366,768), (1707,1067), (390,844)]:
        await b.set_viewport_size(dict(width=w, height=h))
        if w < 820:
            await b.locator('.mobile-jump a[href="#decision"]').click()
        await check_switch(b, not first_en, f'defense-{w}', w == 1707)
        await submit.click(trial=True)
    await b.set_viewport_size(dict(width=1440, height=1000))
    await submit.click()
    await b.wait_for_function('__arcaneDebug.gameState.value.phase==="main"')
    defense_actions = await b.evaluate('__sent.filter(m=>m.action==="defend").map(m=>m.data)')
    assert len(defense_actions)==1
    data = defense_actions[0]
    assert data['skill_ids']==[defense] and data['boost_ids']==[boost] and data['overexert_ids']==[hero]
    assert {k:v for k,v in data['payment'].items() if v} == {'无':2,'火':2}, data
    for _ in range(7):
        await add(room, actor, '1021001', 'hand')
    await click(a, '结束回合', 'End Turn')
    await commit(a)
    await a.locator('.pending-card').first.wait_for()
    pending = (await state(a))['pending_action']
    assert pending['type']=='discard' and not (await state(b)).get('pending_action')
    for i in range(pending['min_select']):
        await a.locator('.pending-card').nth(i).click()
    await inspect(a, 'discard')
    await click(a, '确认选择', 'Confirm')
    await commit(a)
    await a.locator('.log-heading button').click()
    await inspect(a, 'actions')
    await click(a, '求和', 'Offer Draw')
    await commit(a)
    await click(b, '接受和局', 'Accept Draw')
    await commit(b)
    for page in pages:
        await page.wait_for_function('__arcaneDebug.gameState.value.phase==="game_over"')
        await page.locator('.result-scene').wait_for()
        await inspect(page, 'outcome')
        await page.close()
    assert not errors, errors


async def main():
    assert urlsplit(BASE).hostname in ('localhost','127.0.0.1','::1')
    OUT.mkdir(exist_ok=True, parents=True)
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM'))
        try:
            for first_en in [True, False]:
                await match(browser, first_en)
        finally:
            await browser.close()
    print('PASS mixed seats, draft and payment preserved, raw defense payload, discard and draw')


if __name__ == '__main__':
    asyncio.run(main())
