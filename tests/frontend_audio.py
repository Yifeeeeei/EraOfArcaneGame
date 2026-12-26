"""Listen to actual Web Audio source starts in the lobby, deck editor and two Vue clients."""
import asyncio
import os

from playwright.async_api import async_playwright
from frontend_match import BASE, add, api, commit, payment, select_cast, start, state


# Retain the URLs through decodeAudioData without changing the decoded samples.
OBSERVE = """(() => {
    const names = new WeakMap(), read = Response.prototype.arrayBuffer;
    Response.prototype.arrayBuffer = async function() {
        const bytes = await read.call(this);
        names.set(bytes, this.url.split('/').pop().replace('.flac', ''));
        return bytes;
    };
    window.sounds = [];
    window.AudioContext = class extends AudioContext {
        async decodeAudioData(bytes) {
            const audio = await super.decodeAudioData(bytes);
            names.set(audio, names.get(bytes));
            return audio;
        }
        createBufferSource() {
            const node = super.createBufferSource(), start = node.start;
            node.start = function(...args) {
                start.apply(node, args);
                sounds.push({ id: names.get(node.buffer), loop: node.loop, time: args[0], offset: args[1] });
            };
            return node;
        }
        createGain() {
            const node = super.createGain(), connect = node.connect;
            node.connect = function(target) {
                if (target === node.context.destination) {
                    window.meter = node.context.createAnalyser();
                    connect.call(node, meter);
                }
                return connect.call(node, target);
            };
            return node;
        }
    };
    window.peak = () => {
        const data = new Float32Array(meter.fftSize);
        meter.getFloatTimeDomainData(data);
        return Math.max(...data.map(Math.abs));
    };
})()"""


async def heard(page, cue):
    try:
        await page.wait_for_function('id => sounds.some(s => s.id === id)', arg=cue, timeout=6500)
    except Exception:
        print('Missing', cue, 'heard', await page.evaluate('sounds'), flush=True)
        raise


async def menus(browser):
    page = await browser.new_page()
    await page.add_init_script(OBSERVE)
    errors, assets = [], []
    page.on('pageerror', lambda error: errors.append(str(error)))
    page.on('request', lambda req: assets.append(req.url) if req.url.endswith('.flac') else None)
    await page.goto(BASE + '/index.html', wait_until='domcontentloaded')
    await page.wait_for_selector('[data-mode=solo]')
    assert not assets
    await page.locator('[data-mode=solo]').click()
    await heard(page, 'draw')
    await heard(page, 'throne')
    await page.wait_for_function('peak() > 0.001')
    await page.locator('[data-open-settings]').click()
    await page.locator('[name=muted]').check()
    await page.wait_for_function('peak() < 0.000001')
    await page.keyboard.press('Escape')
    await page.wait_for_function('peak() > 0.001')
    await page.locator('[data-open-settings]').click()
    await page.locator('[name=muted]').check()
    await page.locator('[data-save]').click()
    assets.clear()
    await page.goto(BASE + '/decks.html', wait_until='domcontentloaded')
    await page.locator('[data-open-settings]').click()
    assert not assets
    await page.locator('[name=muted]').uncheck()
    await page.locator('[data-save]').click()
    await heard(page, 'silver')
    await page.get_by_role('button', name='预组卡组', exact=True).click()
    await page.locator('.preconstructed-deck').first.click()
    await heard(page, 'shuffle')
    await page.locator('.draft-row .mini-btn').first.click()
    await heard(page, 'discard')
    assert not errors, errors
    await page.close()
    print('PASS lobby, mute, cancel, persistence, deck editor', flush=True)


async def battle(browser):
    room, pages, errors = await start(browser, from_workbench=True, init_script=OBSERVE)
    actor = (await state(pages[0]))['current_turn']
    a, b = pages[actor], pages[1 - actor]
    print('Audio room', room, flush=True)
    for page in pages:
        await heard(page, 'shuffle')
        await heard(page, 'duel')
        await page.wait_for_function('peak() > 0.001')
    hero = (await state(a))['you']['hero']['instance_id']
    for hp, cue in [(2, 'knight'), (4, 'heal')]:
        api('/api/test-room/card-state', dict(room_id=room, player=actor, instance_id=hero, life=hp))
        for page in pages:
            await heard(page, cue)
    for page in pages:
        await page.wait_for_function('sounds.filter(s => s.id === "duel").length === 2')
        music = await page.evaluate('sounds.filter(s => s.loop)')
        assert [s['id'] for s in music] == ['duel', 'knight', 'duel'], music
        for track in music[1:]:
            assert abs(track['time'] - music[0]['time'] - track['offset']) < 0.002, music
    await add(room, actor, '3321002', 'skill_slot')
    await add(room, 1 - actor, '3321002', 'skill_slot')
    for seat in range(2):
        api('/api/test-room/elements', dict(room_id=room, player=seat, mode='set',
                                            elements={e: 30 for e in '火水气地光暗无'}))
    await select_cast(a, '雷击')
    await a.locator('.opponent-board .unit-img').first.click()
    await payment(a)
    await commit(a)
    await heard(b, 'prompt')
    for page in pages:
        await heard(page, 'air-cast')
    skill = next(c for c in (await state(b))['you']['skills'] if c and c['number'] == '3321002')
    await b.locator(f'[data-defense-card="{skill["instance_id"]}"]:visible').first.click()
    await b.get_by_role('button', name='3 · 透支', exact=True).click()
    await b.locator('[data-defense-action="submit"]').click()
    for page in pages:
        await heard(page, 'block')
        ids = await page.evaluate('sounds.map(s => s.id)')
        assert ids.count('prompt') == int(page is b) and ids.count('block') == 1 and 'air-hit' not in ids, ids
    await add(room, actor, '3611101', 'skill_slot')
    await a.locator('.my-board .slot', has_text='红月').click(button='right')
    await a.get_by_role('dialog', name='红月', exact=True).wait_for()
    await a.keyboard.press('Escape')
    for page in pages:
        assert not await page.evaluate('sounds.some(s => s.id === "legend-moon" || s.id === "garden")')
    await select_cast(a, '红月')
    await payment(a)
    for page in pages:
        await heard(page, 'legend-moon')
        await heard(page, 'garden')
    await a.get_by_role('button', name='投降', exact=True).click()
    await commit(a)
    for page, ending in [(a, 'defeat'), (b, 'victory')]:
        await heard(page, ending)
        assert await page.evaluate('id => sounds.filter(s => s.id === id && !s.loop).length === 1', ending)
        print(ending, await page.evaluate('sounds.map(s => s.id)'), flush=True)
        await page.close()
    assert not errors, errors
    print('PASS synced score changes, local prompt, defense, red moon and results', flush=True)


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM'))
        try:
            await menus(browser)
            await battle(browser)
        finally:
            await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
