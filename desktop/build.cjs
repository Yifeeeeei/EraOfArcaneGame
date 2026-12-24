const fs = require('node:fs');
const path = require('node:path');
const root = path.resolve(__dirname,'..');
const dest = path.join(__dirname,'web');
fs.cpSync(path.join(root,'web'),dest,{recursive:true,filter:file=>!/(?:\.test\.js|Dockerfile|nginx\.conf|card-test\.html|game-legacy\.html)$/.test(file)});
const artRelease = path.join(root,'agent-data/aws-release/assets/art-release.js');
fs.copyFileSync(fs.existsSync(artRelease) ? artRelease : path.join(__dirname,'art-release.js'),path.join(dest,'assets/art-release.js'));
if (!process.argv.includes('--prepare')) {
  const mac = process.argv.includes('--mac');
  const {packager}=require('@electron/packager');
  packager({
    dir:__dirname,out:path.join(__dirname,'dist'),platform:mac?'darwin':'win32',arch:mac?'arm64':'x64',asar:true,
    appBundleId:'com.yifeeeeei.eraofarcane',
    electronZipDir:process.env.ARCANE_ELECTRON_ZIPS,
    electronVersion:require('electron/package.json').version,overwrite:true,
    ignore:[/^\/dist($|\/)/,/^\/sign\./,/^\/sign-endpoint/,/^\/build\.cjs$/, /^\/.*\.test\.cjs$/, /^\/electron-smoke\.cjs$/, /^\/node_modules($|\/)/, /^\/mac-archive\.py$/, /^\/check-compat\.cjs$/]
  }).then(console.log).catch(err=>{console.error(err);process.exitCode=1});
}
