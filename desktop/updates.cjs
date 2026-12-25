const fs = require('node:fs');
const path = require('node:path');
const {createHash, verify} = require('node:crypto');
const {Readable, Transform} = require('node:stream');
const {pipeline} = require('node:stream/promises');

const files = {
  'win32-x64': 'EraOfArcane-Windows-x64.zip',
  'darwin-arm64': 'EraOfArcane-macOS-arm64.zip'
};
const platform = process.platform + '-' + process.arch;
const source = 'https://raw.githubusercontent.com/Yifeeeeei/EraOfArcaneEndpoints/main/';
function updatePublicKey(target) {
  const file = target === 'darwin-arm64' ? 'update-mac-public.pem' : 'endpoint-public.pem';
  return fs.readFileSync(path.join(__dirname, file));
}

function parts(version) {
  if (typeof version !== 'string' || !/^(0|[1-9]\d{0,8})\.(0|[1-9]\d{0,8})\.(0|[1-9]\d{0,8})$/.test(version))
    throw new Error('版本号无效');
  return version.split('.').map(Number);
}

function payload(target, version, sha256) {
  parts(version);
  if (!Object.hasOwn(files, target) || typeof sha256 !== 'string' || !/^[a-f0-9]{64}$/.test(sha256)) throw new Error('更新包信息无效');
  const url = 'https://github.com/Yifeeeeei/EraOfArcaneGame/releases/download/desktop-v' + version + '/' + files[target];
  return {type:'desktop-update-v1', platform:target, version, url, sha256};
}

function verifiedUpdate(raw, current, target = platform, key = updatePublicKey(target)) {
  const release = JSON.parse(raw);
  const data = payload(target, release.version, release.sha256);
  if (release.type !== data.type || release.platform !== target || release.url !== data.url ||
      !verify(null, Buffer.from(JSON.stringify(data)), key, Buffer.from(release.signature,'base64')))
    throw new Error('更新签名无效');
  const old = parts(current);
  const next = parts(data.version);
  const changed = next.findIndex((n,i)=>n !== old[i]);
  return changed >= 0 && next[changed] > old[changed] ? data : null;
}

async function check(current) {
  if (!Object.hasOwn(files, platform)) return null;
  const response = await fetch(source + 'desktop-' + platform + '.json', {
    redirect:'error', signal:AbortSignal.timeout(8000), cache:'no-store'
  });
  if (response.status === 404) return null;
  if (!response.ok) throw new Error('无法读取更新信息');
  return verifiedUpdate(await response.text(), current);
}

async function download(release, dir) {
  await fs.promises.mkdir(dir,{recursive:true});
  const file = path.join(dir, 'desktop-v' + release.version + '.zip');
  const hash = createHash('sha256');
  if (fs.existsSync(file)) {
    for await (const chunk of fs.createReadStream(file)) hash.update(chunk);
    if (hash.digest('hex') === release.sha256) return file;
    await fs.promises.unlink(file);
  }
  const response = await fetch(release.url, {signal:AbortSignal.timeout(15*60*1000)});
  if (!response.ok || !response.body) throw new Error('下载更新失败');
  const digest = createHash('sha256');
  let size = 0;
  const checkBytes = new Transform({transform(chunk, encoding, done) {
    size += chunk.length;
    if (size > 512*1024*1024) return done(new Error('更新包过大'));
    digest.update(chunk);
    done(null,chunk);
  }});
  const temp = file + '.part';
  try {
    await pipeline(Readable.fromWeb(response.body),checkBytes,fs.createWriteStream(temp));
    if (digest.digest('hex') !== release.sha256) throw new Error('更新包校验失败');
    await fs.promises.rename(temp,file);
    return file;
  } finally {
    await fs.promises.rm(temp,{force:true});
  }
}

module.exports = {payload, verifiedUpdate, check, download};
