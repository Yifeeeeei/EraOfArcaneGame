"""Exercise production Canvas effects and, when installed, the local preview gallery."""
import asyncio
import os
from pathlib import Path
from urllib.parse import unquote, urlsplit

from playwright.async_api import async_playwright

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / 'agent-data' / 'frontend-review'
BOARD = """<!doctype html><meta charset="utf-8">
<link rel="stylesheet" href="/web/css/battle-effects.css">
<style>body {background:#142020} .unit-cell {width:112px; height:128px; margin:300px auto}</style>
<div class="unit-cell" data-instance-id="fixture"></div><div class="vfx-layer"></div>
<script src="/web/js/spell-vfx.js"></script><script src="/web/js/battle-effects.js"></script>"""
PLAY = """([effect, quality]) => {
    window.ArcaneUI = {preferences: () => ({
        motion: quality === 'reduced' ? 'reduced' : 'normal',
        effects: quality === 'reduced' ? 'normal' : quality
    })};
    function snapshot(revision, life, shield) {
        const hero = {instance_id: 'fixture', current_life: life};
        return {revision, phase: 'main', you: {hero, units: [[hero]], shield}};
    }
    const previous = snapshot(1, 3, 0);
    ArcaneEffects.snapshot(previous, null, 0, false);
    if (document.querySelector('.vfx-layer > *')) throw Error('Effect replayed at join');
    if (effect === 'restore' || effect === 'crystal-gain') {
        const next = effect === 'restore' ? snapshot(2, 5, 0) : snapshot(2, 3, 2);
        ArcaneEffects.snapshot(next, previous, 0, false);
    } else {
        const broken = effect === 'crystal-break';
        const data = {owner: 0, prevented: 1, broken, shield: broken ? 0 : 1};
        ArcaneEffects.event({type:'shield_block', data}, snapshot(2, 3, data.shield), 0, false);
    }
}"""


async def local_asset(route):
    url = urlsplit(route.request.url)
    if url.hostname == 'preview.test':
        if url.path == '/board':
            return await route.fulfill(content_type='text/html', body=BOARD)
        roots = [ROOT / 'web', ROOT / 'tools' / 'vfx-preview']
        asset = ROOT / unquote(url.path).lstrip('/')
    elif url.hostname == 'raw.githubusercontent.com' and '/ArcaneImages/main/' in url.path:
        roots = [ROOT.parent / 'ArcaneImages']
        asset = roots[0] / unquote(url.path.split('/main/', 1)[1])
    else:
        return await route.abort()
    if any(folder.resolve() in asset.resolve().parents for folder in roots) and asset.is_file():
        await route.fulfill(path=asset)
    else:
        await route.abort()


async def wait_for_paint(page, selector):
    # The first frame is transparent. A fixed delay can miss the first
    # visible frame on a busy or low-quality renderer.
    await page.wait_for_function("""selector => {
        const el = document.querySelector(selector);
        if (!el) return false;
        const rgba = el.getContext('2d').getImageData(0,0,el.width,el.height).data;
        let n = 0;
        for (let i=3; i<rgba.length; i+=4) if (rgba[i] > 24 && ++n > 40) return true;
        return false;
    }""", arg=selector, timeout=1900)


async def check_spells(page):
    await page.locator('[data-gallery="spell"]').click()
    await page.select_option('#play-quality', 'normal')
    await page.select_option('#play-part', 'hit')
    for name, element in [('火焰', 'fire'), ('水纹', 'water'), ('大气', 'air'), ('地脉', 'earth'),
                          ('光辉', 'light'), ('暗影', 'dark'), ('奥术', 'arcane')]:
        await page.locator('#element-list').get_by_text(name, exact=True).click()
        await page.click('#play')
        await wait_for_paint(page, 'canvas.vfx-spell-hit.vfx-' + element)
        await page.click('#stop')

    # The centre of a splash can be empty. It still gets the only ward.
    await page.locator('#legendary-list').get_by_text('绝境之光 孤星闪耀', exact=True).click()
    await page.select_option('#play-part', 'block')
    await page.click('#enemy-grid [data-col="1"][data-row="1"]')
    await page.click('#play')
    await wait_for_paint(page, 'canvas.vfx-ward')
    assert await page.locator('canvas.vfx-ward').evaluate("""canvas => {
        const target = document.querySelector('#enemy-grid [data-target="primary"]');
        const a = target.getBoundingClientRect(), b = canvas.getBoundingClientRect();
        return Math.abs(a.left + a.width/2 - b.left - b.width/2) < 1 &&
               Math.abs(a.top + a.height/2 - b.top - b.height/2) < 1;
    }""")
    assert not await page.locator('.vfx-legendary-hit').count()
    await page.click('#stop')
    assert not await page.locator('.vfx-layer > *').count()
    print('PASS seven elemental hits and a defended empty splash centre')


async def check(browser, gallery=False):
    OUTPUT.mkdir(parents=True, exist_ok=True)
    page = await browser.new_page(viewport={'width':1280, 'height':900})
    errors = []
    page.on('pageerror', lambda exc: errors.append(str(exc)))
    page.set_default_timeout(4500)
    await page.route('**/*', local_asset)
    if gallery:
        await page.goto('https://preview.test/tools/vfx-preview/index.html')
        await page.locator('[data-gallery="resolution"]').click()
    else:
        await page.goto('https://preview.test/board')
    assert not errors, errors
    for name, effect in [('获得护盾','crystal-gain'), ('护盾吸收','crystal-block'),
                         ('护盾破裂','crystal-break'), ('回复','restore')]:
        if gallery:
            await page.locator('#resolution-list').get_by_text(name, exact=True).click()
        for quality in ['normal', 'low', 'reduced', 'off']:
            if gallery:
                await page.select_option('#play-quality', quality)
                await page.click('#play')
            else:
                await page.evaluate(PLAY, [effect, quality])
            if quality == 'off':
                assert not await page.locator('.vfx-layer > *').count()
                continue
            await wait_for_paint(page, 'canvas.vfx-' + effect)
            if quality == 'normal' and gallery:
                await page.wait_for_timeout(275 if effect == 'crystal-break' else 90)
                await page.locator('#own-grid').screenshot(path=OUTPUT / f'vital-{effect}.png')
            if quality == 'reduced':
                await page.locator('.arcane-vfx.vfx-static').wait_for()
            if gallery:
                await page.click('#stop')
            else:
                await page.evaluate('ArcaneEffects.clear()')
            assert not await page.locator('.vfx-layer > *').count()
    if gallery:
        await check_spells(page)
    assert not errors, errors
    await page.close()
    print('PASS', 'gallery' if gallery else 'board', 'shield gain / block / break and life restoration, normal, low, reduced, off and cleanup')


async def main():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM'))
        try:
            await check(browser)
            if (ROOT / 'tools/vfx-preview/index.html').is_file():
                await check(browser, gallery=True)
        finally:
            await browser.close()


if __name__ == '__main__':
    asyncio.run(main())
