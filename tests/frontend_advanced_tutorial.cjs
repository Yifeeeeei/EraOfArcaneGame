/* Exercise the lobby, all three advanced duels and lesson transitions through
 * visible controls. Use the same ARCANE_URL / ARCANE_CHROME as frontend_tutorial.cjs. */
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { chromium } = require('playwright');

const base = process.env.ARCANE_URL || 'http://localhost:9090';
const mobile = process.env.ARCANE_TUTORIAL_MOBILE === '1';
const out = path.resolve('agent-data/frontend-tutorial');
fs.mkdirSync(out, { recursive: true });

(async () => {
  const browser = await chromium.launch({ headless: true, executablePath: process.env.ARCANE_CHROME || undefined });
  const page = await browser.newPage({ viewport: mobile ? { width: 390, height: 844 } : { width: 1920, height: 1080 },
    isMobile: mobile, hasTouch: mobile, ignoreHTTPSErrors: true });
  page.setDefaultTimeout(12000);
  const errors = [];
  page.on('pageerror', err => errors.push(err.message));
  page.on('websocket', socket => socket.on('framereceived', ({payload}) => {
    let m;
    try { m = JSON.parse(payload); } catch { return; }
    if (m.type === 'error' || (m.type === 'action_result' && !m.ok)) errors.push(m.message || m.type);
  }));
  const state = () => page.evaluate(() => window.__arcaneDebug?.gameState.value);
  const shot = name => page.screenshot({path: path.join(out, (mobile ? 'advanced-mobile-' : 'advanced-') + name + '.png')});
  const byID = id => `[data-instance-id="${id}"]`;
  const waitLesson = (id, index) => page.waitForFunction(([id, index]) => {
    const lesson = window.__arcaneDebug?.gameState.value?.tutorial;
    return lesson?.lesson_id === id && lesson.index === index;
  }, [id, index]);
  async function playCard(id, scope = '.my-board') {
    await page.locator(scope + ' ' + byID(id)).first().click();
    if (await page.locator('[data-placing-equipment]').count()) await page.locator('[data-placing-equipment]').click();
    if (await page.locator('.sorcery-confirm').count()) await page.locator('.slot:has(.sorcery-confirm)').click();
  }
  async function submitIfNeeded(index) {
    // These decks spend a single element. Actions either submit immediately or
    // pause at the review panel (including the hero's once-per-game ability).
    await page.waitForFunction(i => window.__arcaneDebug.gameState.value.tutorial.index !== i ||
      document.querySelector('.action-review .workspace-footer .btn-success:not(:disabled)'), index);
    const submit = page.getByRole('button', {name: '确认行动', exact: true});
    if (await submit.isVisible()) await submit.click();
  }
  async function answer(c) {
    const correct = c.question.correct;
    const wrong = correct === 0 ? 1 : 0;
    const option = i => page.locator(`[data-tutorial-answer="${i}"]`);
    await option(wrong).click();
    assert.equal(await option(wrong).getAttribute('aria-pressed'), 'true');
    assert.equal((await state()).tutorial.index, c.index, 'wrong answer advanced the lesson');
    assert(await page.locator('[data-tutorial-continue]').isDisabled());
    await option(correct).click();
    await page.locator('[data-tutorial-continue]:enabled').waitFor();
    assert.equal(await page.locator('.tutorial-question [role=status]').innerText(), c.question.explanation);
    await shot(c.lesson_id + '-question');
  }
  async function defend(d) {
    const choose = page.locator('.tutorial-defense-choice');
    const advance = page.locator('.defense-step-actions .step-advance');
    assert.equal(d.skill_ids.length, 1);
    assert.equal(d.boost_ids.length, 1);
    assert.equal(d.overexert_ids.length, 3);
    await choose.click();
    await choose.click();
    assert.match(await page.locator('[data-defense-summary="main"]').innerText(), /烈焰反噬/);
    assert.match(await page.locator('[data-defense-summary="boost"]').innerText(), /烈焰护体/);
    await advance.click();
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
        if (c.question) await answer(c);
        return page.locator('[data-tutorial-continue]').click();
      case 'consume': return playCard(d.instance_id);
      case 'summon':
        await playCard(d.instance_id, '.hand-cards');
        await page.locator(`.my-board .unit-cell[data-col="${d.col}"][data-row="${d.row}"]`).click();
        break;
      case 'equip':
        await playCard(d.instance_id, '.hand-cards');
        break;
      case 'learn_skill': {
        const skill = page.locator('.sp-card' + byID(d.instance_id));
        await skill.click();
        assert.equal(await skill.locator('.card-confirm').innerText(), '学习');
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
        await page.locator(`.opponent-board .unit-cell[data-col="${d.target_col}"][data-row="${d.target_row}"]`).click();
        break;
      case 'defend': return defend(d);
      case 'no_defend': return page.locator('[data-defense-action="no_defend"]').click();
      case 'end_turn': return page.locator('.btn-end-turn').click();
      case 'use_ability':
        assert.equal(d.ability_type, 'ultimate');
        await page.locator('.action-btn.ultimate').click();
        break;
      case 'resolve_action':
        await page.locator('.pending-action-panel ' + byID(d.selected[0])).click();
        await page.locator('.pending-action-panel').getByRole('button', {name: /确认/}).last().click();
        break;
      default: throw Error('Unexpected action ' + action);
    }
    await submitIfNeeded(c.index);
  }
  async function play(id) {
    await waitLesson(id, 0);
    const seen = new Set();
    let questions = 0;
    for (;;) {
      const s = await state(), c = s.tutorial;
      assert.equal(c.lesson_id, id);
      assert(!c.failure, c.failure);
      if (c.completed) {
        assert.equal(s.phase, 'game_over');
        assert.equal(s.winner, 0);
        assert.equal(s.opponent.hero.current_life, 0);
        assert.equal(questions, 1);
        if (id === 'power-v1') assert(seen.has('boost') && seen.has('defend'));
        if (id === 'lines-v1') assert(seen.has('splash'));
        if (id === 'timing-v1') assert(seen.has('use_ability') && seen.has('resolve_action'));
        assert(await page.evaluate(id => ArcaneTutorial.completed(id), id));
        break;
      }
      if (!c.waiting) {
        if (c.question) {
          questions++;
          await page.reload();
          await waitLesson(id, c.index);
          assert.deepEqual((await state()).tutorial.question, c.question, 'reload lost the question');
        }
        seen.add(c.allowed.action);
        if (c.allowed.action === 'cast_spell' && c.allowed.data.boost_ids?.length) seen.add('boost');
        if (c.allowed.action === 'cast_spell' && c.allowed.data.target_row === 0) seen.add('splash');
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
    await page.locator('[data-tutorial-lesson="power-v1"]').click();
    await shot('catalog');
    await page.locator('[data-tutorial-start]').click();
    for (const id of ['power-v1', 'lines-v1', 'timing-v1']) {
      await play(id);
      if (id !== 'timing-v1') await page.locator('[data-tutorial-next]').click();
    }
    await page.getByRole('link', {name:'课程目录'}).click();
    await page.locator('[data-tutorial-menu]').waitFor();
    assert.equal(await page.locator('.lesson-mark').count(), 3);
    assert.equal(await page.locator('[data-tutorial-lesson][aria-pressed=true]').getAttribute('data-tutorial-lesson'), 'first-duel-v1');
    assert.deepEqual(errors, []);
    console.log('PASS advanced tutorial: mode order, three victories, question retries, reloads and lesson transitions');
  } catch (error) {
    await shot('failure').catch(() => {});
    console.error(errors, error);
    process.exitCode = 1;
  } finally {
    await browser.close();
  }
})().catch(err => { console.error(err); process.exitCode = 1; });
