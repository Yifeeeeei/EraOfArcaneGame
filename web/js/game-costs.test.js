const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const html = fs.readFileSync(require.resolve('./game.js'), 'utf8');
const match = html.match(/\/\* ACTION_COST_PLAN_START \*\/([\s\S]*?)\/\* ACTION_COST_PLAN_END \*\//);
assert.ok(match, 'game.html should contain the action cost planner');
const browserScope = { window: {} };
vm.runInNewContext(match[1], browserScope);
const { planActionCost, targetCostKey, defenseSelection, entryDevourQuote } = browserScope.window.ArcaneActionCostPlan;

function plain(value) {
    return JSON.parse(JSON.stringify(value));
}

function card(instanceID, fields) {
    return { instance_id: instanceID, ...fields };
}

const discount = [{
    type: 'next_item_or_skill_cost_minus',
    element: '水',
    amount: 3,
    remaining_uses: 1,
}];

const hail = card('hail', {
    type: '技能',
    action_base_attack_cost: { 水: 2 },
    action_base_attack_boost_cost: { 水: 2 },
    effective_elements_cost: { 水: 2 },
});
const waterScroll = card('water-scroll', {
    type: '道具',
    is_consumable: true,
    action_base_play_cost: { 水: 2 },
    effective_elements_cost: {},
});
const iceScroll = card('ice-scroll', {
    type: '道具',
    is_consumable: true,
    action_base_play_cost: { 水: 4 },
    effective_elements_cost: { 水: 1 },
});

assert.deepEqual(plain(planActionCost([
    { kind: 'skill', purpose: 'attack', card: hail },
    { kind: 'card', card: waterScroll },
    { kind: 'card', card: iceScroll },
], discount)), { 水: 6 });

const defense = card('defense', {
    type: '技能',
    action_base_defense_cost: { 水: 1 },
    action_base_defense_boost_cost: { 水: 3 },
});
const skillMain = { kind: 'skill', id: defense.instance_id };
const scrollMain = { kind: 'scroll', id: waterScroll.instance_id };
assert.deepEqual(plain(defenseSelection(skillMain, ['water-scroll', 'ice-scroll'])), {
    skill_ids: ['defense'], scroll_ids: [], boost_ids: ['water-scroll', 'ice-scroll'],
});
assert.deepEqual(plain(defenseSelection(scrollMain, ['defense'])), {
    skill_ids: [], scroll_ids: ['water-scroll'], boost_ids: ['defense'],
});
assert.equal(defenseSelection(null, ['defense']), null);
assert.equal(defenseSelection({ kind: 'boost', id: 'defense' }, []), null);
assert.equal(defenseSelection(skillMain, ['defense']), null);
assert.equal(defenseSelection(scrollMain, ['water-scroll']), null);
assert.equal(defenseSelection(skillMain, ['water-scroll', 'water-scroll']), null);

const revive = {
    type: 'entry_devour', min_select: 1, max_select: 3,
    context: { devour_requirement: { 气: 3 }, entry_needs_position: true },
    candidates: [
        card('staff', { devour_contribution: { 气: 3 } }),
        card('mage', { devour_contribution: { 气: 1 }, entry_opens_position: true }),
        card('invalid', { devour_contribution: { 气: 4 }, can_select: false }),
    ],
};
assert.equal(entryDevourQuote({ type: 'discard' }, []), null);
assert.equal(entryDevourQuote(revive, ['staff']).missingPosition, true);
assert.equal(entryDevourQuote(revive, ['staff']).valid, false);
assert.equal(entryDevourQuote(revive, ['mage']).valid, false);
assert.equal(entryDevourQuote(revive, ['mage', 'mage', 'mage']).valid, false);
assert.equal(entryDevourQuote(revive, ['mage', 'invalid']).valid, false);
assert.equal(entryDevourQuote(revive, ['mage', 'staff', 'unknown']).valid, false);
assert.equal(entryDevourQuote(revive, ['mage', 'staff']).valid, true);
assert.deepEqual(plain(entryDevourQuote(revive, ['mage', 'staff']).total), { 气: 4 });
const count = { ...revive, context: {}, max_select: 1 };
assert.equal(entryDevourQuote(count, []).valid, false);
assert.equal(entryDevourQuote(count, ['mage']).valid, true);
assert.equal(entryDevourQuote(count, ['mage', 'staff']).valid, false);
const blood = {
    ...revive, context: { devour_requirement: { 血: 3 } },
    candidates: [
        card('wounded', { life: 7, devour_contribution: { 血: 1 } }),
        card('ally', { devour_contribution: { 血: 2 } }),
    ],
};
assert.equal(entryDevourQuote(blood, ['wounded']).valid, false);
assert.equal(entryDevourQuote(blood, ['wounded', 'ally']).valid, true);

assert.deepEqual(plain(planActionCost([
    { kind: 'card', card: waterScroll },
    { kind: 'skill', purpose: 'defense_boost', card: defense },
], discount)), { 水: 3 });
assert.deepEqual(plain(planActionCost([
    { kind: 'skill', purpose: 'defend', card: defense },
    { kind: 'card', card: waterScroll },
], discount)), { 水: 2 });

const mixedDefense = [
    { kind: 'card', card: waterScroll },
    { kind: 'skill', purpose: 'defense_boost', card: defense },
    { kind: 'card', card: iceScroll },
];
assert.deepEqual(plain(planActionCost(mixedDefense, discount, 'water-scroll')), {});
assert.deepEqual(plain(planActionCost(mixedDefense, discount, 'defense')), { 水: 3 });
assert.deepEqual(plain(planActionCost(mixedDefense, discount, 'ice-scroll')), { 水: 4 });
assert.deepEqual(plain(planActionCost(mixedDefense, discount, 'missing')), {});
assert.deepEqual(plain(planActionCost(mixedDefense, discount)), { 水: 7 });
const freeBoost = { ...defense, elements_expense: { 水: 3 }, action_base_defense_boost_cost: {} };
assert.deepEqual(plain(planActionCost([{ kind: 'skill', purpose: 'defense_boost', card: freeBoost }])), {});

const freeNextSkill = [{ type: 'next_skill_cost_zero', remaining_uses: 1 }];
assert.deepEqual(plain(planActionCost([
    { kind: 'skill', purpose: 'attack_boost', card: hail },
], freeNextSkill)), { 水: 2 });

const stormFury = card('storm-fury', {
    type: '技能',
    elements_expense: { 气: 2 },
    action_base_attack_cost: { 气: 1 },
});
assert.deepEqual(plain(planActionCost([
    { kind: 'skill', purpose: 'attack', card: stormFury },
], [])), { 气: 1 });

const feast = card('feast', { type: '技能', action_base_attack_cost: { 暗: 1 } });
const friendly = { target_type: 'unit', target_owner: 0, target_col: 1, target_row: 0 };
const enemy = { ...friendly, target_owner: 1 };
const wandCosts = { '0:1:0': { 暗: 0 } };
const feastUse = target => ({
    kind: 'skill', purpose: 'attack', card: feast, baseCost: wandCosts[targetCostKey(target)],
});
assert.deepEqual(plain(planActionCost([feastUse(friendly)], [])), {});
assert.deepEqual(plain(planActionCost([feastUse(enemy)], [])), { 暗: 1 });
assert.deepEqual(plain(planActionCost([feastUse({ target_type: 'none' })], [])), { 暗: 1 });

const nextSkillDiscount = [{ type: 'next_skill_use_cost_minus', element: '水', amount: 1, remaining_uses: 1 }];
assert.deepEqual(plain(planActionCost([
    feastUse(friendly),
    { kind: 'skill', purpose: 'attack_boost', card: hail },
], nextSkillDiscount)), { 水: 2 });

const fireScroll = card('fire', { category:'火', is_consumable:true, action_base_play_cost:{ 火:4, 地:1 } });
const flexible = [{ type:'next_fire_card_play_cost_minus', remaining_uses:1, amount:2 }];
const cast = [{ kind:'card', card:fireScroll }, { kind:'skill', purpose:'attack_boost', card:hail }];
assert.deepEqual(plain(planActionCost(cast, flexible)), [{ 火:2, 地:1, 水:2 }, { 火:3, 水:2 }]);
assert.deepEqual(plain(planActionCost(cast, [{...flexible[0], element:'火'}])), { 火:2, 地:1, 水:2 });
assert.deepEqual(plain(planActionCost(cast, flexible, 'hail')), { 水:2 });
assert.deepEqual(fireScroll.action_base_play_cost, { 火:4, 地:1 });
const beam = {kind:'skill', purpose:'attack', card:card('beam', {action_base_attack_cost:{光:2, 火:1}}), lightMarkers:1};
assert.deepEqual(plain(planActionCost([beam, {kind:'card', card:waterScroll}])), [{ 火:1, 水:2 }, { 光:1, 水:2 }]);
assert.deepEqual(plain(planActionCost([{...beam, lightMarkers:2}, {kind:'card', card:waterScroll}])), { 水:2 });

const options = card('mixed', { action_base_defense_cost_options:[{ 水:1, 地:1 }, { 地:2 }] });
const mixed = [{ kind:'skill', card:options, purpose:'defend' }, { kind:'card', card:waterScroll }];
assert.deepEqual(plain(planActionCost(mixed)), [{ 水:3, 地:1 }, { 水:2, 地:2 }]);
assert.deepEqual(plain(planActionCost(mixed, nextSkillDiscount)), { 水:2, 地:1 });
assert.deepEqual(plain(planActionCost(mixed, freeNextSkill)), { 水:2 });
const strict = [{kind:'skill', card:{...feast, strict_cost:'earth_arcane'}, purpose:'attack',
    baseCost:[{地:1, 无:1}, {地:2}]}, {kind:'card', card:waterScroll}];
assert.deepEqual(plain(planActionCost(strict)), [
    {地:1, 无:1, 水:2, required:{地:1, 无:1}},
    {地:2, 无:0, 水:2, required:{地:2, 无:0}},
]);

const payments = require('./payment-choice.js');
const sanction = card('sanction', {strict_cost:'single_element', elements_expense:{无:4}});
const learn = browserScope.window.ArcaneActionCostPlan.constrain({无:9}, sanction);
const solve = (elements, cost, dedicated = 0) => {
    const quote = payments.context(elements, (available, fee) => payments.allocate(available, fee).payment, dedicated);
    return payments.analyze(quote.available, cost, quote.solve);
};
assert.equal(solve({火:5, 水:4}, learn).kind, 'unavailable');
assert.equal(solve({火:9, 水:9}, learn).kind, 'choice');
assert.deepEqual(solve({无:5}, learn, 4).payment, {无:9});
const pair = planActionCost([
    {kind:'skill', card:sanction, purpose:'attack'},
    {kind:'skill', card:{...sanction, instance_id:'second'}, purpose:'attack_boost'},
]);
assert.equal(solve({火:5, 水:3}, pair).kind, 'unavailable');
assert.deepEqual(solve({火:4, 水:4}, pair).payment, {火:4, 水:4});
assert.equal(payments.paymentOptions(pair).filter(o => o.火 === 4 && o.水 === 4).length, 1);
for (const purpose of ['attack', 'attack_boost', 'defend', 'defense_boost']) {
    const use = {kind:'skill', card:sanction, purpose};
    const fire = {kind:'skill', card:card('fireball', {elements_expense:{火:1}}), purpose:'attack'};
    const cost = planActionCost(purpose.endsWith('boost') ? [fire, use] : [use, fire]);
    assert.deepEqual(plain(cost), {火:1, 无:4, sameElement:[4]});
    assert.equal(solve({火:3, 水:2}, cost).kind, 'unavailable');
    assert.equal(solve({火:4, 水:1}, cost).kind, 'unavailable');
    assert.equal(solve({火:4}, cost, 1).kind, 'unavailable');
    assert.deepEqual(solve({火:4, 水:4}, cost, 1).payment, {火:1, 水:4});
    assert.deepEqual(solve({火:1, 水:4}, cost).payment, {火:1, 水:4});
    assert.deepEqual(solve({火:1}, cost, 4).payment, {火:1, 无:4});
    assert.deepEqual(solve({火:1, 无:1}, cost, 3).payment, {火:1, 无:4});
    assert.equal(solve({火:5, 水:4}, cost).kind, 'choice');
    const reduced = planActionCost([use,fire], [{type:'next_skill_use_cost_minus',amount:2,remaining_uses:1}]);
    assert.deepEqual(solve({火:1, 水:2}, reduced).payment, {火:1, 水:2});
}
assert.deepEqual(plain(planActionCost([{kind:'skill', card:sanction, purpose:'attack'}],freeNextSkill)), {});
console.log('game-costs tests passed');
