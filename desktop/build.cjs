const fs = require('node:fs');
const path = require('node:path');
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
if (!process.argv.includes('--prepare')) {
  const {packager}=require('@electron/packager');
  packager({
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
    ignore:[/^\/dist($|\/)/,/^\/sign\./,/^\/sign-endpoint/,/^\/build\.cjs$/, /^\/.*\.test\.cjs$/, /^\/electron-smoke\.cjs$/, /^\/node_modules($|\/)/, /^\/mac-archive\.py$/, /^\/check-compat\.cjs$/]
  }).then(paths=>{
    if (mac) for (const output of paths) {
      execFileSync('codesign',['--verify','--deep','--strict',path.join(output,'EraOfArcane.app')],{stdio:'inherit'});
    }
    console.log(paths);
  }).catch(err=>{console.error(err);process.exitCode=1});
}
