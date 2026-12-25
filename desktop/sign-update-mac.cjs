const fs = require('node:fs');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const {createHash, createPrivateKey, createPublicKey, generateKeyPairSync, sign} = require('node:crypto');
const {payload, verifiedUpdate} = require('./updates.cjs');

function keychain(operation, input) {
  const result = spawnSync('xcrun', ['swift', path.join(__dirname, 'mac-signing-keychain.swift'), operation], {
    input, maxBuffer: 1024 * 1024
  });
  if (result.error) throw result.error;
  if (operation === 'read' && result.status === 44) return null;
  if (result.status !== 0) throw new Error(result.stderr.toString().trim() || '无法访问 Mac 签名钥匙串');
  return result.stdout;
}

function matchingPublicKey(key, file) {
  const publicKey = createPublicKey(key).export({format:'pem',type:'spki'});
  if (fs.existsSync(file)) {
    const current = createPublicKey(fs.readFileSync(file)).export({format:'pem',type:'spki'});
    if (publicKey !== current) throw new Error('钥匙串密钥与仓库 Mac 公钥不匹配，请恢复原签名密钥');
  }
  return publicKey;
}

async function main() {
  if (process.platform !== 'darwin') throw new Error('Mac 更新清单需要在原签名 Mac 上签发');
  const args = process.argv.slice(2);
  const initializing = args.length === 1 && args[0] === 'init';
  if (!initializing && args.length !== 2) throw new Error('用法：node desktop/sign-update-mac.cjs init | <版本> <ZIP>');
  const publicFile = path.join(__dirname, 'update-mac-public.pem');
  let stored = keychain('read');
  let key;
  if (stored) {
    key = createPrivateKey({key:stored,format:'der',type:'pkcs8'});
    stored.fill(0);
  } else {
    if (!initializing || fs.existsSync(publicFile)) throw new Error('钥匙串中没有 Mac 更新私钥；请在原签名 Mac 上运行，勿覆盖已发布公钥');
    key = generateKeyPairSync('ed25519').privateKey;
    const encoded = key.export({format:'der',type:'pkcs8'});
    try { keychain('store', encoded); } finally { encoded.fill(0); }
  }
  const publicKey = matchingPublicKey(key, publicFile);
  if (initializing) {
    if (!fs.existsSync(publicFile)) fs.writeFileSync(publicFile, publicKey, {flag:'wx'});
    console.log('Mac 更新私钥已保存在本机钥匙串；仓库只保存 update-mac-public.pem。');
    return;
  }
  const [version, archive] = args;
  const digest = createHash('sha256');
  for await (const chunk of fs.createReadStream(archive)) digest.update(chunk);
  const data = payload('darwin-arm64', version, digest.digest('hex'));
  if (path.basename(archive) !== path.basename(data.url)) throw new Error('发布包文件名不匹配');
  const signature = sign(null, Buffer.from(JSON.stringify(data)), key).toString('base64');
  const raw = JSON.stringify({...data,signature}, null, 2);
  verifiedUpdate(raw, '0.0.0', 'darwin-arm64');
  process.stdout.write(raw + '\n');
}

main().catch(error=>{console.error(error.message);process.exitCode=1});
