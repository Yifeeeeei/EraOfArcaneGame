const { test } = require('node:test');
const assert = require('node:assert/strict');
const actions = require('./board-actions.js');
const { activeStatus, abilityLabel } = require('./battle-presentation.js');
const ready = {
    ready:true, myTurn:true, activeStatus, canPayCost:()=>true,
    can:{per_turn:()=>true,ultimate:()=>true,consume:()=>true},
};
const view = {
    elements:['火','水','光'], icon:k=>k, element:k=>k,
    show:true, reason:()=>'', aura:()=>false, abilityLabel,
};

test('horizontal units keep non-tap abilities, used or blocked commands stay visible', () => {
    const card = {name:'测试',has_per_turn:true,has_ultimate:true,is_horizontal:true,ultimate_requires_tap:true};
    assert.equal(actions.unavailable(card,'per_turn',ready),'');
    assert.equal(actions.unavailable(card,'ultimate',ready),'已横置');
    card.used_this_turn = 1;
    card.ultimate_blocked = '没有合适的目标';
    const v = actions.controls(card,'unit',{...view,reason:(c,k)=>actions.unavailable(c,k,ready)});
    assert.deepEqual(v.actions.map(a=>a.reason),['本回合次数已用完','没有合适的目标']);
    assert.equal(actions.unavailable(card,'per_turn',{...ready,myTurn:false}),'等待你的回合');
});

test('spectators see effective load only, not actions or face-down cards', () => {
    const unit = {name:'测试',elements_gain:{火:0,水:2,光:1},has_per_turn:true,current_attack:1};
    const passive = actions.controls(unit,'unit',{...view,show:false});
    assert.equal(passive.tap,false);
    assert.deepEqual(passive.load.map(i=>i.value),[2,1]);
    assert.deepEqual(passive.actions,[]);
    for (const key of ['hidden','is_hidden','is_set_counter']) {
        assert.equal(actions.controls({...unit,[key]:true},'equipment',view),null);
    }
    assert.equal(actions.controls({name:'仅防御',can_attack:false},'skill',view),null);
});

test('cast action remains visible for temporarily restricted skills and copies without targets', () => {
    for (const props of [{supports_attack:true,unavailable_reason:'缺少支援'}, {copies_spell:true}]) {
        const card = {name:'测试',can_attack:false,...props};
        const v = actions.controls(card,'skill',{...view,reason:(c,k)=>actions.unavailable(c,k,ready)});
        assert.equal(v.actions[0].key,'cast');
        assert.equal(v.actions[0].reason,props.unavailable_reason || '没有可复制的进攻法术');
    }
});
