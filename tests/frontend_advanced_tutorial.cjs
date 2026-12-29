/* Exercise the three fire chapters and the independent Dawn duel through visible
 * controls. Pass --dawn-only to enter the deck lesson with no earlier progress.
 * Pass --english for English text, mid-scene and mid-quiz language changes.
 * Use the same ARCANE_URL / ARCANE_CHROME as frontend_tutorial.cjs. */
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { chromium } = require('playwright');

const base = process.env.ARCANE_URL || 'http://localhost:9090';
const mobile = process.env.ARCANE_TUTORIAL_MOBILE === '1';
const dawnOnly = process.argv.includes('--dawn-only');
const english = process.argv.includes('--english');
const out = path.resolve('agent-data/frontend-tutorial' + (english ? '-en' : ''));
fs.mkdirSync(out, { recursive: true });

(async () => {
  const browser = await chromium.launch({ headless: true, executablePath: process.env.ARCANE_CHROME || undefined });
  const context = await browser.newContext({ viewport: mobile ? { width: 390, height: 844 } : { width: 1920, height: 1080 },
    isMobile: mobile, hasTouch: mobile, ignoreHTTPSErrors: true });
  if (english) {
    await context.route(/^https:\/\/(?!localhost|127\.0\.0\.1)/, route => route.abort());
    await context.addInitScript(() => localStorage.setItem('eraofarcane.preferences.v1', '{"language":"en"}'));
  }
  const page = await context.newPage();
  const sent = [];
  page.on('websocket', socket => socket.on('framesent', frame => sent.push(frame.payload)));
  const translated = source => english ? page.evaluate(text => ArcaneI18n.message(text), source) : source;
  async function checkEnglish(selector) {
    const view = page.locator(selector);
    const text = await view.innerText();
    assert(!/[\u3400-\u9fff]/.test(text), 'untranslated tutorial text: ' + text);
    assert(await view.evaluate(el => el.scrollWidth <= el.clientWidth + 2), 'tutorial overflow: ' + text);
  }
  async function switchBack(selector) {
    const progress = (await state()).tutorial;
    const before = await page.locator(selector).innerText();
    const old = sent.length;
    await page.evaluate(() => ArcaneI18n.setLanguage('zh-CN'));
    assert.match(await page.locator(selector).innerText(), /[\u3400-\u9fff]/);
    await page.evaluate(() => ArcaneI18n.setLanguage('en'));
    assert.equal(await page.locator(selector).innerText(), before);
    assert.deepEqual((await state()).tutorial, progress, 'locale switch changed lesson state');
    assert.equal(sent.length, old, 'locale switch sent a match action');
  }
  page.setDefaultTimeout(12000);
  const errors = [];
  page.on('pageerror', err => errors.push(err.message));
  page.on('websocket', socket => socket.on('framereceived', ({payload}) => {
    let m;
    try { m = JSON.parse(payload); } catch { return; }
    if (m.type === 'error' || (m.type === 'action_result' && !m.ok)) errors.push(m.message || m.type);
  }));
  const state = () => page.evaluate(() => window.__arcaneDebug?.gameState.value);
  async function shot(name, art) {
    // Let the illustration and the hint settle, even when playing faster than a human.
    if (art) await page.waitForFunction(selector => {
      const images = [...document.querySelectorAll(selector)];
      return images.length && images.every(img => img.naturalWidth > 0);
    }, art, {timeout:3000}).catch(error => {
      if (error.name !== 'TimeoutError') throw error; // remote artwork is optional
    });
    if (name.startsWith('dawn-')) await page.locator('.arcane-toast').waitFor({state: 'hidden'});
    return page.screenshot({path: path.join(out, (mobile ? 'advanced-mobile-' : 'advanced-') + name + '.png')});
  }
  const byID = id => `[data-instance-id="${id}"]`;
  const waitLesson = (id, index, tab = page) => tab.waitForFunction(([id, index]) => {
    const lesson = window.__arcaneDebug?.gameState.value?.tutorial;
    return lesson?.lesson_id === id && lesson.index === index;
  }, [id, index]);
  async function playCard(id, scope = '.my-board') {
    await page.locator(scope + ' ' + byID(id)).first().click();
    if (await page.locator('[data-placing-equipment]').count()) await page.locator('[data-placing-equipment]').click();
    const prompt = page.locator('.sorcery-confirm');
    if (await prompt.count()) {
      assert.equal(await prompt.innerText(), english ? 'Cast' : '释放');
      await page.locator('.slot:has(.sorcery-confirm)').click();
    }
  }
  async function submitIfNeeded(index) {
    // These decks spend a single element. Actions either submit immediately or
    // pause at the review panel (including the hero's once-per-game ability).
    await page.waitForFunction(i => window.__arcaneDebug.gameState.value.tutorial.index !== i ||
      document.querySelector('.action-review .workspace-footer .btn-success:not(:disabled)'), index);
    const submit = page.getByRole('button', {name: english ? 'Confirm Action' : '确认行动', exact: true});
    if (await submit.isVisible()) await submit.click();
  }
  async function defend(d, cues) {
    const choose = page.locator('.tutorial-defense-choice');
    const advance = page.locator('.defense-step-actions .step-advance');
    async function checkCue(step) {
      if (!cues) return;
      const guide = await page.locator(mobile ? '.tutorial-defense-coach .tutorial-mobile-cue' : '.tutorial-cue').innerText();
      assert(guide.includes(await translated(cues[step].text)) && guide.includes(await translated(cues[step].instruction)), 'wrong defense cue at stage ' + step);
    }
    assert.equal(d.skill_ids.length, 1);
    await checkCue(0);
    await choose.click();
    await checkCue(1);
    for (const id of d.boost_ids || []) await choose.click();
    await advance.click();
    await checkCue(2);
    for (const _ of d.overexert_ids) {
      assert(await page.locator('[data-defense-action="submit"]').isDisabled(), 'payment unlocked before enough sources were tapped');
      await choose.click();
    }
    await shot('defense');
    await page.locator('[data-defense-action="submit"]').click();
  }
  async function act(c) {
    const {action, data: d} = c.allowed;
    console.log(`${c.lesson_id} ${c.index} ${c.title} [${action}]`);
    switch (action) {
      case 'mulligan': return page.locator('[data-tutorial-keep]').click();
      case 'tutorial_continue':
        if (c.focus !== 'scene') {
          assert.equal(await page.locator('.tutorial-scene').count(), 0);
          const proceed = page.locator('[data-tutorial-continue]');
          if (c.text) assert((await page.locator('.tutorial-cue').innerText()).includes(await translated(c.text)), 'missing text for ' + c.title);
          if (c.focus === 'skill_tab') {
            assert.equal(await proceed.count(), 0);
            const tab = page.locator(mobile ? 'a[data-tutorial-skills]' : '#match-dock [data-tutorial-skills]');
            assert(await tab.evaluate(el => el.classList.contains('tutorial-focus')));
            return tab.click();
          }
          if (c.question) {
            assert(await proceed.isDisabled());
            const { correct, options } = c.question;
            const cue = page.locator('.tutorial-cue');
            assert(c.instruction && !(await cue.innerText()).includes(await translated(c.instruction)), 'keep the hint hidden until an attempt');
            await page.locator(`[data-tutorial-option="${(correct + 1) % options.length}"]`).click();
            if (english) {
              await switchBack('.tutorial-cue');
              await checkEnglish('.tutorial-cue');
            }
            assert(await proceed.isDisabled(), 'a missed answer should allow another attempt');
            assert((await cue.innerText()).includes(await translated(c.instruction)), 'a missed answer should explain what to reconsider');
            await page.locator(`[data-tutorial-option="${correct}"]`).click();
            assert((await page.locator('.tutorial-cue').innerText()).includes(await translated(c.question.explanation)));
            await shot('dawn-quiz-' + c.index);
          }
          return proceed.click();
        }
        assert.equal(c.index, 0);
        assert(!c.question);
        await page.locator('.tutorial-dialogue img').waitFor();
        await page.waitForFunction(() => document.querySelector('.tutorial-dialogue img')?.naturalWidth > 0);
        const portrait = await page.locator('.tutorial-dialogue img').boundingBox();
        assert(portrait.width <= 440 && portrait.height <= 600, 'portrait overflow');
        const next = page.locator('[data-story-next]');
        await next.click();
        await page.getByRole('button', {name:english ? 'Previous' : '上一句'}).click();
        if (!mobile || c.lesson_id !== 'fire-union') {
          while (await next.isVisible()) await next.click();
        } else {
          assert.equal(await page.locator('[data-tutorial-continue]').innerText(), english ? 'Skip Story' : '跳过剧情');
        }
        if (c.lesson_id === 'fire-union') {
          assert.equal((await state()).opponent.hero.number, 'tutorial-six');
          await page.locator('.opponent-board img[src$="tutorial-six.png"]').first().waitFor();
        }
        await shot(c.lesson_id + '-intro');
        return page.locator('[data-tutorial-continue]').click();
      case 'consume':
        if (c.consume_ids?.length > 1) {
          if (dawnOnly && c.consume_ids.length === 4) {
            // Take the last source first, then rejoin and batch the rest.
            const tapped = c.consume_ids.at(-1);
            await playCard(tapped);
            await waitLesson(c.lesson_id, c.index + 1);
            await page.reload();
            await waitLesson(c.lesson_id, c.index + 1);
            assert.deepEqual((await state()).tutorial.consume_ids.toSorted(), c.consume_ids.slice(0, -1).toSorted());
            return;
          }
          await page.locator('[data-consume-all].tutorial-focus').click();
          return waitLesson(c.lesson_id, c.index + c.consume_ids.length);
        }
        return playCard(d.instance_id);
      case 'summon':
        await playCard(d.instance_id, '.hand-cards');
        await page.locator(`.my-board .unit-cell[data-col="${d.col}"][data-row="${d.row}"]`).click();
        break;
      case 'equip':
        await playCard(d.instance_id, '.hand-cards');
        break;
      case 'learn_skill': {
        const skill = page.locator('.sp-card' + byID(d.instance_id));
        if (!await skill.isVisible()) await page.locator('#match-dock button').filter({hasText:english ? 'Skill Pool' : '技能池'}).click();
        await skill.click();
        assert.equal(await skill.locator('.card-confirm').innerText(), english ? 'Learn' : '学习');
        await skill.click();
        break;
      }
      case 'cast_spell':
        await playCard(d.instance_id);
        for (const id of d.boost_ids || []) {
          const boost = page.locator('.my-board ' + byID(id) + '[data-can-boost]');
          await boost.click();
          assert.equal(await boost.getAttribute('aria-pressed'), 'true');
        }
        if (d.target_type !== 'none') {
          const side = d.target_owner === 0 ? '.my-board' : '.opponent-board';
          await page.locator(`${side} .unit-cell[data-col="${d.target_col}"][data-row="${d.target_row}"]`).click();
        }
        break;
      case 'defend': return defend(d, c.defense_cues);
      case 'no_defend': return page.locator('[data-defense-action="no_defend"]').click();
      case 'end_turn': return page.locator('.btn-end-turn').click();
      case 'use_ability':
        assert.equal(d.ability_type, 'ultimate');
        if (c.lesson_id === 'dawn-duel') {
          await page.locator('.my-board ' + byID(d.instance_id) + ' [data-command="ultimate"]').click();
        } else await page.locator('.action-btn.ultimate').click();
        break;
      case 'resolve_action':
        for (const selected of d.selected) await page.locator('.pending-action-panel ' + byID(selected)).click();
        await page.locator('.pending-action-panel .pending-actions .btn-success').click();
        break;
      default: throw Error('Unexpected action ' + action);
    }
    await submitIfNeeded(c.index);
  }
  async function checkDawnStep(s, seen) {
    const c = s.tutorial, { action, data } = c.allowed;
    const guide = page.locator('#tutorial-guide .tutorial-cue');
    assert(await guide.isVisible(), 'missing guide for ' + c.title);
    if (c.text) assert((await guide.innerText()).includes(await translated(c.text)), 'missing hint for ' + c.title);
    const skill = id => s.you.skills.find(card => card?.instance_id === id);
    const dawn = s.you.skills.find(card => card?.number === '3511010');
    if (action === 'mulligan') {
      assert.equal(c.title, '起手换牌');
      assert.equal(s.phase, 'mulligan');
      assert.equal(s.you.skills.filter(Boolean).length, 0);
      assert.equal(s.you.units.flat().filter(Boolean).length, 1);
      assert(s.you.hand.some(card => card.number === '1521011'), 'save Sunwheel Mage for the finishing turn');
      await shot('dawn-opening', '.mulligan-cards img');
    }
    if (action === 'summon') assert(dawn, 'learn Dawn before building the board');
    if (c.consume_ids?.length > 1) seen.add('batch');
    if (c.question) seen.add('quiz');
    if (action === 'defend' && skill(data.skill_ids[0])?.number === '3521013') {
      assert(data.overexert_ids.length > 0);
      seen.add('moonlight');
    }
    if (action === 'cast_spell') {
      const spell = skill(data.instance_id);
      // Playwright scrolls before a click. Check the cue already revealed
      // the right card in the independently scrolling mobile skill row.
      if (mobile) await page.waitForFunction(selector => {
        const slot = document.querySelector(selector);
        if (!slot) return false;
        const card = slot.getBoundingClientRect(), row = slot.parentElement.getBoundingClientRect();
        return card.left >= row.left - 1 && card.right <= row.right + 1;
      }, '.my-board .slot.tutorial-focus' + byID(data.instance_id));
      if (spell.number === '3021012') seen.add('tempering');
      if (spell.number === '3521011') {
        assert.equal(data.target_owner, 0);
        assert(s.you.equipment.some(card => card?.number === '2521006'));
        seen.add('shelter');
        await shot('dawn-shelter');
      }
      if (spell === dawn) {
        assert(dawn.power > 8 && !dawn.is_horizontal);
        assert.equal(dawn.attack, 3);
        assert.equal(s.opponent.hero.current_life, seen.has('reset') ? 3 : 6);
        if (seen.has('reset')) {
          assert(seen.has('dawn-' + s.turn_number), 'cast twice in the same turn');
          seen.add('finisher');
          await shot('dawn-finisher');
        }
        seen.add('dawn-' + s.turn_number);
      }
    }
    if (action === 'resolve_action' && s.pending_action.type === 'blessing_of_light') {
      const ally = s.you.units.flat().find(card => card?.instance_id === data.selected[0]);
      assert(!ally.is_horizontal && ally.number === '1521006', 'bless the Flower of Life before tapping it');
      seen.add('blessing');
    }
    if (action === 'equip') {
      const flower = s.you.units.flat().find(card => card?.number === '1521006');
      assert(flower.is_horizontal && flower.elements_gain['光'] === 2);
      assert.equal(s.you.elements['光'], 6);
    }
    if (action === 'resolve_action' && s.pending_action.type === 'reset_skill') {
      assert(dawn.is_horizontal && seen.has('use_ability'));
      assert.deepEqual(data.selected, [dawn.instance_id]);
      seen.add('reset');
    }
  }
  async function checkSceneReconnect() {
    const scene = page.locator('.tutorial-scene[open]');
    const line = scene.locator('.tutorial-script [aria-live] p');
    const first = await line.innerText();
    await scene.locator('[data-story-next]').click();
    const second = await line.innerText();
    assert.notEqual(first, second);
    if (english) await switchBack('.tutorial-scene[open]');
    // A normal close suppresses automatic retries. The native story dialog
    // must yield to both controls, then reopen at the original line.
    await page.evaluate(() => window.__lessonSocket.close(1000));
    const overlay = page.locator('.connection-overlay');
    await overlay.getByRole('button', {name:english ? 'Leave Tutorial' : '退出教程'}).click();
    await page.getByRole('button', {name:english ? 'Keep Practicing' : '继续练习'}).click();
    await Promise.all([page.waitForEvent('websocket'), overlay.locator('[data-reconnect]').click()]);
    await overlay.waitFor({state:'hidden'});
    assert.equal(await line.innerText(), second);
  }
  async function checkSeatTakeover() {
    await page.locator('[data-tutorial-continue]').click();
    await waitLesson('fire-wind', 1);
    const replacement = await context.newPage();
    replacement.setDefaultTimeout(12000);
    replacement.on('pageerror', err => errors.push(err.message));
    const leaves = [];
    const record = req => {
      if (req.method() === 'POST' && req.url().endsWith('/api/tutorial/leave')) leaves.push(req.url());
    };
    page.on('request', record);
    try {
      await page.getByRole('button', {name:english ? 'Leave Tutorial' : '退出教程'}).click();
      const staleLeave = await page.locator('[data-leave]').elementHandle();
      // Duplicate this tab's private entry once, without sharing it in the URL.
      await replacement.addInitScript(({url, fields, state}) => {
        if (location.href !== url) return;
        for (const [key, value] of fields) sessionStorage.setItem(key, value);
        history.replaceState(state, '');
      }, await page.evaluate(() => ({url:location.href, fields:Object.entries(sessionStorage), state:history.state})));
      await replacement.goto(page.url());
      await waitLesson('fire-wind', 1, replacement);
      const overlay = page.locator('.connection-overlay');
      await overlay.getByText(english ? 'This seat is connected in another tab.' : '此席位已在其他页面连接').waitFor();
      await page.locator('[data-leave]').waitFor({state:'detached'});
      // Even an event queued on the old, detached button must be harmless.
      await staleLeave.evaluate(button => button.click());
      await overlay.getByRole('link', {name:english ? 'Back to Lobby' : '返回大厅'}).click();
      await page.locator('[data-mode=tutorial]').waitFor();
      await replacement.locator('[data-tutorial-continue]').click();
      await waitLesson('fire-wind', 2, replacement);
      assert.deepEqual(leaves, [], 'displaced tab tried to end the active lesson');
      await replacement.getByRole('button', {name:english ? 'Leave Tutorial' : '退出教程'}).click();
      await replacement.locator('[data-leave]').click();
      await replacement.locator('[data-mode=tutorial]').waitFor();
    } finally {
      page.off('request', record);
      await replacement.close();
    }
    await page.locator('[data-mode=tutorial]').click();
    await page.locator('[data-tutorial-lesson="fire-wind"]').click();
    await page.locator('[data-tutorial-start]').click();
  }
  async function checkTutorialExit() {
    const id = 'fire-wind';
    const waitForLeave = () => page.waitForResponse(r => r.url().endsWith('/api/tutorial/leave') && r.request().method() === 'POST');
    await waitLesson(id, 0);
    await checkSceneReconnect();
    await page.locator('[data-tutorial-continue]').click();
    await waitLesson(id, 1);
    const entry = page.url();
    assert.equal(await page.evaluate(() => ArcaneMatchSessions.list().length), 0);
    await page.getByRole('button', {name:english ? 'Leave Tutorial' : '退出教程'}).click();
    await page.getByRole('button', {name:english ? 'Keep Practicing' : '继续练习'}).click();
    await page.reload();
    await waitLesson(id, 1);
    // The brand link must follow the same rules as the tutorial's exit button.
    await page.locator('a.brand').click();
    const left = waitForLeave();
    await page.getByRole('dialog').getByRole('button', {name:english ? 'Leave Tutorial' : '离开教程'}).click();
    assert((await left).ok());
    await page.locator('[data-mode=tutorial]').waitFor();
    assert.equal(await page.locator('.hall-resume').count(), 0);
    assert.equal(await page.evaluate(url => ArcaneMatchSessions.readEntry(new URL(url)).has('player_id'), entry), false);
    assert.equal(await page.evaluate(() => ArcaneTutorial.completed('fire-wind')), false);
    await page.locator('[data-mode=tutorial]').click();
    await page.locator('[data-tutorial-lesson="fire-wind"]').click();
    await page.locator('[data-tutorial-start]').click();
    await waitLesson(id, 0);
    assert.notEqual(page.url(), entry);
    await page.locator('[data-tutorial-continue]').click();
    await waitLesson(id, 1);
    const restarting = waitForLeave();
    await page.getByRole('button', {name:english ? 'Restart' : '从头开始'}).click();
    assert((await restarting).ok());
    await waitLesson(id, 0);
    await checkSeatTakeover();
  }
  async function play(id) {
    await waitLesson(id, 0);
    const seen = new Set();
    let restored = false;
    for (;;) {
      const s = await state(), c = s.tutorial;
      assert.equal(c.lesson_id, id);
      assert(!c.failure, c.failure);
      if (c.completed) {
        assert.equal(s.phase, 'game_over');
        assert.equal(s.winner, 0);
        assert.equal(s.opponent.hero.current_life, 0);
        assert(restored);
        await page.locator('.tutorial-complete').waitFor();
        if (english) await checkEnglish('.tutorial-complete');
        assert.equal(await page.locator('[data-replay-offer], [data-save-replay]').count(), 0);
        if (id === 'fire-wind') assert(seen.has('summon') && seen.has('learn_skill'));
        if (id === 'fire-union') assert(seen.has('boost'));
        if (id === 'fire-night') assert(seen.has('use_ability') && seen.has('equip') && seen.has('defend'));
        if (id === 'dawn-duel') {
          for (const step of ['mulligan', 'summon', 'equip', 'batch', 'quiz', 'moonlight', 'blessing', 'shelter', 'tempering', 'finisher'])
            assert(seen.has(step), 'missing Dawn milestone: ' + step);
          await shot('dawn-victory');
        }
        assert(await page.evaluate(id => ArcaneTutorial.completed(id), id));
        break;
      }
      if (!c.waiting) {
        if (!restored && (c.allowed.action === 'defend' || (id !== 'dawn-duel' && c.alternative))) {
          restored = true;
          await page.reload();
          await waitLesson(id, c.index);
          assert.deepEqual((await state()).tutorial.allowed, c.allowed);
        }
        if (id === 'dawn-duel') await checkDawnStep(s, seen);
        else if (c.alternative) c.allowed = c.alternative;
        seen.add(c.allowed.action);
        if (c.allowed.action === 'cast_spell' && c.allowed.data.boost_ids?.length) seen.add('boost');
        if (c.focus === 'finish') assert.equal(await page.locator('.tutorial-focus').count(), 0);
        if (id === 'fire-wind' && c.allowed.action === 'summon') Object.assign(c.allowed.data, {instance_id:c.summon_ids[1], col:2, row:0});
        if (c.lesson_id === 'fire-union' && c.index === 1) {
          const art = page.locator('.opponent-board .unit-img[src$="tutorial-six.png"]');
          await art.waitFor();
          assert(await art.evaluate(img => img.naturalWidth > 0));
          await shot('six-board');
          if (!mobile) {
            await art.click({button:'right'});
            await page.locator('.card-detail-modal .card-img-large[src$="tutorial-six.png"]').waitFor();
            await shot('six-detail');
            await page.locator('.card-detail-modal .close-btn').click();
          }
        }
        if (english) {
          await checkEnglish(c.focus === 'scene' ? '.tutorial-scene[open]' : '.tutorial-cue');
          if (c.allowed.action === 'defend') await checkEnglish('.tutorial-defense-coach');
        }
        await act(c);
      }
      await page.waitForFunction(i => window.__arcaneDebug.gameState.value.tutorial.index > i, c.index);
    }
  }
  try {
    await page.goto(base + '/');
    const modes = page.locator('.mode-choices [data-mode]');
    await modes.first().waitFor();
    assert.deepEqual(await modes.evaluateAll(nodes => nodes.map(n => n.dataset.mode)),
      ['multiplayer', 'solo', 'adventure', 'tutorial']);
    assert.deepEqual(await modes.locator('.mode-number').allTextContents(), ['I', 'II', 'III', 'IV']);
    await page.locator('[data-mode=tutorial]').click();
    if (!dawnOnly) {
      await page.locator('[data-tutorial-lesson="fire-wind"]').click();
      if (english) await checkEnglish('[data-tutorial-menu]');
      await shot('catalog');
      await page.evaluate(() => sessionStorage.setItem('testFirstLessonSocket', '1'));
      await page.addInitScript(() => {
        if (!sessionStorage.getItem('testFirstLessonSocket')) return;
        sessionStorage.removeItem('testFirstLessonSocket');
        window.WebSocket = class extends WebSocket {
          constructor(...args) { super(...args); window.__lessonSocket = this; }
        };
      });
      await page.locator('[data-tutorial-start]').click();
      await checkTutorialExit();
      for (const id of ['fire-wind', 'fire-union', 'fire-night']) {
        await play(id);
        if (id !== 'fire-night') await page.locator('[data-tutorial-next]').click();
      }
      await page.getByRole('link', {name:english ? 'Lessons' : '课程目录'}).click();
      await page.locator('[data-tutorial-menu]').waitFor();
      assert.equal(await page.locator('.lesson-mark').count(), 3);
      assert.equal(await page.locator('[data-tutorial-lesson][aria-pressed=true]').getAttribute('data-tutorial-lesson'), 'fire-wind');
    }
    const dawn = page.locator('[data-tutorial-lesson="dawn-duel"]');
    await dawn.click();
    assert.equal(await dawn.locator('.lesson-mark').count(), 0);
    if (english) await checkEnglish('[data-tutorial-menu]');
    await shot('dawn-catalog', '.lesson-scene img');
    await page.locator('[data-tutorial-start]').click();
    await play('dawn-duel');
    assert.equal(await page.locator('[data-tutorial-next]').count(), 0);
    await page.getByRole('link', {name:english ? 'Lessons' : '课程目录'}).click();
    await dawn.locator('.lesson-mark').waitFor();
    assert.equal(await page.locator('.lesson-mark').count(), dawnOnly ? 1 : 4);
    assert.deepEqual(errors, []);
    console.log('PASS tutorial: ' + (dawnOnly ? 'standalone' : 'three fire chapters and') + ' Dawn duel, reload and completion');
  } catch (error) {
    await shot('failure').catch(() => {});
    console.error(errors, error, (await state())?.tutorial);
    process.exitCode = 1;
  } finally {
    await browser.close();
  }
})().catch(err => { console.error(err); process.exitCode = 1; });
