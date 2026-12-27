"""Desktop interaction review: menus, fixed reader, private card backs, direct actions."""
from frontend_card_visibility import *

async def run():
 async with async_playwright() as pw:
  browser=await pw.chromium.launch(executable_path=os.getenv('ARCANE_CHROMIUM','/usr/bin/chromium'),headless=True,args=['--no-sandbox'])
  room,pages,errors=await start(browser); actor=(await state(pages[0]))['current_turn']; a=pages[actor]; b=pages[1-actor]
  await add(room,actor,'1021001','unit',col=0,row=0)
  await add(room,actor,'2021018','hand')
  await add(room,actor,'2521110','hand')
  api('/api/test-room/elements',dict(room_id=room,player=actor,mode='set',elements={'光':5}))
  await a.wait_for_function('window.__arcaneDebug.gameState.value.you.elements["光"]===5')
  prayer=a.locator('.hand-card[data-card-number="2521110"]')
  hero=(await state(a))['you']['hero']
  for width,height in [(1440,1000),(1366,768),(1024,768)]:
   await a.set_viewport_size(dict(width=width,height=height))
   card=a.locator('.my-board .unit-img[alt="'+hero['name']+'"]')
   await card.hover()
   await a.locator('.fixed-inspector h3').filter(has_text=hero['name']).wait_for()
   await card.click(button='middle')
   assert not await a.locator('.card-detail-modal,.context-menu').count()
   await card.click(button='right')
   assert not await a.locator('.context-menu').count()
   assert await a.locator('.card-detail-info h3').inner_text()==hero['name']
   await a.locator('.card-detail-modal .close-btn').click()
   # Only an ambiguous play needs a menu. Exercise keyboard and viewport-edge placement.
   await prayer.focus(); await a.keyboard.press('Enter')
   assert await a.locator('.context-menu').is_visible()
   assert await a.get_by_role('menuitem').count()==2
   await a.keyboard.press('End'); await a.keyboard.press('Home'); await a.keyboard.press('Escape')
   assert await a.locator('.context-menu').count()==0
   for x,y in [(1,1),(width-1,1),(1,height-1),(width-1,height-1)]:
    await prayer.dispatch_event('click',{'clientX':x,'clientY':y})
    await a.wait_for_timeout(50)
    assert await a.locator('.context-menu').evaluate('(e)=>{const r=e.getBoundingClientRect();return r.left>=0&&r.top>=0&&r.right<=innerWidth&&r.bottom<=innerHeight}')
    await a.keyboard.press('Escape')
   await prayer.click()
   await a.screenshot(path=str(VISUAL/f'menu-reader-{width}.png'),animations='disabled')
   await a.keyboard.press('Escape')
  await a.set_viewport_size(dict(width=1440,height=1000))
  # The card itself consumes directly. Two simultaneous clicks cannot send twice.
  unit=a.locator('.my-board .unit-img[alt="巫师的学徒"]')
  assert not await a.locator('.my-board [data-command="consume"]').count()
  await a.evaluate('window.__sent=[]')
  before=(await state(a))['revision']
  await unit.evaluate('(e)=>{e.click();e.click()}')
  await a.wait_for_function('r=>window.__arcaneDebug.gameState.value.revision>r',arg=before)
  assert await a.evaluate('window.__sent.filter(m=>m.action==="consume").length')==1
  assert await a.locator('.action-review').count()==0
  assert (await state(a))['you']['units'][0][0]['is_horizontal']
  await unit.click()
  assert not await a.locator('.card-detail-modal').count()
  await unit.click(button='right')
  assert await a.locator('.card-detail-info h3').inner_text()=='巫师的学徒'
  await a.keyboard.press('Escape')
  # Check the same inspect and consume actions at phone width.
  await add(room,actor,'1021001','unit',col=2,row=0)
  await a.set_viewport_size(dict(width=390,height=844))
  mobile=a.locator('.my-board .unit-cell[data-col="2"][data-row="0"]')
  await mobile.locator('.unit-img').click(button='right')
  assert not await a.locator('.context-menu').count()
  assert await a.locator('.card-detail-info h3').inner_text()=='巫师的学徒'
  await a.keyboard.press('Escape')
  await mobile.locator('.unit-img').click()
  await a.wait_for_function('window.__arcaneDebug.gameState.value.you.units[2][0].is_horizontal')
  assert not await a.locator('.card-detail-modal').count()
  assert await a.evaluate('window.__sent.filter(m=>m.action==="consume").length')==2
  await a.set_viewport_size(dict(width=1440,height=1000))
  # A hidden counter is only shown as a back to the opponent.
  await a.locator('.hand-card').first.focus(); await a.keyboard.press('End')
  trap=a.locator('.hand-card[data-card-number="2021018"]')
  await trap.click()
  await a.locator('[data-slot-lane="my-equipment"] .slot').first.click()
  await a.wait_for_function('window.__arcaneDebug.gameState.value.you.equipment.some(c=>c?.is_set_counter)')
  await b.wait_for_function('window.__arcaneDebug.gameState.value.opponent.equipment.some(c=>c?.is_hidden)')
  assert await a.locator('.my-board .set-card-back').count()==1
  hidden=b.locator('.opponent-board .set-card-back')
  assert await hidden.count()==1
  assert await hidden.get_attribute('src')=='assets/card-back.png'
  assert await hidden.evaluate('img=>img.complete && img.naturalWidth>0')
  await hidden.hover(); await hidden.click()
  assert '奥术符文' not in await b.locator('.fixed-inspector').inner_text()
  assert await b.locator('.card-detail-modal,.context-menu').count()==0
  # No leaked image request/name/card number in the hidden opponent slot.
  assert '2021018' not in await hidden.locator('..').inner_html()
  await b.screenshot(path=str(VISUAL/'private-card-back.png'),animations='disabled')
  assert not errors,errors
  await browser.close()
  print('PASS usability: hero inspection, edge-clamped play menus, Escape, duplicate protection, direct consumption, hidden cards; 1440/1366/1024/390')
if __name__=='__main__': asyncio.run(run())
