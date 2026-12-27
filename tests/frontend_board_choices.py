"""Real two-seat interactions. Run with the same setup as frontend_match.py."""
from frontend_match import start, state, add, api, commit, async_playwright, os, asyncio, OUT

async def pending(page, name):
    await page.wait_for_function("name => window.__arcaneDebug.gameState.value.pending_action?.type === name",arg=name)
    await check_highlights(page)

async def check_highlights(page):
    # A target keeps its accessible action name but puts no text on the artwork.
    picks = page.locator('#arena .field-picks :is([data-pick], [data-expand]):visible')
    await picks.first.wait_for()
    assert await picks.evaluate_all("""items => items.length && items.every(item =>
        item.getAttribute('aria-label')?.trim() && !item.innerText.trim())""")
    assert not await page.locator('#arena .choice-submit, #arena .target-options').count()

async def send(page, action, data):
    await page.evaluate("([a,d])=>window.__arcaneDebug.sendAction(a,d)",[action,data])
    await commit(page)

async def confirm(page):
    await page.locator("#decision .choice-submit").click()
    await commit(page)

async def pair(browser):
    room,pages,errors=await start(browser)
    seat=(await state(pages[0]))['current_turn']
    for n in range(2):
        api('/api/test-room/elements',dict(room_id=room,player=n,mode='set',elements={e:20 for e in '火水气地光暗无'}))
    return room,seat,pages[seat],pages[1-seat],errors

async def run():
    async with async_playwright() as pw:
        browser=await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM','/usr/bin/chromium'),headless=True)
        room,n,a,b,errors=await pair(browser)
        await add(room,n,'1211002','unit',col=0,row=0)
        await add(room,n,'1021001','unit',col=2,row=2)
        await a.wait_for_function('!!window.__arcaneDebug.gameState.value.you.units[2][2]')
        unit=(await state(a))['you']['units'][0][0]
        async def begin():
            await send(a,'use_ability',dict(instance_id=unit['instance_id'],ability_type='per_turn'))
            await pending(a,'leviathan_destroy')
        await begin()
        assert not await b.locator('.field-picks').count()
        assert not await a.locator('.pending-card').count()
        await a.get_by_role('button',name='从列表选择').click()
        assert await a.locator('.pending-card').count()>0
        await a.get_by_role('button',name='收起列表').click()
        await a.locator('#decision').get_by_role('button', name='取消发动', exact=True).click()
        await commit(a)
        assert not (await state(a))['you']['units'][0][0]['is_horizontal']
        await begin()
        await a.locator('.my-board [data-col="2"][data-row="2"] [data-pick]').click()
        await confirm(a)
        assert not (await state(a))['you']['units'][2][2]
        assert not errors,errors
        print('PASS activation cancellation and friendly destruction')
        room,n,a,b,errors=await pair(browser)
        await add(room,n,'1321013','unit',col=0,row=0)
        await a.wait_for_function('!!window.__arcaneDebug.gameState.value.you.units[0][0]')
        mage=(await state(a))['you']['units'][0][0]
        await send(a,'use_ability',dict(instance_id=mage['instance_id'],ability_type='per_turn'))
        await pending(a,'teleport_mage_unit')
        await a.locator('.my-board [data-col="1"][data-row="1"] [data-pick]').click()
        await confirm(a)
        await pending(a,'teleport_mage_position')
        assert await a.locator('.my-board .unit-cell [data-pick]').count()==8
        await a.locator('.my-board [data-col="0"][data-row="0"] [data-pick]').click()
        await confirm(a)
        assert (await state(a))['you']['units'][1][1]['instance_id']==mage['instance_id']
        assert not errors,errors
        print('PASS mage moves hero and swaps')
        room,n,a,b,errors=await pair(browser)
        await add(room,1-n,'3411102','skill_slot')
        await add(room,1-n,'1421101','unit',col=0,row=0)
        await add(room,1-n,'1021001','unit',col=2,row=2)
        await a.wait_for_function('!!window.__arcaneDebug.gameState.value.opponent.units[2][2]')
        await send(a,'end_turn',{})
        await pending(b,'blood_sand_array_payment')
        await b.screenshot(path=str(OUT/'blood-sand.png'))
        assert not await a.locator('.field-picks').count()
        cell=b.locator('.my-board .unit-cell[data-col="0"][data-row="0"]')
        await cell.locator('[data-expand]').click()
        options=b.locator('#decision .target-options button')
        assert await options.filter(has_text='血').count()==1
        await options.filter(has_text='负载').click()
        await confirm(b)
        assert not (await state(b)).get('pending_action')
        paid=(await state(b))['you']['units'][0][0]
        assert paid['current_life']==2 and paid['elements_gain']['地']==1
        assert not errors,errors
        print('PASS blood sand')
        room,n,a,b,errors=await pair(browser)
        await add(room,n,'3321002','skill_slot')
        await add(room,1-n,'1221114','unit',col=0,row=0)
        await a.wait_for_function('!!window.__arcaneDebug.gameState.value.you.skills[0]')
        spell=(await state(a))['you']['skills'][0]
        await send(a,'cast_spell',dict(instance_id=spell['instance_id'],target_type='unit',target_col=0,target_row=0))
        await check_highlights(b)
        await b.locator('.my-board .react').click()
        await b.locator('[data-defense-action="submit"]').click()
        await commit(b)
        await pending(b,'jade_faced_snow_fox_move')
        await b.locator('.my-board [data-col="2"][data-row="1"] [data-pick]').click()
        await confirm(b)
        await pending(a,'jade_faced_snow_fox_retarget')
        assert (await state(b))['you']['units'][2][1]['number']=='1221114'
        assert not errors,errors
        print('PASS reactive companion and target handoff')
        room,n,a,b,errors=await pair(browser)
        await add(room,n,'1421106','unit',col=0,row=0)
        await add(room,n,'3421008','skill_slot')
        await a.wait_for_function('!!window.__arcaneDebug.gameState.value.you.skills[0]')
        spell=(await state(a))['you']['skills'][0]
        await send(a,'cast_spell',dict(instance_id=spell['instance_id'],target_type='unit',target_col=1,target_row=1))
        await pending(a,'phantom_lizard_split')
        await a.locator('.my-board .field-picks [data-pick]').click()
        await confirm(a)
        for step,col in [('first',0),('second',2)]:
            await pending(a,'phantom_lizard_'+step+'_position')
            await a.locator(f'.my-board [data-col="{col}"][data-row="0"] [data-pick]').click()
            await confirm(a)
            assert (await state(a))['you']['units'][col][0]['number']=='1401101'
        assert not errors,errors
        print('PASS sequential split')
        await browser.close()

if __name__=='__main__':
    asyncio.run(run())
