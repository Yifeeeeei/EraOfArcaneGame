const fs = require('node:fs');
const path = require('node:path');
const {verify} = require('node:crypto');

const publicKey = fs.readFileSync(path.join(__dirname, 'endpoint-public.pem'));
const source = 'https://raw.githubusercontent.com/Yifeeeeei/EraOfArcaneEndpoints/main/server.json';

function verified(raw) {
  const {url, version, signature} = JSON.parse(raw);
  if (!Number.isSafeInteger(version) || version < 1 || new URL(url).origin !== url || !url.startsWith('https://')) {
    throw new Error('Invalid endpoint');
  }
  if (!verify(null, Buffer.from(JSON.stringify({version, url})), publicKey, Buffer.from(signature, 'base64'))) {
    throw new Error('Invalid endpoint signature');
  }
  return {url, version};
}

async function endpoint(dir) {
  const cache = path.join(dir, 'server.json');
  let current = verified(fs.readFileSync(path.join(__dirname, 'server.json')));
  try {
    const prior = verified(fs.readFileSync(cache));
    if (prior.version > current.version) current = prior;
  } catch {}
  try {
    const response = await fetch(source, {redirect:'error', signal:AbortSignal.timeout(3500)});
    if (!response.ok) return current.url;
    const raw = await response.text();
    const next = verified(raw);
    if (next.version > current.version) {
      fs.writeFileSync(cache + '.tmp', raw);
      fs.renameSync(cache + '.tmp', cache);
      current = next;
    }
  } catch {}
  return current.url;
}
module.exports = {verified, endpoint};
