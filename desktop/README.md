# 奥术纪元桌面客户端

解压发布包，Windows 启动 EraOfArcane.exe，Apple 芯片 Mac 启动 EraOfArcane.app。正式账号首次登录后由系统安全存储保护设备令牌，90 天未使用后失效。退出会撤销设备和关联会话。游客会话仍为 24 小时。卡组和对局列表按账号隔离。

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
