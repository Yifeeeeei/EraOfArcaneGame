const assert = require('node:assert/strict');
const test = require('node:test');
const { permits, permitsTarget, defenseHint, component } = require('./tutorial.js');
test('reading acknowledgements are possible while all game writes stay locked', () => {
  const course = { reading: true, allowed: { action: 'tutorial_continue' } };
  assert(permits(course, 'tutorial_continue'));
  assert(!permits(course, 'end_turn'));
  assert(!permits({ ...course, waiting: true }, 'tutorial_continue'));
});
test('only the opening reading plays the story, even when reloading a later page', () => {
  for (const lesson_id of ['fire-wind', 'fire-union', 'fire-night']) {
    const course = { lesson_id, reading:true, index:0 };
    const lines = component.computed.lines.call({course});
    const line = () => component.computed.line.call({course, lines, page:0});
    assert.ok(line());
    course.index++;
    assert.equal(line(), null);
  }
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
  const dawn = { ...course, lesson_id:'dawn-duel', instruction:'月之辉主防，跳过强化，透支独角天马。' };
  assert.equal(defenseHint(dawn,0).instruction,dawn.instruction);
  assert.match(defenseHint(dawn,1,['shield']).instruction,/跳过强化/);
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

test('guided defense updates the lesson with each selection and the final payment', () => {
  const defense_cues = ['主防','跳过强化','透支'].map(title => ({ title, text:title + '说明', instruction:title + '操作' }));
  const course = { defense_cues, instruction:'初始指令', allowed:{action:'defend', data:{skill_ids:['spell'], overexert_ids:['unit']}} };
  for (const step of [0,1,2]) {
    const defense = defenseHint(course, step, step ? ['spell'] : []);
    assert.equal(defense.cue.title, defense_cues[step].title);
    assert.equal(component.computed.promptText.call({course, defense}), defense_cues[step].text);
    assert.equal(defense.instruction, defense_cues[step].instruction);
  }
  const final = defenseHint(course, 2, ['spell'], ['unit'], [], () => '面具');
  assert.match(final.cue.text, /面具已选中/);
  assert.match(final.instruction, /确认防御/);
  const night = { ...course, lesson_id:'fire-night', defense_cues:undefined };
  assert.equal(defenseHint(night, 0).instruction, night.instruction);
  assert.match(defenseHint(night, 1, ['spell']).instruction, /跳过强化/);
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
    assert.deepEqual(lessons.map(l => completed(l.id)), [false,false,false,false]);
    finish('fire-night');
    finish('invalid');
    assert.equal(store.size, 2);
    assert.deepEqual(lessons.map(l => completed(l.id)), [false,false,true,false]);
    finish('dawn-duel');
    assert.deepEqual(lessons.filter(l => l.practice).map(l => l.id), ['dawn-duel']);
    assert.deepEqual(lessons.map(l => completed(l.id)), [false,false,true,true]);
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

test('grouped consumption accepts remaining sources in any order and excludes other units', () => {
  const course = {allowed:{action:'consume', data:{instance_id:'hero'}}, consume_ids:['hero','angel']};
  assert(permits(course,'consume','angel'));
  assert(permits(course,'consume','hero'));
  assert(!permits(course,'consume','horse'));
  assert(!permits(course,'summon','angel'));
  assert(!permits({...course,waiting:true},'consume','hero'));
  assert(!permits({...course,consume_ids:['angel']},'consume','hero'));
});

test('only the expected side and square are available for a guided spell', () => {
  const cast = data => ({allowed:{action:'cast_spell',data}});
  const shelter = cast({target_type:'unit',target_owner:0,target_col:1,target_row:0});
  assert(permitsTarget(shelter,0,1,0));
  assert(!permitsTarget(shelter,1,1,0));
  assert(!permitsTarget(shelter,0,1,1));
  assert(!permitsTarget(cast({target_type:'none'}),0,1,0));
  assert(permitsTarget(cast({target_type:'unit',target_owner:1,target_col:1,target_row:1}),1,1,1));
  assert(permitsTarget(null,1,1,1));
});
