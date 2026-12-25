const fs = require('node:fs');
const path = require('node:path');
const {createHash, createPrivateKey, sign} = require('node:crypto');
const {payload, verifiedUpdate} = require('./updates.cjs');

const [target,version,archive] = process.argv.slice(2);
const digest = createHash('sha256').update(fs.readFileSync(archive)).digest('hex');
const data = payload(target,version,digest);
if (path.basename(archive) !== path.basename(data.url)) throw new Error('发布包文件名不匹配');
const key = createPrivateKey({key:Buffer.from(fs.readFileSync(0,'utf8').trim(),'base64'),format:'der',type:'pkcs8'});
const signature = sign(null,Buffer.from(JSON.stringify(data)),key).toString('base64');
const raw = JSON.stringify({...data,signature},null,2);
verifiedUpdate(raw,'0.0.0',target);
process.stdout.write(raw+'\n');
