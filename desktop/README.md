# 奥术纪元桌面客户端

解压发布包，Windows 启动 EraOfArcane.exe，Apple 芯片 Mac 启动 EraOfArcane.app。正式账号首次登录后由系统安全存储保护设备令牌，90 天未使用后失效。退出会撤销设备和关联会话。游客会话仍为 24 小时。卡组和对局列表按账号隔离。

## 客户端更新

从 1.0.3 起，正式打包的客户端启动后会在后台检查本平台的更新，下载完成后在大厅或登录页提示「重启并更新」。对局中不会弹出安装提示。选择「稍后」后，可以通过「更新 → 检查更新」或 Ctrl+Shift+U（Mac 为 Command+Shift+U）再次打开。Windows 可按 Alt 显示菜单。

1.0.2 及更早版本需要手动安装一次带更新器的版本。Windows 请将压缩包解压到单独的可写文件夹，Mac 请将 App 拖到「应用程序」。更新时需要在同一目录旁临时解压新版，保留原安装路径。登录凭证和卡组保存在用户数据目录。

更新器只接受高于当前版本的签名清单。下载后核对 SHA-256，安装前重新核对。Mac 还会验证应用签名。Windows 启动失败时会尝试恢复旧版。Mac 的临时签名可能导致系统重新要求授权。

从 1.0.4 起，Mac 更新使用独立密钥，由签名 Mac 负责。Mac 私钥保存在本机钥匙串，不进入仓库、安装包或发布资产；客户端内置 `update-mac-public.pem`。Windows 更新和服务器地址继续使用原有公钥及原签名电脑。1.0.3 的 Mac 客户端只信任旧公钥，迁移时须手动安装一次 1.0.4；此后 Mac 发布无需 Windows 签名电脑参与。

### 发布更新

先将对应平台的 ZIP 上传到 GitHub Release `desktop-vX.Y.Z`。在各平台的原签名电脑用已上传的同一份 ZIP 签发清单。下面以 1.0.5 为例。

Windows 继续使用原签名电脑：

```powershell
./desktop/sign-update.ps1 -Platform win32-x64 -Version 1.0.5 -Archive desktop/dist/EraOfArcane-Windows-x64.zip | Set-Content agent-data/EraOfArcaneEndpoints/desktop-win32-x64.json -Encoding utf8
```

Mac 在原签名 Mac 上运行：

```sh
node desktop/sign-update-mac.cjs 1.0.5 desktop/dist/EraOfArcane-macOS-arm64.zip > agent-data/EraOfArcaneEndpoints/desktop-darwin-arm64.json
```

首次建立 Mac 签名身份时运行 `node desktop/sign-update-mac.cjs init`，它通过系统钥匙串保存私钥，仅将公钥写入 `desktop/update-mac-public.pem`。已存在公钥而本机缺少配对私钥时会拒绝生成新身份，防止意外轮换。钥匙串条目为服务 `com.yifeeeeei.eraofarcane.mac-update-signing`、账号 `release-v1`，仅限本机解锁后使用。后续在同一台 Mac 上签发，不要删除该条目或将私钥提交到 Git。更换签名 Mac 前须安排安全的密钥恢复或公钥迁移。

确认对应的下载链接和哈希后，将该平台的 JSON 发布到 EraOfArcaneEndpoints 的 main 分支。两平台可分别发布。签名内容包含用途、平台、版本、下载地址和校验值。切换服务器地址仍使用 `server.json` 和原签名密钥，独立 Mac 更新密钥不会改变服务器地址信任。

## Apple 芯片测试版

在 macOS 上安装 Xcode Command Line Tools，运行 `npm --prefix desktop ci`，再运行 `npm --prefix desktop run build:mac`，生成 `desktop/dist/EraOfArcane-darwin-arm64/EraOfArcane.app`。构建自动为应用及嵌套框架做免费临时签名（ad-hoc），并检查完整签名；不需要付费开发者账号。Mac 发布包必须在 macOS 上完成签名，不能直接分发 Windows/Linux 跨平台打包的未签名产物。

签名后不要修改 App 内的文件。用 macOS 自带的 `ditto` 压缩以保留框架符号链接和执行权限：

```sh
codesign --verify --deep --strict desktop/dist/EraOfArcane-darwin-arm64/EraOfArcane.app
ditto -c -k --sequesterRsrc --keepParent desktop/dist/EraOfArcane-darwin-arm64/EraOfArcane.app desktop/dist/EraOfArcane-macOS-arm64.zip
shasum -a 256 desktop/dist/EraOfArcane-macOS-arm64.zip
```

测试版没有 Developer ID 签名和公证，首次运行仍需用户批准。下载后核对发布的 SHA256，解压并将 App 拖到「应用程序」。尝试打开后，在「系统设置 → 隐私与安全性」中选择「仍要打开」。

如果系统仍显示「已损坏」且没有批准入口，确认文件来自本项目 Release 且校验和一致后，可以在终端执行以下命令，仅移除此 App 的下载隔离标记，然后重新打开：

```sh
xattr -dr com.apple.quarantine /Applications/EraOfArcane.app
open /Applications/EraOfArcane.app
```

此命令不会修复无效签名。如果 `codesign --verify --deep --strict /Applications/EraOfArcane.app` 失败，应使用修复后的发布包。不要关闭系统全局 Gatekeeper。

请在 Apple 芯片 Mac 上验证应用启动、钥匙串凭证保存、重启自动登录、卡图显示和联机。临时签名的应用更新后可能重新请求钥匙串授权。

## 构建与验证

在仓库根目录运行，使用 Node.js 24 和 npm。客户端默认使用 `desktop/art-release.js` 固定的卡图版本。若本机已生成 `agent-data/aws-release/assets/art-release.js`，构建时优先使用该配置。

```powershell
npm --prefix desktop ci
npm --prefix desktop run build
node --test desktop/session.test.cjs
node desktop/node_modules/electron/cli.js desktop --smoke
```

Electron 冒烟测试在真实服务器上创建随机测试账号和房间，验证凭据加密、续期、WebSocket 入座及退出。设置 `ARCANE_TEST_ORIGIN=http://localhost:8080` 后可用 Node 测试本地 Compose 登录接口。

API 发布前，先启动本地 Compose 测试服，执行 `git fetch origin tag desktop-v1.0.0` 和 `node desktop/check-compat.cjs desktop-v1.0.0`。脚本从指定发布标签加载客户端会话和 WebSocket 代码，检查登录、入座、起手、重连和结算。只使用可信的项目发布标签。此测试覆盖协议兼容性，桌面界面和系统凭证存储仍需 Electron 测试。参见[独立发布流程](../docs/cloud-deployment.md#独立发布与版本记录)。

## 更换地址

先部署新服务器，保留 PostgreSQL 账号和设备数据，确认 HTTPS 证书正常。用原签名电脑运行以下命令，替换域名并使用比当前版本更大的整数。

```powershell
./desktop/sign-endpoint.ps1 -Url https://game.example.com -Version 2 | Set-Content agent-data/EraOfArcaneEndpoints/server.json -Encoding utf8
```

只发布 `server.json` 到 [EraOfArcaneEndpoints](https://github.com/Yifeeeeei/EraOfArcaneEndpoints) 的 main 分支。客户端启动时验证签名，拒绝回退到更旧版本，网络失败时使用上次有效配置或内置地址。初始签名私钥保存在本机用户目录 `%LOCALAPPDATA%\EraOfArcaneSigning\key.dpapi`，通过 Windows DPAPI 保护。丢失私钥需要用新公钥重新发行客户端。
