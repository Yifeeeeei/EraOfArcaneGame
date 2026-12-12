# 奥术纪元放映室

用 Edge 或 Chrome 直接打开 [tools/index.html](index.html)。两个工具都可以独立运行，无需登录、启动游戏服务或安装 Python。点击左上角徽章可以回到入口。

- [特效放映室](vfx-preview/index.html) 共 49 个片段。选择法术、行动、结算或状态，再点「播放」。可以切换命中目标、施放阶段和动效质量。红月等持续效果可点「结束持续」。
- [音效放映室](audio-preview/index.html) 共 44 个 WAV，含 6 段连续演出。点击目录直接试听，点演出顺序中的任一步可跳转。右上角「素材授权」列出 18 条来源和作者。

## 目录关系

保留 `tools/` 与 `web/` 在同一仓库内的相对位置。特效页直接加载游戏脚本、样式和绘制素材，播放的事件由放映室模拟。通过文件打开时，卡图从与 `EraOfArcaneGame/` 并列的 `ArcaneImages/drawings/` 和 `ArcaneImages/output/` 读取。缺少该仓库时以卡背代替。通过 HTTP 打开时，卡图沿用游戏中的远端地址。音效均来自本地成品，只有点击原作者和许可链接时才需要联网。

## 重新混音（可选）

仅在需要调整音频时执行。保留原始录音和对应 `sources.json`。渲染优先读取 `tools/audio-preview/source/`，找不到清单时读取本机原有的 `agent-data/audio-review/source/`。两个素材目录均被 Git 忽略。

没有录音档案时，可在仓库根目录运行 `python tools/audio-preview/fetch-sources.py`，从 Freesound 和 OpenGameArt 下载到前一个目录。脚本检查发布页的 CC0 标记。若来源失效或授权有变化，请核对发布页和本地档案。原混音使用 Freesound 的 HQ 试听文件和 Kenney 音效包中的翻书声。素材归属和链接见 [credits.js](audio-preview/credits.js)。

在安装了 Playwright 的 Python 环境执行 `python tools/audio-preview/render-audio.py`，使用 Playwright 的 Chromium 或用环境变量 `ARCANE_CHROMIUM` 指定本机 Edge 或 Chromium 的可执行文件。脚本会覆盖工具下的 `audio/*.wav`、`clips.js` 和 `credits.js`，不会写入旧的录音档案。
