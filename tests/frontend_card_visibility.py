"""Layout regression for full card faces in the real two-client match.
Run against the local server: python tests/frontend_card_visibility.py.
Also imported by match/reactions so server-issued decisions are checked.
"""
from frontend_match import *
VISUAL = Path('agent-data/usability-review'); VISUAL.mkdir(parents=True, exist_ok=True)
FACES = '.unit-img,.terrain-img,.slot-img,.hand-card-img,.sp-art > img,.pending-card-img,.defense-skill-img,.card-img-large,.spell-info-img'

async def assert_faces(page):
    await page.wait_for_function('''selector => [...document.querySelectorAll(selector)]
      .filter(i=>i.getClientRects().length).every(i=>i.complete && i.naturalWidth>0)''', arg=FACES, timeout=60000)
    problems = await page.evaluate('''selector => {
      const failures=[];
      for(const img of document.querySelectorAll(selector)) {
        if(!img.getClientRects().length) continue;
        const r=img.getBoundingClientRect(), css=getComputedStyle(img);
        const parent=img.parentElement, p=parent.getBoundingClientRect();
        if(css.visibility==='hidden' || r.width<1 || r.height<1) failures.push('hidden image '+img.className);
        // Original paintings fill a crop. The inspector, decisions and pile still
        // present printed cards in full. Check the rendered fit in each case.
        const artwork=img.matches('[data-artwork="true"]:not([data-art-fallback])');
        if(artwork) {
          if(css.objectFit!=='cover') failures.push('stretched artwork '+img.className);
          if(Math.abs(p.width-r.width)>3 || Math.abs(p.height-r.height)>3)
            failures.push('artwork does not fill frame '+img.className);
        } else if(!img.matches('[data-art-fallback]') && css.objectFit!=='contain') {
          if(Math.abs(parseFloat(css.width)*img.naturalHeight/img.naturalWidth-parseFloat(css.height))>2)
            failures.push('aspect ratio '+img.className);
        }
        if(!img.matches('[data-art-fallback]') && (r.top<p.top-1 || r.bottom>p.bottom+1))
          failures.push('clipped by card '+img.className);
        const badge=parent.querySelector(':scope > .unit-life-badge');
        if(badge) {
          const b=badge.getBoundingClientRect(), style=getComputedStyle(badge);
          if(b.left<p.left || b.right>p.right || b.top<p.top || b.bottom>p.bottom)
            failures.push('life badge outside card face');
          if(Number(style.zIndex)<=Number(css.zIndex||0)) failures.push('life badge behind card image');
          if(style.pointerEvents!=='none') failures.push('life badge intercepts target');
        }
        if(parent.matches('.slots .slot')) {
          const title=parent.querySelector('.slot-card-name')?.getBoundingClientRect();
          const stats=parent.querySelector('.slot-combat-stats');
          if(stats) {
            const b=stats.getBoundingClientRect();
            if(!b.height || b.bottom>p.bottom || b.top<p.top || b.top<title?.bottom-1 || Number(getComputedStyle(stats).zIndex)<=Number(css.zIndex||0))
              failures.push('combat values obscured or clipped '+stats.innerText);
          }
        }
      }
      if(innerWidth>820) for(const cell of document.querySelectorAll('.unit-cell:has(.unit-img)')) {
        if(cell.querySelectorAll('.unit-life-badge').length!==1) failures.push('missing life badge');
        if(getComputedStyle(cell.querySelector('.unit-hp')).display!=='none') failures.push('duplicate life row');
      }
      if(document.documentElement.scrollWidth>innerWidth) failures.push('page horizontal overflow');
      const layout=document.querySelector('.game-layout');
      if(layout.scrollWidth>layout.clientWidth+1) failures.push('layout horizontal overflow');
      return failures;
    }''', FACES)
    assert not problems, problems

async def visible_in_viewport(page, selector):
    await page.wait_for_function('''selector=>[...document.querySelectorAll(selector)].filter(e=>e.getClientRects().length).every(e=>{const r=e.getBoundingClientRect();return r.top>=0 && r.bottom<=innerHeight+1 && r.left>=0 && r.right<=innerWidth+1})''',arg=selector,timeout=3000)
    failures=await page.locator(selector).evaluate_all("""els=>els.filter(e=>e.getClientRects().length).flatMap(e=>{
      const r=e.getBoundingClientRect();
      if(r.top<0 || r.bottom>innerHeight+1 || r.left<0 || r.right>innerWidth+1) return ['outside viewport '+e.className];
      const hit=document.elementFromPoint((r.left+r.right)/2,(r.top+r.bottom)/2);
      return hit && (e.contains(hit)||hit===e) ? [] : ['covered '+e.className+' by '+hit?.className];
    })""")
    assert not failures,failures

async def dock_check(page):
    width=page.viewport_size['width']
    if width>820:
        for end in [False,True]:
            await page.locator('#arena').evaluate('(e,end)=>{e.scrollTop=end?e.scrollHeight:0}',end)
            await visible_in_viewport(page, '#hand')
            await page.locator('.decision-scroll').evaluate_all('(els,end)=>els.forEach(e=>e.scrollTop=end?e.scrollHeight:0)',end)
            await visible_in_viewport(page, '#decision .pending-actions,#decision .defense-actions,#decision .workspace-footer')
        assert await page.evaluate('document.documentElement.scrollHeight<=innerHeight+1')
    else:
        await page.locator('.mobile-jump a[href="#hand"]').click()
        await visible_in_viewport(page, '.mobile-jump,#hand')
        await page.locator('.mobile-jump a[href="#decision"]').click()
        await visible_in_viewport(page, '.mobile-jump,#decision .pending-actions,#decision .defense-actions,#decision .workspace-footer')
        await page.locator('.decision-scroll').evaluate_all('(els)=>els.forEach(e=>e.scrollTop=e.scrollHeight)')
        await visible_in_viewport(page, '#decision .pending-actions,#decision .defense-actions,#decision .workspace-footer')

async def reset_zones(page):
    await page.evaluate("""()=>document.querySelectorAll('.game-layout,#arena,.hand-cards,.skill-pool-grid,.slots,.decision-scroll').forEach(e=>{e.scrollTop=0;e.scrollLeft=0})""")

async def decision_views(page, name):
    for width,height in [(1440,1000),(1366,768),(1024,768)]:
        await page.set_viewport_size(dict(width=width,height=height))
        await assert_faces(page)
        await dock_check(page)
        await reset_zones(page)
        if width<=820: await page.locator('.mobile-jump a[href="#decision"]').click()
        await page.screenshot(path=str(VISUAL/f'{name}-{width}.png'), animations='disabled')
        await page.locator('.decision-scroll').evaluate_all('(els)=>els.forEach(e=>e.scrollTop=e.scrollHeight)')
        await page.screenshot(path=str(VISUAL/f'{name}-{width}-bottom.png'), animations='disabled')
    await page.set_viewport_size(dict(width=1440,height=1000))

async def run():
 async with async_playwright() as pw:
  browser=await pw.chromium.launch(executable_path=os.environ.get('ARCANE_CHROMIUM','/usr/bin/chromium'),headless=True,args=['--no-sandbox'])
  room,pages,errors=await start(browser)
  for owner in range(2):
   for col in range(3):
    for row in range(3):
     if (col,row)!=(1,1): await add(room,owner,['1021014','1621109','1021002'][(col+row)%3],'unit',col=col,row=row)
   for num in ['3611101','3321002','3221001','3121001','3001001']: await add(room,owner,num,'skill_slot')
   for num in ['2021013','2311002','2321001','2011001','2011002']: await add(room,owner,num,'equipment')
   for _ in range(12): await add(room,owner,'1021001','hand')
  actor=(await state(pages[0]))['current_turn']; a=pages[actor]
  snapshot=await state(a)
  for card in [snapshot['you']['hero'],snapshot['you']['skills'][0]]:
   api('/api/test-room/card-state',dict(room_id=room,player=actor,instance_id=card['instance_id'],horizontal=True,statuses={'护盾':2},mode='replace'))
  await a.wait_for_function('window.__arcaneDebug.gameState.value.you.hero.is_horizontal')
  for width,height in [(1440,1000),(1366,768),(1024,768)]:
   await a.set_viewport_size(dict(width=width,height=height))
   await assert_faces(a)
   await dock_check(a)
   # Skill-pool actions remain reachable inside their own dock; no document scrolling.
   await a.locator('.dock-tabs').get_by_role('button',name='技能池',exact=True).click()
   await a.locator('.sp-card').first.hover()
   assert await a.evaluate("""()=>{
     const box=s=>document.querySelector(s).getBoundingClientRect();
     const rack=box('.skill-pool-grid'), arena=box('#arena'), log=box('#battle-log');
     return Math.abs(rack.left+rack.right-arena.left-arena.right)<1 &&
       log.left>arena.right && log.top<arena.bottom &&
       document.querySelectorAll('.sp-card:first-child img[data-artwork="true"]').length===1;
   }""")
   next_page=a.get_by_role('button', name='下一页技能')
   if await next_page.count() and await next_page.is_enabled():
    first_id=await a.locator('.sp-card').first.get_attribute('data-instance-id')
    await next_page.click()
    assert first_id!=await a.locator('.sp-card').first.get_attribute('data-instance-id')
   last=a.locator('.sp-card').last
   assert not await a.locator('.sp-card > .mini-btn').count()
   await last.scroll_into_view_if_needed()
   name=await last.locator('.sp-name').inner_text()
   await last.click(button='right')
   assert await a.locator('.card-detail-modal h3').inner_text()==name
   await a.locator('.card-detail-modal .close-btn').click()
   await a.locator('.dock-tabs button').first.click()
   await reset_zones(a)
   dimensions=await a.evaluate('''()=>Object.fromEntries(['#hand','#arena','#decision','.unit-img','.hand-card-img'].map(s=>{const r=document.querySelector(s).getBoundingClientRect();return[s,{x:r.x,y:r.y,width:r.width,height:r.height}]}))''')
   (VISUAL/f'layout-{width}.json').write_text(json.dumps(dimensions,indent=2))
   await a.screenshot(path=str(VISUAL/f'dense-{width}.png'),full_page=True,animations='disabled')
   await a.locator('#arena').evaluate('(e)=>{e.scrollTop=e.scrollHeight}')
   await a.screenshot(path=str(VISUAL/f'dense-{width}-arena-bottom.png'),animations='disabled')
   await a.locator('.hand-card').first.focus()
   await a.keyboard.press('End')
   await a.screenshot(path=str(VISUAL/f'hand-preview-{width}.png'),animations='disabled')
   await a.locator('.fixed-inspector').get_by_role('button',name='放大查看').click()
   await assert_faces(a)
   await a.locator('.card-detail-modal').screenshot(path=str(VISUAL/f'inspector-{width}.png'),animations='disabled')
   await a.locator('.card-detail-modal .close-btn').click()
   await a.locator('.hand-card').first.focus()
   await a.keyboard.press('Home')
   await a.keyboard.press('Escape')
  assert not errors,errors
  await browser.close()
  print('PASS desktop formation: pinned hand/confirmation, two dense boards, skills/equipment, last hand, inspector; 1440/1366/1024; full card ratios')
if __name__=='__main__': asyncio.run(run())
