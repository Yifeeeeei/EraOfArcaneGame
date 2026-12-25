const {test} = require('node:test');
const assert = require('node:assert/strict');
const {generateKeyPairSync,sign,createHash} = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const {payload,verifiedUpdate,download} = require('./updates.cjs');

test('only newer, signed releases for the current platform are accepted',()=>{
  const {publicKey,privateKey} = generateKeyPairSync('ed25519');
  const target = 'darwin-arm64';
  const data = payload(target,'1.0.10','a'.repeat(64));
  const signature = sign(null,Buffer.from(JSON.stringify(data)),privateKey).toString('base64');
  const signed = {...data,signature};
  const read = (current,changes={},platform=target)=>verifiedUpdate(JSON.stringify({...signed,...changes}),current,platform,publicKey);
  assert.deepEqual(read('1.0.9'),data);
  assert.equal(read('1.0.10'),null);
  assert.equal(read('1.1.0'),null);
  assert.throws(()=>read('1.0.9',{},'win32-x64'));
  for (const changes of [{sha256:'b'.repeat(64)},{version:'1.0.11'},{url:'https://example.com'},{signature:''}])
    assert.throws(()=>read('1.0.9',changes));
});

test('an incomplete or corrupt ZIP never becomes installable',async t=>{
  const dir = fs.mkdtempSync(path.join(os.tmpdir(),'arcane-update-test-'));
  t.after(()=>fs.rmSync(dir,{recursive:true,force:true}));
  const data = 'test archive';
  const release = payload('win32-x64','1.0.4',createHash('sha256').update(data).digest('hex'));
  const fetch = t.mock.method(globalThis,'fetch',async()=>new Response('wrong'));
  await assert.rejects(download(release,dir),/校验失败/);
  assert.deepEqual(fs.readdirSync(dir),[]);
  fetch.mock.mockImplementation(async()=>new Response(data));
  const file = await download(release,dir);
  assert.equal(fs.readFileSync(file,'utf8'),data);
  assert.equal(await download(release,dir),file);
  assert.equal(fetch.mock.callCount(),2);
});
