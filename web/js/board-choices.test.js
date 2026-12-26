const test = require('node:test');
const assert = require('node:assert/strict');
const {index, cellKey, describe, squareCorner, spellLineup} = require('./board-choices.js');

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

test('square area choices keep the server value and use the opposite corner of each legal square', () => {
    const center = {col:1,row:1};
    const candidates = [{col:0,row:0},{col:1,row:0},{col:0,row:1},{col:1,row:1}].map((area_origin,i) =>
        ({area_origin,instance_id:'opaque/'+i,target_owner:0}));
    const groups = index({context:{center}, candidates},1,false);
    assert.equal(groups.size,4);
    for (const c of candidates) {
        const {col,row}=c.area_origin;
        assert.deepEqual(groups.get(cellKey(0,col*2,row*2)),[c]);
    }
    assert.deepEqual(squareCorner({col:1,row:1},{col:2,row:1}),{col:1,row:2});
    assert.equal(squareCorner({col:0,row:0},{col:2,row:2}),null);
    assert.equal(squareCorner({col:-1,row:0}),null);
});

test('spell lineup shows declaration values by instance and excludes hidden cards', () => {
    const skill = {instance_id:'main',number:'spell',power:3};
    const other = {...skill,instance_id:'boost'};
    const result = spellLineup({skill,boost_skills:[other,{hidden:true},{is_hidden:true}],
        power_sources:[{instance_id:'boost',power:0},{instance_id:'main',power:7}]});
    assert.deepEqual(result,[{card:skill,main:true,power:7},{card:other,main:false,power:0}]);
    assert.deepEqual(spellLineup(null),[]);
});
