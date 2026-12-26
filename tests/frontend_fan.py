"""Desktop fan interaction regression. Real two-client room; no desktop automation.
The final empty-hand check is explicitly an isolated presentation fixture, restored
without sending it to the server. All preceding checks use server-issued cards.
"""
import asyncio
import os
from playwright.async_api import async_playwright
from frontend_card_visibility import VISUAL, assert_faces, visible_in_viewport
from frontend_match import add, api, start, state

async def check_spread(page):
 settings=page.locator('[data-open-settings]')
 slider=page.get_by_role('slider',name='手牌间距')
 hand=page.locator('#hand')
 assert not await slider.count() and not await hand.locator('.fan-layout-toggle').count()
 await settings.click()
 assert await slider.get_attribute('min')=='60' and await slider.get_attribute('max')=='125'
 original=await slider.input_value()
 await page.locator('[name=fanLayout]').select_option('flat')
 await page.locator('[data-save]').click()
 await page.locator('#hand.flat-hand').wait_for()
 await visible_in_viewport(page,'.hand-card:last-child')
 assert await page.locator('.hand-card').evaluate_all('es=>es.every((e,i)=>!i||es[i-1].querySelector(".fan-face").getBoundingClientRect().right<=e.getBoundingClientRect().left)')
 distances=[]
 for value in ['60','125',original]:
  await settings.click()
  await page.locator('[name=fanLayout]').select_option('fan')
  await slider.fill(value)
  await page.locator('[data-save]').click()
  await page.locator('#hand:not(.flat-hand)').wait_for()
  assert await hand.evaluate("el=>el.style.getPropertyValue('--fan-step')")==value+'px'
  assert await page.evaluate('ArcaneUI.preferences().fanSpread')==int(value)
  distances.append(await page.locator('.hand-card').evaluate_all(
   'es=>es[1].getBoundingClientRect().left-es[0].getBoundingClientRect().left'))
 # On narrow boards the width of an exposed strip takes priority over spacing.
 assert 43<=distances[0]<=distances[1]<=125, distances
 if page.viewport_size['width']>=1366: assert distances[0]<distances[1], distances

async def check_table(page):
 assert await page.evaluate("""()=>{
  const box=s=>document.querySelector(s).getBoundingClientRect();
  const arena=box('#arena'), hand=box('.hand-cards'), log=box('#battle-log'), buttons=box('#turn-actions');
  return Math.abs(hand.left+hand.right-arena.left-arena.right)<1
   && buttons.right<arena.left && log.left>arena.right && log.top>=box('.fixed-inspector').bottom
   && log.top<arena.bottom && log.bottom<=innerHeight && buttons.bottom<=innerHeight
   && box('.dock-tabs').right<hand.left && document.documentElement.scrollHeight<=innerHeight+1;
 }""")

async def run():
 async with async_playwright() as pw:
  browser=await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM','/usr/bin/chromium'),headless=True,args=['--no-sandbox'])
  room,pages,errors=await start(browser)
  actor=(await state(pages[0]))['current_turn']; a=pages[actor]
  await a.wait_for_function('window.__arcaneDebug.gameState.value.phase==="main"')
  # The actor's opening hand includes any first-turn draw. Wait for the
  # sentinel skill itself before freezing the instance order for traversal.
  opening=len((await state(a))['you']['hand'])
  for _ in range(30-opening): await add(room,actor,'1021001','hand')
  await add(room,actor,'3611101','hand') # Skill is inspectable but cannot be played from hand.
  await a.wait_for_function('window.__arcaneDebug.myHand.value.length===31 && window.__arcaneDebug.myHand.value.at(-1).number==="3611101"')
  cards=(await state(a))['you']['hand']
  ids=[c['instance_id'] for c in cards]
  assert len(set(ids))==len(ids)
  await a.evaluate('window.__sent=[]')
  names={c['instance_id']:c['name'] for c in cards}
  for width,height in [(1440,1000),(1366,768),(1024,768),(920,760)]:
   await a.set_viewport_size(dict(width=width,height=height))
   # Cached previews can finish before ResizeObserver recalculates fan spacing.
   await a.evaluate("() => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)))")
   await assert_faces(a)
   first=a.locator('.hand-card').first
   await first.focus(); await a.keyboard.press('Home'); await a.keyboard.press('Escape')
   await check_table(a)
   before_board=await a.locator('#arena').bounding_box()
   # Repeated sweeps across exposed hit strips; raised artwork cannot catch the pointer.
   rects=await a.locator('.hand-card').evaluate_all('(es)=>es.map(e=>{const r=e.getBoundingClientRect();return {id:e.dataset.instanceId,x:r.x+8,y:r.y+70,rect:[r.x,r.y,r.width,r.height]}})')
   for _ in range(3):
    for r in rects:
     await a.mouse.move(r['x'],r['y'])
     await a.wait_for_timeout(35)
     assert await a.locator('.fixed-inspector .inspector-image').get_attribute('alt')==names[r['id']],r
     hit=await a.evaluate('p=>document.elementFromPoint(p.x,p.y)?.closest(".hand-card")?.dataset.instanceId',r)
     assert hit==r['id'],(hit,r)
   after=await a.locator('.hand-card').evaluate_all('(es)=>es.map(e=>{const r=e.getBoundingClientRect();return [r.x,r.y,r.width,r.height]})')
   assert after==[r['rect'] for r in rects], (after,[r['rect'] for r in rects])
   assert await a.locator('#arena').bounding_box()==before_board
   assert await a.locator('.hand-card > .fan-face').count()==len(rects)
   assert not await a.locator('.hand-card > img').count()
   assert await a.locator('.hand-card').last.evaluate('el=>[...el.parentElement.children].every(c=>c===el||+getComputedStyle(c).zIndex<+getComputedStyle(el).zIndex)')
   assert await a.evaluate('''()=>{const b=document.querySelector('#hand').getBoundingClientRect();return [...document.querySelectorAll('.fan-face')].every(e=>{const r=e.getBoundingClientRect();return r.left>=b.left && r.right<=b.right})}'''), 'outer fan face clipped'
   await a.wait_for_function('(()=>{const e=document.querySelector(".fixed-inspector .inspector-image");return e?.complete && e.naturalWidth>0})()')
   before=await a.locator('.fixed-inspector .inspector-image').get_attribute('src')
   await a.locator('.fixed-inspector .inspector-image').hover()
   assert await a.locator('.fixed-inspector .inspector-image').get_attribute('src')==before
   assert await a.evaluate('''()=>{const a=document.querySelector('#arena').getBoundingClientRect(),b=document.querySelector('.fixed-inspector').getBoundingClientRect();return b.left>=a.right}''')
   assert await a.locator('.hand-card[aria-pressed=true]').count()==0
   # Arrow traversal reaches every instance, including identical printed cards, across pages.
   await first.focus(); await a.keyboard.press('Home')
   reached=[]
   for i in range(len(ids)):
    reached.append(await a.evaluate('document.activeElement.dataset.instanceId'))
    if i+1<len(ids): await a.keyboard.press('ArrowRight')
   assert reached==ids
   await a.locator('.hand-card').last.click(button='right')
   await a.get_by_role('dialog',name=names[ids[-1]],exact=True).wait_for()
   assert not await a.locator('.context-menu').count()
   assert await a.locator('.hand-card[aria-pressed=true]').count()==0 # unplayable skill
   await a.keyboard.press('Escape')
   await a.keyboard.press('Home'); await a.keyboard.press('End')
   assert await a.evaluate('document.activeElement.dataset.instanceId')==ids[-1]
   await a.keyboard.press('Home')
   await check_spread(a)
   await a.locator('.hand-card').first.focus()
   await a.screenshot(path=str(VISUAL/f'fan-interaction-{width}.png'),animations='disabled')
   assert await a.evaluate('window.__sent.filter(m=>m.action!=="client_log").length')==0
  # With resources available, keyboard chooses a companion, never submits it.
  api('/api/test-room/elements',dict(room_id=room,player=actor,mode='set',elements={e:30 for e in ['火','水','气','地','光','暗','无']}))
  await a.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["无"]===30')
  await a.locator('.hand-card').first.focus(); await a.keyboard.press('Home')
  for _ in range(opening): await a.keyboard.press('ArrowRight')
  assert await a.evaluate('document.activeElement.dataset.instanceId')==ids[opening]
  await a.keyboard.press('Enter')
  assert not await a.locator('.context-menu').count()
  assert await a.locator('.hand-card[aria-pressed=true]').count()==1
  assert not await a.locator('.fixed-inspector').is_visible() # does not displace active targeting
  await a.locator('.my-board .unit-img').first.click(button='right')
  await a.locator('.card-detail-modal').wait_for()
  await a.keyboard.press('Escape')
  assert await a.locator('.hand-card[aria-pressed=true]').count()==1
  assert await a.locator('.summon-target').count()
  await a.locator('#decision').get_by_role('button',name='取消选择',exact=True).click()
  assert not await a.locator('.card-detail-modal,.context-menu,.summon-target,.hand-card[aria-pressed=true]').count()
  assert await a.evaluate('window.__sent.filter(m=>m.action!=="client_log").length')==0
  # The former per-card scroll boost remains available in the shared hand control.
  await add(room,actor,'3321002','skill_slot')
  await add(room,actor,'2121003','hand')
  await a.wait_for_function('window.__arcaneDebug.myHand.value.some(c=>c.number==="2121003")')
  await a.locator('.my-board .slot',has_text='雷击').click()
  await a.locator('.hand-card').first.focus(); await a.keyboard.press('End')
  await a.locator('.fan-boost').click()
  assert '取消强化' in await a.locator('.fan-boost').inner_text()
  assert await a.locator('.hand-card.boost-selected').count()==1
  await a.locator('.fan-boost').click()
  assert await a.locator('.hand-card.boost-selected').count()==0
  await a.locator('#decision').get_by_role('button',name='取消选择',exact=True).click()
  assert await a.evaluate('window.__sent.filter(m=>m.action!=="client_log").length')==0
  # Presentation boundary only: zero cards after being on the last page clamps safely.
  await a.locator('.hand-card').first.focus(); await a.keyboard.press('End')
  await a.evaluate('window.__savedHand=window.__arcaneDebug.gameState.value.you.hand; window.__arcaneDebug.gameState.value.you.hand=[]')
  await a.get_by_text('暂无手牌',exact=True).wait_for()
  assert await a.locator('.hand-card').count()==0
  assert not await a.get_by_role('button',name='下一页手牌').count()
  await a.evaluate('window.__arcaneDebug.gameState.value.you.hand=window.__savedHand; delete window.__savedHand')
  assert not errors,errors
  await browser.close()
  print('PASS fan: 31+ cards, duplicate instances, stable mouse hit strips, persistent preview, all-card keyboard traversal, disabled/selected cards, no hover/key submission, paging/spread/flat layout, scroll boost toggle, isolated empty-hand fixture; 1440/1366/1024/920')
if __name__=='__main__': asyncio.run(run())
