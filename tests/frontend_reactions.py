"""Counter -> nested choice -> second counter decline -> reaction -> defense."""
from frontend_match import *
async def stage(page,action,data):
 await page.evaluate('([action,data])=>window.__arcaneDebug.sendAction(action,data)',[action,data]); await commit(page)
async def choose(page,index=0):
 if await page.locator('.pending-card').count():
  await page.locator('.pending-card').nth(index).locator('.pending-card-name').click()
  await page.get_by_role('button',name='确认选择',exact=True).click()
 else:
  candidate=(await state(page))['pending_action']['candidates'][index]
  instance=candidate.get('source_instance_id') or candidate['instance_id']
  await page.locator(f'#arena [data-instance-id="{instance}"] [data-pick]').click()
  await page.locator('.choice-submit').click()
 await payment(page); await commit(page)
async def run():
 from frontend_card_visibility import decision_views
 async with async_playwright() as pw:
  browser=await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM','/usr/bin/chromium'),headless=True)
  room,pages,errors=await start(browser); actor=(await state(pages[0]))['current_turn']; a=pages[actor]; b=pages[1-actor]
  if '--manual-order' in sys.argv:
   from frontend_trigger_order import choose_order
   await choose_order(a, True)
   await choose_order(b, True)
  dock=await b.locator('#hand').bounding_box()
  await add(room,actor,'3321001','skill_slot')
  await add(room,1-actor,'3321002','skill_slot')
  await add(room,1-actor,'3221008','skill_slot')
  for _ in range(2): await add(room,1-actor,'2021018','hand')
  await add(room,1-actor,'1021001','unit',col=0,row=0)
  await add(room,1-actor,'1021002','unit',col=2,row=2)
  # Full battlefields exercise nested decisions without moving the hand dock.
  for owner in range(2):
   for col in range(3):
    for row in range(3):
     if (col,row)==(1,1) or (owner==1-actor and (col,row) in [(0,0),(2,2)]): continue
     await add(room,owner,'1021014','unit',col=col,row=row)
  # Turn transfer and actual setting of both face-down counters through the review path.
  await a.get_by_role('button',name='结束回合',exact=True).click(); await commit(a)
  for _ in range(2):
   card=next(c for c in (await state(b))['you']['hand'] if c['number']=='2021018')
   await stage(b,'use_item',{'instance_id':card['instance_id']})
  await b.get_by_role('button',name='结束回合',exact=True).click(); await commit(b)
  for i in range(2): api('/api/test-room/elements',dict(room_id=room,player=i,mode='set',elements={e:30 for e in ['火','水','气','地','光','暗','无']}))
  api('/api/test-room/elements',dict(room_id=room,player=1-actor,mode='set',elements={**{e:0 for e in ['火','水','气','地','光','暗','无']},'水':2,'无':1}))
  await b.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["无"]===1')
  await a.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["气"]===30')
  await select_cast(a,'闪电链')
  await a.locator('.opponent-board .unit-cell').filter(has_text='巫师的学徒').click()
  await a.locator('.opponent-board .unit-cell').filter(has_text='学院导师').click()
  await payment(a); await commit(a)
  await b.wait_for_function('window.__arcaneDebug.gameState.value.pending_action?.type === "counter_trigger"')
  assert (await state(a)).get('pending_action') is None
  # Unknown counter names are absent from the caster's DOM until revealed.
  assert '奥术符文' not in await a.locator('.decision-workspace').inner_text()
  await decision_views(b, 'counter')
  await b.screenshot(path=str(OUT/'counter-desktop.png'),full_page=True)
  assert await b.locator('#hand').bounding_box()==dock
  await b.screenshot(path='agent-data/defense-steps/counter-1440.png')
  await choose(b)
  assert await b.locator('#hand').bounding_box()==dock
  await b.screenshot(path='agent-data/defense-steps/nested-1440.png')
  assert (await state(b))['pending_action']['type']=='arcane_rune_skill'
  await choose(b)
  if (await state(b)).get('pending_action'):
   await b.get_by_role('button',name='跳过',exact=True).click(); await commit(b)
  await b.wait_for_function('window.__arcaneDebug.showDefenseWindow.value')
  before=(await state(b))['revision']
  await b.get_by_role('button',name='选择响应牌',exact=True).click()
  async def pick_skill(number):
   skill=next(c for c in (await state(b))['you']['skills'] if c and c['number']==number)
   await b.locator(f'[data-defense-card="{skill["instance_id"]}"][data-defense-status=eligible]:visible').first.click()
  await pick_skill('3221008')
  assert await b.locator('#hand').bounding_box()==dock
  await b.screenshot(path='agent-data/defense-steps/response-payment-1440.png')
  assert (await state(b))['revision']==before,'reaction click must not send immediately'
  await b.get_by_role('button',name='确认响应',exact=True).click()
  await b.wait_for_function('v=>window.__arcaneDebug.gameState.value.revision > v',arg=before)
  if (await state(b)).get('pending_action'): await choose(b)
  assert (await state(b))['phase']=='defense_window'
  await decision_views(b, 'defense-skills')
  if (await state(b))['phase']=='defense_window':
   await pick_skill('3321002')
   await b.get_by_role('button',name='跳过强化 → 透支',exact=True).click()
   await b.locator('[data-defense-card="'+(await state(b))['you']['hero']['instance_id']+'"]:visible').first.click()
   await b.get_by_role('button',name='确认防御',exact=True).click()
   await payment(b); await commit(b)
  await a.wait_for_function('window.__arcaneDebug.gameState.value.phase === "main"')
  assert (await state(b))['you']['hero']['is_horizontal']
  assert (await state(b))['you']['elements'].get('气',0)==0, 'excess overexert must not enter pool'
  assert not errors,errors
  print('PASS two clients: extra target -> counter/payment -> nested choice -> decline next counter -> explicit reaction -> paid defense -> original turn')
  await browser.close()
if __name__=='__main__': asyncio.run(run())
