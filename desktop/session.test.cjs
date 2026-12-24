const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const Account = require('./session.cjs');
const {verified} = require('./endpoint.cjs');

test('tampered and insecure endpoints fail verification', () => {
  const raw = fs.readFileSync(path.join(__dirname,'server.json'));
  const origin = verified(raw);
  assert.throws(() => verified(JSON.stringify({...origin,url:'https://example.com'})));
  assert.throws(() => verified(JSON.stringify({...origin,url:'http://example.com'})));
  assert.throws(() => verified(JSON.stringify({...origin,version:origin.version+1})));
});

test('device login survives restart and logout revokes the device', {skip:!process.env.ARCANE_TEST_ORIGIN}, async t=>{
  const dir = fs.mkdtempSync(path.join(os.tmpdir(),'arcane-test-'));
  t.after(()=>fs.rmSync(dir,{recursive:true,force:true}));
  const origin = process.env.ARCANE_TEST_ORIGIN;
  const storage = {encryptStringAsync:s=>Buffer.from(s),decryptStringAsync:b=>({result:b.toString()})};
  const first = new Account(origin,dir,storage);
  const user = 'smoke_' + require('node:crypto').randomBytes(6).toString('hex');
  const password = require('node:crypto').randomBytes(20).toString('hex');
  const response = await first.login('/api/account/register',JSON.stringify({username:user,password}));
  assert.equal(response.status,200);
  assert.deepEqual(await response.json(),{username:user,guest:false});
  assert(!fs.readFileSync(first.file,'utf8').includes(password));
  const lastCookie = first.current.cookie;
  const saved = fs.readFileSync(first.file);
  const second = new Account(origin,dir,storage);
  await second.restore();
  assert.equal(second.current.username,user);
  assert.notEqual(second.current.cookie,lastCookie);
  const me = await second.api({method:'GET',headers:new Headers()},new URL(origin+'/api/account/me'));
  assert.equal((await me.json()).username,user);
  assert.equal((await second.logout()).status,200);
  assert.equal(fs.existsSync(first.file),false);
  fs.writeFileSync(first.file,saved);
  await first.restore();
  assert.equal(first.current,null);
});
