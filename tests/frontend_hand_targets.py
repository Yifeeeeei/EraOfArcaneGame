"""Windrider's discard targets follow the actual hand artwork, even above the dock."""
from frontend_match import add, async_playwright, asyncio, commit, os, start, state


async def check_outlines(cards, selected=False):
    # Wait for the fan to finish moving, including when reduced motion is enabled.
    results = await cards.evaluate_all("""async cards => {
        const faces = cards.map(card => card.querySelector('.fan-face'));
        await Promise.all(faces.flatMap(face => face.getAnimations()
            .filter(a => a.transitionProperty === 'transform').map(a => a.finished)));
        return cards.map((card, i) => {
            const face = faces[i], pick = card.querySelector('.field-picks [data-pick]');
            const art = face.getBoundingClientRect(), frame = pick.getBoundingClientRect();
            const style = getComputedStyle(pick);
            return {
                gap: Math.max(...['left','right','top','bottom'].map(k => Math.abs(art[k] - frame[k]))),
                tilted: Math.abs(new DOMMatrix(getComputedStyle(face).transform).b) > 0.01,
                outline: parseFloat(style.outlineWidth),
                chosen: pick.classList.contains('chosen'),
                pressed: pick.getAttribute('aria-pressed')
            };
        });
    }""")
    assert any(r['tilted'] for r in results), results
    for i, r in enumerate(results):
        # The outline can sit just inside the artwork's own border.
        assert r['gap'] <= 2 and r['outline'] > 0, (i, r)
        chosen = selected and i == 0
        assert r['chosen'] == chosen and r['pressed'] == str(chosen).lower(), (i, r)


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM', '/usr/bin/chromium'))
        room, pages, errors = await start(browser)
        seat = (await state(pages[0]))['current_turn']
        page = pages[seat]
        await add(room, seat, '1321005', 'unit', col=0, row=0)
        await page.locator('.my-board .unit-cell[data-col="0"][data-row="0"] [data-command="ultimate"]').click()
        await commit(page)
        cards = page.locator('.hand-card')
        await cards.first.locator('[data-pick]').wait_for()
        assert (await state(page))['pending_action']['type'] == 'discard_any'
        await page.mouse.move(0, 0)
        await check_outlines(cards)
        await cards.first.hover()
        await check_outlines(cards)

        # A real click above the old hit box must select the raised card.
        face = await cards.first.locator('.fan-face').bounding_box()
        x, y = face['x'] + face['width'] / 2, face['y'] + 15
        assert y < (await cards.first.bounding_box())['y']
        await page.mouse.click(x, y)
        await check_outlines(cards, selected=True)
        await page.mouse.move(0, 0)
        await check_outlines(cards, selected=True)
        await cards.first.hover()
        await check_outlines(cards, selected=True)
        await page.mouse.click(x, y)
        await check_outlines(cards)
        assert not errors, errors
        print('PASS Windrider hand targets track folded, raised, selected and deselected cards')
        await browser.close()


if __name__ == '__main__':
    asyncio.run(run())
