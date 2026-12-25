const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const {execFileSync} = require('node:child_process');
const mac = process.argv.includes('--mac');
if (mac && process.platform !== 'darwin') {
  throw new Error('Mac 发布包需要在 macOS 上构建，以完成免费临时签名。');
}
const root = path.resolve(__dirname,'..');
const dest = path.join(__dirname,'web');
fs.cpSync(path.join(root,'web'),dest,{recursive:true,filter:file=>!/(?:\.test\.js|Dockerfile|nginx\.conf|card-test\.html|game-legacy\.html)$/.test(file)});
const artRelease = path.join(root,'agent-data/aws-release/assets/art-release.js');
fs.copyFileSync(fs.existsSync(artRelease) ? artRelease : path.join(__dirname,'art-release.js'),path.join(dest,'assets/art-release.js'));

function macIcon(source, temp) {
  const iconset = path.join(temp, 'Arcane.iconset');
  fs.mkdirSync(iconset);
  for (const size of [16, 32, 128, 256, 512]) {
    for (const scale of [1, 2]) {
      const pixels = String(size * scale);
      const name = `icon_${size}x${size}${scale === 2 ? '@2x' : ''}.png`;
      execFileSync('sips', ['-s', 'format', 'png', '-z', pixels, pixels, source, '--out', path.join(iconset, name)]);
    }
  }
  const icon = path.join(temp, 'Arcane.icns');
  execFileSync('iconutil', ['-c', 'icns', iconset, '-o', icon]);
  return icon;
}

if (!process.argv.includes('--prepare')) {
  const {packager}=require('@electron/packager');
  const temp = mac ? fs.mkdtempSync(path.join(os.tmpdir(), 'arcane-icon-')) : null;
  packager({
    icon: mac ? macIcon(path.join(__dirname, 'app-icon.png'), temp) : path.join(__dirname, 'app-icon.ico'),
    dir:__dirname,out:path.join(__dirname,'dist'),platform:mac?'darwin':'win32',arch:mac?'arm64':'x64',asar:true,
    appBundleId:'com.yifeeeeei.eraofarcane',
    // Free ad-hoc signing seals nested code and resources after packaging.
    // It does not provide Developer ID trust or Apple notarization.
    osxSign:mac ? {
      identity:'-',identityValidation:false,
      preAutoEntitlements:false,preEmbedProvisioningProfile:false,
      optionsForFile:()=>({hardenedRuntime:false,timestamp:'none'})
    } : undefined,
    electronZipDir:process.env.ARCANE_ELECTRON_ZIPS,
    electronVersion:require('electron/package.json').version,overwrite:true,
    ignore:[/^\/dist($|\/)/,/^\/sign[.-]/,/^\/mac-signing-keychain\.swift$/,/^\/build\.cjs$/, /^\/.*\.test\.cjs$/, /^\/electron-smoke\.cjs$/, /^\/node_modules($|\/)/, /^\/mac-archive\.py$/, /^\/check-compat\.cjs$/]
  }).then(paths=>{
    if (mac) for (const output of paths) {
      execFileSync('codesign',['--verify','--deep','--strict',path.join(output,'EraOfArcane.app')],{stdio:'inherit'});
    }
    console.log(paths);
  }).finally(()=>{
    if (temp) fs.rmSync(temp, {recursive:true, force:true});
  }).catch(err=>{console.error(err);process.exitCode=1});
}
