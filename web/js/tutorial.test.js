const assert = require('node:assert/strict');
const test = require('node:test');
const { permits, defenseHint } = require('./tutorial.js');
test('reading acknowledgements are possible while all game writes stay locked', () => {
  const course = { reading: true, allowed: { action: 'tutorial_continue' } };
  assert(permits(course, 'tutorial_continue'));
  assert(!permits(course, 'end_turn'));
  assert(!permits({ ...course, waiting: true }, 'tutorial_continue'));
});
test('defense may select only the authored spell and tap source', () => {
  const course = { allowed: { action: 'defend', data: { skill_ids: ['shield'], overexert_ids: ['mask'] } } };
  assert(permits(course, 'defend', 'shield'));
  assert(permits(course, 'defend', 'mask'));
  assert(!permits(course, 'defend', 'hero'));
  assert(!permits(course, 'no_defend'));
  assert(permits(null, 'cast_spell', 'anything'));
});
test('defense guidance follows the selected card, skip, tap and final payment', () => {
  const course = { allowed: { action: 'defend', data: { skill_ids: ['shield'], overexert_ids: ['mask'] } } };
  assert.equal(defenseHint(course, 0).cardId, 'shield');
  assert.match(defenseHint(course, 1, ['shield']).instruction, /跳过强化/);
  assert.equal(defenseHint(course, 2, ['shield']).cardId, 'mask');
  assert.equal(defenseHint(course, 2, ['shield']).canReview, false);
  const selected = defenseHint(course, 2, ['shield'], ['mask']);
  assert.equal(selected.canReview, true);
  assert.equal(selected.cardId, undefined);
  assert.match(selected.instruction, /确认防御/);
  assert.equal(selected.selector, '[data-defense-action="submit"]');
  assert.equal(defenseHint({ ...course, reading: true }, 0), null);
  assert.equal(defenseHint(null, 0), null);
});

test('reserve the main, boost, and all three distinct tap sources before review', () => {
  const course = { allowed: { action: 'defend', data: {
    skill_ids: ['retort'], boost_ids: ['shield'], overexert_ids: ['left','right','mask'],
  } } };
  const hint = (step, taps, boosts) => defenseHint(course, step, ['retort'], taps, boosts, id => id);
  assert.equal(hint(1, [], []).cardId, 'shield');
  assert.equal(hint(1, [], []).canAdvance, false);
  assert.equal(hint(1, [], ['shield']).canAdvance, true);
  assert.equal(hint(2, ['right'], ['shield']).cardId, 'left');
  assert.equal(hint(2, ['right','left'], ['shield']).canReview, false);
  assert.equal(hint(2, ['right','left','mask'], []).canReview, false);
  assert.equal(hint(2, ['mask','left','right'], ['shield']).canReview, true);
  assert(!permits(course, 'defend', 'wrong'));
});

test('progress is per lesson, preserves the original key, and tolerates blocked storage', () => {
  const { lessons, completed, finish } = require('./tutorial.js');
  const original = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  const store = new Map([['eraofarcane.tutorial.first-duel-v1','complete']]);
  try {
    Object.defineProperty(globalThis, 'localStorage', { configurable:true, value:{
      getItem: id => store.get(id), setItem: (id, value) => store.set(id, value),
    } });
    assert.deepEqual(lessons.map(l => completed(l.id)), [false,false,false]);
    finish('fire-night');
    finish('invalid');
    assert.equal(store.size, 2);
    assert.deepEqual(lessons.map(l => completed(l.id)), [false,false,true]);
    Object.defineProperty(globalThis, 'localStorage', { configurable:true, get() {throw Error('blocked');} });
    assert.doesNotThrow(() => finish('fire-union'));
    assert.equal(completed('fire-union'),false);
  } finally {
    if (original) Object.defineProperty(globalThis, 'localStorage', original);
    else delete globalThis.localStorage;
  }
});

test('only the taught actions accept alternative cards', () => {
  const step = {allowed:{action:'summon',data:{instance_id:'left'}}, summon_ids:['left','right'],
    alternative:{action:'learn_skill',data:{instance_id:'bolt'}}};
  assert(permits(step,'summon','right'));
  assert(permits(step,'learn_skill','bolt'));
  assert(!permits(step,'learn_skill','right'));
  assert(!permits(step,'summon','bolt'));
  assert(!permits(step,'end_turn'));
});
