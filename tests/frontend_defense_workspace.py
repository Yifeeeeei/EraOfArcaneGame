"""One main, optional boosts, overexertion and payment across desktop widths."""
from frontend_card_visibility import *
VISUAL=Path('agent-data/defense-steps');VISUAL.mkdir(parents=True,exist_ok=True)
async def run():
 async with async_playwright() as pw:
  exe=os.getenv('ARCANE_CHROMIUM') or ('/usr/bin/chromium' if Path('/usr/bin/chromium').is_file() else None)
  browser=await pw.chromium.launch(executable_path=exe)
  room,pages,errors=await start(browser); actor=(await state(pages[0]))['current_turn'];a=pages[actor];b=pages[1-actor]
  print('Defense layout room', room, flush=True)
  await add(room,actor,'3321002','skill_slot');await add(room,1-actor,'3321002','skill_slot')
  for _ in range(9):await add(room,1-actor,'1021001','hand')
  await add(room,1-actor,'2121011','hand')
  for owner in range(2):api('/api/test-room/elements',dict(room_id=room,player=owner,mode='set',elements={e:30 for e in ['火','水','气','地','光','暗','无']}))
  await b.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["气"]===30')
  boxes={}
  for w,h in [(1440,1000),(1366,768),(1024,768)]:
   await b.set_viewport_size(dict(width=w,height=h));boxes[w]=await b.locator('#hand').bounding_box();await b.screenshot(path=str(VISUAL/f'normal-{w}.png'))
  await select_cast(a,'雷击')
  await a.locator('.opponent-board .unit-img').first.click();await payment(a);await commit(a)
  await b.wait_for_function('window.__arcaneDebug.showDefenseWindow.value')
  (VISUAL/'dock-boxes.json').write_text(json.dumps(boxes,indent=2))
  before=(await state(b))['revision'];await b.evaluate('window.__sent=[]')
  you=(await state(b))['you'];hero=you['hero']['instance_id'];skill=next(c for c in you['skills'] if c and c['number']=='3321002')['instance_id'];boost=next(c for c in you['hand'] if c['number']=='2121011')['instance_id']
  async def shot(name,w):
   assert await b.locator('#hand').bounding_box()==boxes[w],(name,boxes[w],await b.locator('#hand').bounding_box())
   await visible_in_viewport(b,'.defense-actions,.defense-actions > button,#hand,.fixed-inspector')
   await b.screenshot(path=str(VISUAL/f'{name}-{w}.png'),animations='disabled')
  async def click(name):
   await b.get_by_role('button',name=name,exact=True).click()
  async def choose_boost():
   # Locate a scroll on a different page and use its original hand button.
   index=next(i for i,c in enumerate(you['hand']) if c['instance_id']==boost)
   boostcard=b.locator(f'[data-defense-card="{boost}"]')
   if not await boostcard.count():
    await b.locator('.hand-card').first.focus()
    await b.keyboard.press('Home')
    page=index//(await b.locator('.hand-card').count())
    await click(f'查看第 {page+1} 页可选手牌')
   await boostcard.focus();await b.keyboard.press('Enter')
   assert await boostcard.get_attribute('data-defense-role')=='强化'
  unit=b.locator(f'[data-defense-card="{hero}"]')
  card=b.locator(f'[data-defense-card="{skill}"]')
  for w,h in [(1440,1000),(1366,768),(1024,768)]:
   await b.set_viewport_size(dict(width=w,height=h));await shot('defense',w)
   await card.click()
   assert await b.get_by_role('button',name='2 · 强化').get_attribute('aria-current')=='step'
   await choose_boost();await shot('boost',w)
   assert await b.locator('.context-menu').count()==0
   await click('完成强化 → 透支');await shot('overexert',w)
   assert await unit.get_attribute('data-defense-status')=='eligible'
   await unit.focus();await b.keyboard.press('Enter');await b.wait_for_function('id=>window.__arcaneDebug.defenseOverexertSelected.value.includes(id)',arg=hero)
   assert await b.locator('.defense-steps button').count()==3
   await shot('payment',w)
   await click('3 · 透支');await unit.click();await shot('back',w)
   assert await b.evaluate('window.__arcaneDebug.defenseOverexertSelected.value.length')==0
   await click('1 · 主防');await card.click()
   assert await b.evaluate('window.__arcaneDebug.defenseBoostSelected.value.length')==0
   assert (await state(b))['revision']==before
   assert await b.evaluate('window.__sent.filter(m=>m.action!=="client_log").length')==0
   await click('取消选择')
  # A server revision invalidates old selections even while the defense remains open.
  await card.click();await choose_boost();await click('完成强化 → 透支');await unit.click()
  api('/api/test-room/elements',dict(room_id=room,player=1-actor,mode='set',elements={e:30 for e in ['火','水','气','地','光','暗','无']}))
  await b.wait_for_function('rev=>window.__arcaneDebug.gameState.value.revision>rev',arg=before)
  assert await b.evaluate('["defenseSelected","defenseBoostSelected","defenseOverexertSelected"].every(k=>window.__arcaneDebug[k].value.length===0)')
  await card.click();await choose_boost();await unit.click()
  assert await b.get_by_role('button',name='3 · 透支').get_attribute('aria-current')=='step'
  assert await unit.get_attribute('data-defense-role')=='透支'
  assert await b.locator('[data-spell-role="主防"]').count()==1
  assert await b.locator('[data-spell-role="防御强化"]').count()==1
  assert await b.locator('.slot[data-spell-role]').evaluate_all('''slots => slots.length >= 2 && slots.every(slot => {
   const role = getComputedStyle(slot, '::before')
   return parseFloat(role.top) <= 4 && role.content.includes(slot.dataset.spellRole)
  })''')
  summary=await b.locator('.defense-live-summary').inner_text()
  assert await b.locator('[data-defense-summary="power"] strong').first.inner_text() == '8', summary
  for cost in ['大气1','奥术1','火焰2']:assert await b.locator(f'.defense-live-summary [title="{cost}"]').count()>=1,summary
  row=b.locator('[data-payment-element="气"]')
  await row.get_by_role('button',name='减少气').click();assert await b.locator('[data-defense-action="submit"]').is_disabled()
  # Substitute arcane for the air pip and make sure the server receives the edited payment.
  await b.get_by_role('button',name='增加无',exact=True).click()
  assert await b.locator('[data-defense-action="submit"]').is_enabled()
  before=(await state(b))['revision'];await b.locator('[data-defense-action="submit"]').evaluate('(e)=>{e.click();e.click()}')
  await b.wait_for_function('r=>window.__arcaneDebug.gameState.value.revision>r',arg=before)
  sent=await b.evaluate('window.__sent.filter(m=>m.action==="defend")');assert len(sent)==1
  assert sent[0]['data']['skill_ids']==[skill] and sent[0]['data']['boost_ids']==[boost] and sent[0]['data']['overexert_ids']==[hero]
  assert {k:v for k,v in sent[0]['data']['payment'].items() if v} == {'无':2,'火':2}, sent
  remaining=(await state(b))['you']['elements']
  assert remaining['气']==30 and remaining['无']==28 and remaining['火']==28, remaining
  assert (await state(b))['phase']=='main'
  assert not errors,errors
  print('PASS steps: invariant dock at 1440/1366/1024 normal/overexert/defense/boost/back/payment; original-card mouse+keyboard; hand pagination; no intermediate sends; revision invalidation; editable payment; one submission')
  await browser.close()
if __name__=='__main__':asyncio.run(run())
