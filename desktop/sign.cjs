const {createPrivateKey, sign, verify} = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const [url, version] = process.argv.slice(2);
if (new URL(url).origin !== url || !url.startsWith('https://') || !Number.isSafeInteger(+version) || +version < 1) {
  throw new Error('Expected an HTTPS origin and a positive integer version');
}
const key = createPrivateKey({key: Buffer.from(fs.readFileSync(0, 'utf8').trim(), 'base64'), format:'der', type:'pkcs8'});
const data = {version:+version, url};
const content = Buffer.from(JSON.stringify(data));
const signature = sign(null, content, key);
if (!verify(null, content, fs.readFileSync(path.join(__dirname,'endpoint-public.pem')), signature)) {
  throw new Error('Signing key mismatch');
}
process.stdout.write(JSON.stringify({...data, signature:signature.toString('base64')},null,2)+'\n');
