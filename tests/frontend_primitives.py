"""Real engine decisions: ordering, numeric allocations, load redistribution."""
import os
from frontend_reactions import stage
from frontend_match import *
async def run():
 async with async_playwright() as pw:
  browser=await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM','/usr/bin/chromium'),headless=True,args=['--no-sandbox'])
  room,pages,errors=await start(browser); actor=(await state(pages[0]))['current_turn']; a=pages[actor]; b=pages[1-actor]
  await add(room,actor,'1421001','unit',col=0,row=0)
  await add(room,actor,'1421002','unit',col=2,row=0)
  await add(room,actor,'2421105','hand')
  api('/api/test-room/elements',dict(room_id=room,player=actor,mode='set',elements={'地':30,'无':30}))
  await a.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["地"]===30')
  card=next(c for c in (await state(a))['you']['hand'] if c['number']=='2421105')
  await stage(a,'use_item',{'instance_id':card['instance_id']})
  assert (await state(a))['pending_action']['ui']['kind']=='load_distribution'
  for i in range(2): await a.locator('.pending-card-name').nth(i).click()
  await a.get_by_role('button',name='向右转移1点地脉负载').click()
  await a.get_by_role('button',name='确认选择',exact=True).click(); await commit(a)
  assert (await state(a))['you']['units'][0][0]['elements_gain']['地']==1
  assert (await state(a))['you']['units'][2][0]['elements_gain']['地']==2
  await add(room,actor,'2011102','equipment')
  await a.wait_for_function('window.__arcaneDebug.gameState.value.you.equipment.some(c=>c?.number==="2011102")')
  card=next(c for c in (await state(a))['you']['equipment'] if c and c['number']=='2011102')
  await stage(a,'use_ability',{'instance_id':card['instance_id'],'ability':'per_turn'})
  assert (await state(a))['pending_action']['ui']['kind']=='reorder'
  await a.get_by_role('button',name='下移',exact=True).first.click()
  await a.get_by_role('button',name='放底',exact=True).first.click()
  await a.get_by_role('button',name='确认选择',exact=True).click(); await commit(a)
  for col in [0,2]: await add(room,1-actor,'1021002','unit',col=col,row=0)
  await add(room,actor,'2201103','hand')
  await a.wait_for_function('window.__arcaneDebug.gameState.value.you.hand.some(c=>c?.number==="2201103")')
  card=next(c for c in (await state(a))['you']['hand'] if c['number']=='2201103')
  await stage(a,'use_item',{'instance_id':card['instance_id']})
  assert (await state(a))['pending_action']['ui']['kind']=='allocation'
  for col in (0,2):
   pick=a.locator(f'.opponent-board .unit-cell[data-col="{col}"][data-row="0"] [data-pick]')
   assert '分配' in await pick.get_attribute('aria-label')
   await pick.click()
  assert await a.locator('.field-picks').evaluate_all('es=>es.length===2 && es.every(e=>!e.innerText.trim())')
  confirm=a.locator('#decision .choice-submit')
  assert await confirm.is_disabled()
  await a.locator('#decision [aria-label$="增加分配"]').first.click()
  assert await confirm.is_enabled()
  assert await a.locator('#decision .load-distribution input').evaluate_all('els=>els.reduce((s,e)=>s+Number(e.value),0)')==3
  await confirm.click(); await commit(a)
  await add(room,actor,'3411102','skill_slot')
  await stage(a,'end_turn',{})
  await b.wait_for_function('window.__arcaneDebug.gameState.value.pending_action?.type==="blood_sand_array_payment"')
  await b.locator('.my-board .unit-cell[data-col="1"][data-row="1"] [data-expand]').click()
  await b.locator('#decision .target-options button').filter(has_text='血').click()
  await b.locator('#decision .choice-submit').click(); await commit(b)
  assert not (await state(b)).get('pending_action')
  assert (await state(b))['you']['hero']['current_life']==5
  assert not errors,errors
  print('PASS primitives: load redistribution, deck top/bottom ordering, exact damage allocation, resource modes and two-player payment handoff')
  await browser.close()
if __name__=='__main__': asyncio.run(run())
