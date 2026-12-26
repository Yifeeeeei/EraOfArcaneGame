const test = require('node:test');
const assert = require('node:assert/strict');
const {index, cellKey, describe} = require('./board-choices.js');

test('payment choices share a visible unit anchor and retain distinct server values', () => {
    const life = {instance_id:'pay/a',source_instance_id:'host',load_element:'',current_life:1};
    const load = {instance_id:'pay/b',source_instance_id:'host',load_element:'水'};
    const groups = index({candidates:[life,load,{...load,can_select:false}]},0,false);
    assert.deepEqual(groups.get('host'),[life,load]);
    assert.equal(describe(life,{life_payment:true}).danger,true);
    assert.equal(describe(load,{life_payment:true}).label,'−1 水负载');
});

test('board choices require unambiguous ownership and leave hidden zones alone', () => {
    const cell = {instance_id:'pos',zone:'unit_position',position:{col:0,row:1},side:'enemy'};
    const action = {candidates:[cell,{instance_id:'opaque',zone:'deck'}]};
    assert.equal(index(action,0,true).size,0);
    assert.deepEqual(index(action,0,false).get(cellKey(1,0,1)),[cell]);
    cell.target_owner = 3;
    assert.deepEqual(index(action,0,true).get(cellKey(3,0,1)),[cell]);
    assert.equal(index({...action,ui:{kind:'order'}},0,true).size,0);
});
