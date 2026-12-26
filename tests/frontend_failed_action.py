"""Rejected blood-sand payment, two players and an observer; no rule mocks."""
from frontend_match import *
async def run():
 async with async_playwright() as pw:
  browser=await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM','/usr/bin/chromium'),headless=True,args=['--no-sandbox'])
  room,pages,errors=await start(browser); actor=1-(await state(pages[0]))['current_turn']; a=pages[actor]; b=pages[1-actor]
  await add(room,actor,'3411102','skill_slot')
  await add(room,actor,'1021002','unit',col=0,row=0)
  await a.wait_for_function('window.__arcaneDebug.gameState.value.you.units[0][0]?.number==="1021002"')
  unit=(await state(a))['you']['units'][0][0]
  api('/api/test-room/card-state',dict(room_id=room,player=actor,instance_id=unit['instance_id'],life=2))
  await b.wait_for_function('window.__arcaneDebug.gameState.value.opponent.units[0][0]?.current_life===2')
  await b.get_by_role('button', name='结束回合',exact=True).click(); await commit(b)
  await a.wait_for_function('window.__arcaneDebug.gameState.value.pending_action?.type==="blood_sand_array_payment"')
  watcher=await browser.new_page(viewport={'width':1440,'height':1000},ignore_https_errors=True)
  watcher.on('pageerror',lambda e:errors.append(str(e)))
  await watcher.goto(BASE+'/game.html?'+urllib.parse.urlencode(dict(room=room,player_id='failure-observer',role='spectator')))
  await watcher.wait_for_function('window.__arcaneDebug?.gameState.value?.pending_action')
  before=(await state(a))['revision']; did=(await state(a))['pending_action']['decision_id']
  player=(await state(a))['you']['player_name']
  assert player+'正在选择' in await watcher.locator('.match-status').inner_text()
  # One payment is mandatory at turn start. A second payment must fail without spending.
  life=next(c['instance_id'] for c in (await state(a))['pending_action']['candidates']
            if c['source_instance_id']==unit['instance_id'] and not c['load_element'])
  payload={'selected':[life,'second-payment']}
  await a.evaluate('d=>window.__arcaneDebug.sendAction("resolve_action",d)',payload)
  await a.get_by_role('button',name='确认行动',exact=True).click()
  for page in [a,b,watcher]: await page.wait_for_function('r=>window.__arcaneDebug.gameState.value.revision===r',arg=before+1)
  await a.locator('.action-review').wait_for(state='hidden')
  assert '最多选择 1 项' in await a.locator('.decision-error').inner_text()
  assert (await state(a))['you']['units'][0][0]['current_life']==2
  assert (await state(b))['opponent']['units'][0][0]['current_life']==2
  assert (await state(a))['pending_action']['decision_id']==did
  assert await a.locator('.pending-card.selected').count()==0
  assert (await state(b))['pending_action'] is None
  public=await state(watcher)
  assert 'candidates' not in public['pending_action'] and 'type' not in public['pending_action']
  assert not public['you'].get('hand') and not public['opponent'].get('hand')
  assert await watcher.locator('.pending-card').count()==0
  # Another rejected handler changes no life but invalidates the submitted draft.
  await a.evaluate('window.__arcaneDebug.sendAction("resolve_action",{selected:["invalid"]})')
  await a.get_by_role('button',name='确认行动',exact=True).click()
  for page in [a,b,watcher]: await page.wait_for_function('r=>window.__arcaneDebug.gameState.value.revision===r',arg=before+2)
  assert (await state(a))['you']['units'][0][0]['current_life']==2
  assert '这个选项已不可用' in await a.locator('.decision-error').inner_text()
  await a.locator('.action-review').wait_for(state='hidden')
  # A preflight rejection preserves this local draft and does not advance state.
  await a.evaluate('window.__arcaneDebug.sendAction("unknown_action",{})')
  await a.get_by_role('button',name='确认行动',exact=True).click()
  await a.wait_for_function('document.querySelector(".decision-error")?.textContent.includes("暂不支持这个操作")')
  assert await a.locator('.action-review').count()==1
  assert (await state(a))['revision']==before+2
  await a.get_by_role('button',name='返回编辑',exact=True).click()
  cell=a.locator('.my-board [data-col="0"][data-row="0"]')
  expand=cell.locator('[data-expand]')
  assert not (await expand.inner_text()).strip()
  assert '学院导师' in await expand.get_attribute('aria-label')
  await expand.click()
  options=a.locator('#decision .target-options button')
  assert await options.filter(has_text='负载').count()==4
  await options.filter(has_text='血').click()
  await a.locator('#decision .choice-submit').click(); await commit(a)
  for page in [a,b,watcher]:
   await page.wait_for_function('window.__arcaneDebug.gameState.value.phase==="main"')
  assert (await state(a))['you']['units'][0][0]['current_life']==1
  assert (await state(b))['opponent']['units'][0][0]['current_life']==1
  assert not errors,errors
  print('PASS failed action: rejected double payment and single successful retry, player-facing errors, revision/decision identity, two-player+observer filtered sync, no-change rule rejection, preflight draft preservation, fresh decision resumes')
  await browser.close()
if __name__=='__main__': asyncio.run(run())
