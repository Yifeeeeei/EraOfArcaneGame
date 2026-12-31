"""Two real Vue clients against a running local server. No window automation.
Run: python tests/frontend_match.py (Python Playwright + /usr/bin/chromium).
Use --smoke for the two-client gameplay and lobby checks.
Fixtures use test-room APIs only. Gameplay goes through the real page/WebSocket.
"""
import asyncio, json, os, sys, urllib.request, urllib.parse
from pathlib import Path
from playwright.async_api import async_playwright
BASE=os.environ.get('ARCANE_URL','http://localhost:9090')
OUT=Path('agent-data/frontend-review'); OUT.mkdir(parents=True,exist_ok=True)
DECK='4311003 // '+' '.join(n for n in ['1021001','1021002','1021004','1021005','1021006','1021007','1021008','1021009','1021010','1021011','1021012','1021013','1021014','1021015','1021016'] for _ in range(2))+' // 3321002 3321003 3321005 3021001 3021002 3021003 3021004 3021005 3021006 3021007'
def api(path,data=None):
    req=urllib.request.Request(BASE+path,data=None if data is None else json.dumps(data).encode(),headers={'Content-Type':'application/json'})
    return json.load(urllib.request.urlopen(req))
async def state(page): return await page.evaluate('window.__arcaneDebug.gameState.value')
async def commit(page):
    from frontend_card_visibility import visible_in_viewport
    if page.viewport_size['width']<=820:
        await page.locator('.mobile-jump a[href="#decision"]').click()
    await page.wait_for_function('!window.__arcaneDebug.actionBusy.value')
    if not await page.evaluate('window.__arcaneDebug.actionDraft.value'): return
    await page.locator('.workspace-footer').wait_for(state='visible')
    await visible_in_viewport(page, '.workspace-footer')
    revision=(await state(page))['revision']
    await page.get_by_role('button',name='确认行动',exact=True).click()
    await page.wait_for_function('(r) => window.__arcaneDebug.gameState.value.revision > r',arg=revision)
async def payment(page):
    req=await page.evaluate('window.__arcaneDebug.paymentRequest.value')
    if not req: return
    names={'火':'火焰','水':'水纹','气':'大气','地':'地脉','光':'光辉','暗':'暗影','无':'奥术'}
    first=next((e for e,n in req['cost'].items() if n>0),None)
    if first:
        token=page.locator('.payment-token').filter(has=page.locator('span',has_text=names[first]))
        await token.click()
        await page.get_by_role('button',name='− '+names[first],exact=True).click()
        assert await token.locator('strong').inner_text()=='0'
        await token.click()
        await page.get_by_role('button',name='重置支付',exact=True).click()
        assert await token.locator('strong').inner_text()=='0'
    for elem,amount in req['cost'].items():
        for _ in range(amount):
            await page.locator('.payment-token').filter(has=page.locator('span',has_text=names[elem])).click()
    await page.get_by_role('button',name='确认支付',exact=True).click()
async def start(browser, from_workbench=False, init_script=None):
    room=None if from_workbench else api('/api/test-room/create',{})['room_id']
    pages=[]; errors=[]
    for i in range(2):
        page=await browser.new_page(viewport={'width':1440,'height':1000},ignore_https_errors=True)
        page.set_default_timeout(12000)
        if init_script:
            await page.add_init_script(init_script)
        await page.add_init_script("""window.__sent=[]; const NativeWS=WebSocket; window.WebSocket=class extends NativeWS { constructor(...args){super(...args);window.__testSocket=this;} send(data){window.__sent.push(JSON.parse(data));super.send(data);} };""")
        page.on('console',lambda m: (errors.append(m.text),print('CONSOLE',m.text,flush=True)) if m.type=='error' and 'Failed to load resource' not in m.text else None)
        page.on('pageerror',lambda e: (errors.append(str(e)),print('PAGEERROR',str(e),flush=True)))
        if room is None:
            await page.goto(BASE+'/card-test.html',wait_until='domcontentloaded')
            await page.get_by_text('雷击',exact=True).first.click()
            await page.get_by_role('button',name='创建后台测试房间',exact=True).click()
            await page.wait_for_url('**/game.html?*')
            room=urllib.parse.parse_qs(urllib.parse.urlsplit(page.url).query)['room'][0]
        else:
            await page.goto(BASE+'/game.html?'+urllib.parse.urlencode(dict(room=room,player_id=f'front-{i}',player_name=['星火','月影'][i],deck_code=DECK)),wait_until='domcontentloaded')
        pages.append(page)
    for page in pages:
        await page.get_by_role('button',name='保留手牌',exact=True).click()
        await commit(page)
    await pages[0].wait_for_function('window.__arcaneDebug.gameState.value.phase === "main"')
    return room,pages,errors
async def add(room,player,num,zone,**kwargs):
    api('/api/test-room/add-card',dict(room_id=room,player=player,card_number=num,zone=zone,count=1,**kwargs))
async def confirm_card_action(card, label):
    await card.click()
    hint = card.locator('.card-confirm')
    await hint.wait_for()
    assert await hint.inner_text() == label
    await card.click()
async def select_cast(page, name):
    slot = page.locator('.my-board .slot').filter(has=page.get_by_text(name,exact=True))
    await slot.click()
    if await slot.locator('.sorcery-confirm').count():
        await slot.click()
async def watch_slot_placements(page):
    await page.evaluate("""() => {
        window.__slotPlacements = [];
        const knownSlots = [...document.querySelectorAll('[data-slot-lane] [data-slot-index]')];
        new MutationObserver(records => {
            for (const {addedNodes} of records) for (const node of addedNodes) {
                if (!node.matches?.('.vfx-slot-placement')) continue;
                const fx = node.getBoundingClientRect();
                const slot = knownSlots.find(candidate => {
                    const box = candidate.getBoundingClientRect();
                    return box.width > 0 && box.height > 0 &&
                        Math.abs(fx.left - box.left) < 1 && Math.abs(fx.top - box.top) < 1 &&
                        Math.abs(fx.width - box.width) < 1 && Math.abs(fx.height - box.height) < 1;
                });
                window.__slotPlacements.push(slot ? [
                    slot.closest('[data-slot-lane]').dataset.slotLane,
                    Number(slot.dataset.slotIndex),
                ] : null);
            }
        }).observe(document.querySelector('.vfx-layer'), {childList: true});
    }""")
async def check_slot_placement(views,zone,index):
    for page,side in views:
        await page.wait_for_function("""([lane,index]) => window.__slotPlacements.some(
            placed => placed?.[0] === lane && placed?.[1] === index
        )""",arg=[side+'-'+zone,index])
async def check_area_defense(room,actor,a,b):
    await add(room,actor,'3621011','skill_slot')
    await add(room,1-actor,'1121102','unit',col=1,row=0)
    await b.evaluate("ArcaneUI.save({...ArcaneUI.preferences(), effects:'off'})")
    await select_cast(a,'次元爆诞')
    await a.locator('.opponent-board .unit-cell[data-col="1"][data-row="0"].spell-target').click()
    assert await a.locator('.opponent-board .unit-cell[data-col="1"][data-row="0"]').get_attribute('data-coordinate') == '2列1排'
    assert '2列1排' in await a.locator('[data-square-area]').inner_text()
    await a.get_by_role('button',name='2–3列 · 1–2排方阵',exact=True).click()
    await payment(a); await commit(a)
    await b.locator('.defense-area-grid').wait_for()
    spell=(await state(b))['pending_spell']
    assert spell['target']['area_origin']=={'col':1,'row':0}
    expected=[[1,0],[1,1],[2,0],[2,1]]
    for selector in ['.my-board .unit-cell.pending-spell-affected', '.defense-area-grid .affected']:
        positions=await b.locator(selector).evaluate_all('nodes => nodes.map(n => [Number(n.dataset.col),Number(n.dataset.row)])')
        assert sorted(positions)==expected,positions
    assert await b.locator('.my-board .unit-cell.pending-spell-center[data-col="1"][data-row="0"]').count()==1
    assert await b.locator('.defense-area-grid .center[data-col="1"][data-row="0"]').count()==1
    marked=await b.locator('.my-board .unit-cell.pending-spell-affected').evaluate_all("""nodes => nodes.every(cell => {
        const mark=cell.querySelector('.spell-scope-mark');
        const face=cell.querySelector('.unit-card-face');
        const style=getComputedStyle(mark);
        return mark.getBoundingClientRect().height>0 && style.backgroundImage!=='none' &&
            (!face || Number(style.zIndex)>Number(getComputedStyle(face).zIndex));
    })""")
    assert marked
    await b.screenshot(path=str(OUT/'incoming-selected-square.png'))
    await b.get_by_role('button',name='不防御',exact=True).click()
    await commit(b)
    await b.locator('.defense-area-grid').wait_for(state='hidden')
    assert await b.locator('.pending-spell-affected').count()==0
    await b.evaluate("ArcaneUI.save({...ArcaneUI.preferences(), effects:'normal'})")
async def main():
 smoke_only='--smoke' in sys.argv[1:]
 async with async_playwright() as pw:
    browser=await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM', '/usr/bin/chromium'),headless=True,args=['--no-sandbox'])
    room,pages,errors=await start(browser,from_workbench=True)
    actor=(await state(pages[0]))['current_turn']; a=pages[actor]; b=pages[1-actor]
    # Consume is selected on the actual battlefield and confirmed in the workspace.
    await a.locator('.my-board .unit-img').first.click()
    if await a.get_by_role('button',name='确认消耗',exact=True).count():
        await a.locator('.payment-token').first.click(); await a.get_by_role('button',name='确认消耗',exact=True).click()
    await commit(a)
    for i in range(2): api('/api/test-room/elements',dict(room_id=room,player=i,mode='set',elements={e:30 for e in ['火','水','气','地','光','暗','无']}))
    await a.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["气"] === 30')
    # The targeted sorcery requires a companion and produces no directional effect.
    await add(room,actor,'3521011','skill_slot')
    await add(room,actor,'1021001','unit',col=0,row=0)
    await select_cast(a, '光之庇护')
    await a.locator('.my-board .unit-cell[data-col="0"][data-row="0"].spell-target').wait_for()
    assert await a.locator('.my-board .unit-cell[data-col="1"][data-row="1"].spell-target').count()==0
    await a.evaluate("""() => {
        window.__castTrails = 0;
        window.__lightHits = 0;
        new MutationObserver(records => {
            for (const {addedNodes} of records) for (const node of addedNodes) {
                if (node.classList?.contains('vfx-trail')) window.__castTrails++;
                if (node.matches?.('.vfx-spell-hit.vfx-light')) window.__lightHits++;
            }
        }).observe(document.querySelector('.vfx-layer'), {childList: true});
    }""")
    await a.locator('.my-board .unit-cell[data-col="0"][data-row="0"]').click()
    await payment(a); await commit(a)
    await a.wait_for_function('window.__arcaneDebug.gameState.value.you.units[0][0].statuses["防止致命"] === 1')
    assert (await state(a))['phase']=='main'
    assert await a.evaluate('window.__castTrails === 0 && window.__lightHits === 0')
    # Room 0717 sent the printed shadow payment after choosing a discounted friendly target.
    await add(room,actor,'2621101','equipment')
    await add(room,actor,'3601101','skill_slot')
    await add(room,actor,'1521002','unit',col=2,row=0)
    await a.wait_for_function("""() => {
        const you = window.__arcaneDebug.gameState.value.you;
        return you.skills.some(c => c?.number === '3601101') && you.units[2][0]?.number === '1521002';
    }""")
    feast=next(c for c in (await state(a))['you']['skills'] if c and c['number']=='3601101')
    for shadow in (1,0):
        api('/api/test-room/elements',dict(room_id=room,player=actor,mode='set',elements={'暗':shadow,'无':0}))
        api('/api/test-room/card-state',dict(room_id=room,player=actor,instance_id=feast['instance_id'],horizontal=False))
        await a.wait_for_function("""({shadow, id}) => {
            const you = window.__arcaneDebug.gameState.value.you;
            return you.elements['暗'] === shadow && you.skills.some(c => c?.instance_id === id && !c.is_horizontal);
        }""",arg={'shadow':shadow,'id':feast['instance_id']})
        await select_cast(a, '鲜血盛宴')
        await a.locator('.my-board .unit-cell[data-col="2"][data-row="0"].spell-target').click()
        await a.wait_for_function('window.__arcaneDebug.gameState.value.pending_action?.type === "blood_feast_reward"')
        cast=await a.evaluate('window.__sent.filter(m => m.action === "cast_spell").at(-1).data')
        assert cast['target_owner']==actor and not cast.get('payment'),cast
        assert (await state(a))['you']['elements']['暗']==shadow
        await a.locator('.pending-card').filter(has_text='人物回复1血').click()
        await a.get_by_role('button',name='确认选择',exact=True).click()
        await commit(a)
        await a.wait_for_function('window.__arcaneDebug.gameState.value.phase === "main"')
    api('/api/test-room/elements',dict(room_id=room,player=actor,mode='set',elements={'暗':30,'无':30}))
    # The hero arrives in both the hero summary and the unit grid, with the same instance ID.
    await a.locator('.my-board .slot').filter(has=a.get_by_text('鲜血盛宴',exact=True)).get_by_role('button', name='绝技').click()
    await commit(a)
    await a.locator('.my-board .unit-cell [data-pick]').click()
    await a.locator('#decision').get_by_role('button',name='确认发动',exact=True).click()
    await payment(a); await commit(a)
    skill_lane=a.locator('[data-slot-lane="my-skills"]')
    bound_tab=skill_lane.locator('button[aria-pressed]').filter(has_text='绑定技能')
    assert await bound_tab.locator('span').inner_text()=='1'
    assert not await skill_lane.locator('.slot-pager').count()
    await bound_tab.click()
    assert await skill_lane.locator(f'.slot[data-instance-id="{feast["instance_id"]}"]').count()==1
    assert await bound_tab.get_attribute('aria-pressed')=='true'
    await skill_lane.get_by_role('button',name='技能',exact=True).click()
    assert await bound_tab.get_attribute('aria-pressed')=='false'

    watcher=await browser.new_page(viewport={'width':1440,'height':1000})
    watcher.on('pageerror',lambda e: errors.append(str(e)))
    await watcher.goto(BASE+'/game.html?'+urllib.parse.urlencode(dict(room=room,player_id='watcher',role='spectator')))
    await watcher.locator('.game-layout').wait_for()
    slot_views=[(a,'my'),(b,'opponent'),(watcher,'my' if actor==0 else 'opponent')]
    for page,_ in slot_views:
        await watch_slot_placements(page)
    # Learn via visible skill pool, exercising exact editable payment.
    await a.locator('.dock-tabs').get_by_role('button',name='技能池',exact=True).click()
    await confirm_card_action(a.locator('.sp-card').filter(has_text='雷击'), '学习')
    await payment(a); await commit(a)
    await a.locator('.dock-tabs button').first.click()
    learned_index,skill=next((i,c) for i,c in enumerate((await state(a))['you']['skills']) if c and c['name']=='雷击')
    await check_slot_placement(slot_views,'skills',learned_index)
    # Equip via the hand menu, leaving the occupied weapon in the first slot.
    await add(room,actor,'2621105','hand')
    await a.locator('.hand-card[data-card-number="2621105"]').click()
    await a.locator('[data-placing-equipment]').click()
    await payment(a); await commit(a)
    equipment_index=next(i for i,c in enumerate((await state(a))['you']['equipment']) if c and c['number']=='2621105')
    await check_slot_placement(slot_views,'equipment',equipment_index)
    await watcher.close()
    api('/api/test-room/card-state',dict(room_id=room,player=actor,instance_id=skill['instance_id'],horizontal=False))
    await add(room,1-actor,'1021011','unit',col=0,row=0)
    # cast from actual button, target actual enemy unit.
    await select_cast(a, '雷击')
    await a.locator('.opponent-board .unit-cell').filter(has_text='屠魔者杀手').click()
    await payment(a); await commit(a)
    await b.wait_for_function('window.__arcaneDebug.showDefenseWindow.value')
    await a.wait_for_function('window.__castTrails > 0')
    assert await a.locator('.defense-panel').count()==0
    if not smoke_only:
        from frontend_card_visibility import decision_views
        await decision_views(b, 'defense')
    await b.screenshot(path=str(OUT/'defense-desktop.png'),full_page=True)
    await b.get_by_role('button',name='不防御',exact=True).click()
    await commit(b)
    # Choose one of two legal squares and compare the defender's two displays with the exact cells.
    await check_area_defense(room,actor,a,b)
    # End-turn discard through actual candidate controls.
    for _ in range(8): await add(room,actor,'1021001','hand')
    await a.get_by_role('button',name='结束回合',exact=True).click(); await commit(a)
    pa=(await state(a))['pending_action']; assert pa and pa['type']=='discard'
    await a.screenshot(path=str(OUT/'discard-debug.png'),full_page=True)
    assert (await state(b)).get('pending_action') is None
    for i in range(pa['min_select']): await a.locator('.pending-card').nth(i).click()
    await a.get_by_role('button',name='确认选择',exact=True).click(); await commit(a)
    assert (await state(a))['current_turn'] != actor
    # Both clients see terminal outcome; no browser confirm dialog.
    await a.get_by_role('button',name='求和',exact=True).click(); await commit(a)
    await b.get_by_role('button',name='接受和局',exact=True).click(); await commit(b)
    for page in pages: await page.wait_for_function('window.__arcaneDebug.gameState.value.phase === "game_over"')
    lobby=await browser.new_page()
    await lobby.goto(BASE+'/?mode=multiplayer',wait_until='domcontentloaded')
    room_tile=lobby.locator('.room-tile').filter(has=lobby.get_by_text(room,exact=True))
    await room_tile.get_by_text('2/2 人').wait_for()
    await a.close()
    await lobby.wait_for_function("""async id => (await (await fetch('/api/room/list')).json())
        .some(room => room.id === id && room.is_finished && room.player_count === 1)""",arg=room)
    await lobby.get_by_role('button',name='刷新',exact=True).click()
    await room_tile.get_by_text('1/2 人').wait_for()
    await b.close()
    await lobby.wait_for_function("""async id => !(await (await fetch('/api/room/list')).json())
        .some(room => room.id === id)""",arg=room)
    await lobby.get_by_role('button',name='刷新',exact=True).click()
    await room_tile.wait_for(state='hidden')
    await lobby.close()
    assert not errors,errors
    print('PASS smoke: mulligan, consume, bound skill identity, player and spectator slot VFX, sorcery, target-aware payments, selected defense area, discard, game-over, lobby cleanup',flush=True)
    if smoke_only:
        await browser.close()
        return
    # Representative continuous dynamic selection, first target dies.
    room,pages,errors=await start(browser); actor=(await state(pages[0]))['current_turn']; a=pages[actor]; b=pages[1-actor]
    await add(room,actor,'3611101','skill_slot')
    for col in [0,2]: await add(room,actor,'1621109','unit',col=col,row=0)
    await add(room,1-actor,'1021001','unit',col=0,row=0)
    await add(room,1-actor,'1021002','unit',col=2,row=2)
    api('/api/test-room/elements',dict(room_id=room,player=actor,mode='set',elements={e:30 for e in ['火','水','气','地','光','暗','无']}))
    await a.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["暗"] === 30')
    await select_cast(a, '红月')
    await payment(a)
    await a.wait_for_function('window.__arcaneDebug.gameState.value.pending_action?.type === "scarlet_wings_red_moon_damage"')
    pa=(await state(a))['pending_action']; first=pa['decision_id']; assert pa['type']=='scarlet_wings_red_moon_damage'
    assert (await state(b)).get('pending_action') is None
    await a.screenshot(path=str(OUT/'choice-desktop.png'),full_page=True)
    candidate=a.locator('.opponent-board .unit-cell').filter(has_text='巫师的学徒').locator('[data-pick]'); await candidate.click()
    # Single select replacement remains possible without deselecting first.
    await a.locator('.my-board .unit-cell').filter(has_text='猩红之翼').locator('[data-pick]').first.click(); await candidate.click()
    await a.get_by_role('button',name='确认选择',exact=True).click(); await commit(a)
    pa=(await state(a))['pending_action']; assert pa['decision_id']>first
    assert not any(c.get('name')=='巫师的学徒' and c.get('side')=='enemy' for c in pa['candidates'])
    assert await a.locator('[data-pick][aria-pressed=true]').count()==0
    await a.set_viewport_size({'width':1024,'height':768})
    await a.wait_for_timeout(500)
    await a.screenshot(path=str(OUT/'choice-narrow-desktop.png'),full_page=True)
    from PIL import Image
    assert Image.open(OUT/'choice-narrow-desktop.png').width == 1024
    assert await a.evaluate('Math.max(document.documentElement.scrollWidth,document.body.scrollWidth) <= 1024'), 'narrow desktop horizontal overflow'
    # Retry and duplicate click through central transport, with deliberate invalid draft.
    await a.evaluate('window.__arcaneDebug.sendAction("resolve_action", {selected:["invalid"]})')
    await a.get_by_role('button',name='确认行动',exact=True).click()
    await a.locator('.decision-error').wait_for()
    await a.locator('.action-review').wait_for(state='hidden')
    assert await a.locator('.action-review').count()==0
    assert await a.locator('.decision-error').inner_text()
    pa=(await state(a))['pending_action']
    candidate=next(c for c in pa['candidates'] if c.get('side')=='enemy')
    await a.locator('.opponent-board .unit-cell').filter(has_text=candidate['name']).locator('[data-pick]').first.click()
    rev=(await state(a))['revision']
    await a.get_by_role('button',name='确认选择',exact=True).evaluate('(b)=>{b.click();b.click()}')
    await a.wait_for_function('(r)=>window.__arcaneDebug.gameState.value.revision>r',arg=rev)
    assert (await state(a))['revision']==rev+1
    assert not errors,errors
    # Deliberately disconnect immediately after a confirmed action. Never replay it.
    await a.evaluate('window.__arcaneDebug.sendAction("offer_draw", {})')
    await a.get_by_role('button',name='确认行动',exact=True).evaluate('(b)=>{b.click();window.__testSocket.close()}')
    await a.get_by_role('button',name='重连并同步',exact=True).wait_for()
    assert await a.evaluate('window.__sent.filter(m=>m.action === "offer_draw").length')==1
    await a.get_by_role('button',name='重连并同步',exact=True).click()
    await a.wait_for_function('window.__arcaneDebug?.gameState.value')
    assert await a.evaluate('window.__sent.filter(m=>m.type !== "join" && m.action !== "client_log").length')==0
    print('PASS disconnect: unknown-result action is not replayed after reconnect',flush=True)
    print('PASS continuous choices: two wings, target death refresh, replacement, private wait, retry, duplicate click, narrow desktop',flush=True)
    (OUT/'result.json').write_text(json.dumps({'passed':True,'rooms':[room],'viewports':[[1440,1000],[1024,768]],'page_errors':errors},ensure_ascii=False,indent=2))
    await browser.close()
if __name__ == '__main__': asyncio.run(main())
