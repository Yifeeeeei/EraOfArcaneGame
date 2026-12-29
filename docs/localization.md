# 中文与英文界面维护

从大厅或对局的齿轮打开「界面设置」，在「语言」里选 English 并保存。切回时选择 Settings → Language → 简体中文 → Save。没有齿轮的页面沿用设备设置。网页以浏览器站点为单位，桌面客户端以本机应用数据为单位。旧设置和不识别的语言均按简体中文处理。

## 术语

| 中文 | 英文 | 短标签或使用边界 |
| --- | --- | --- |
| 奥术纪元、基础包、王权纷争 | Era of Arcane / Base Set / Royal Conflict | 房间和卡牌的版本字段保留中文 |
| 人物、伙伴、单位 | Hero / Companion / Unit | unit 可以包括人物。只允许伙伴的目标写 Companion |
| 技能、法术、咒术 | Skill / Spell / Sorcery | 咒术通常不作威力比较 |
| 技能池、技能槽、绑定技能 | Skill Pool / Skill Slots / Bound Skills | 战场可用 Skills / Bound。动作「绑定」用 Bind |
| 道具、装备、消耗品、卷轴 | Item / Equipment / Consumable / Scroll | 盖放用 Set。反制的背面维持不可见 |
| 火、水、气、地、光、暗、奥术 | Fire / Water / Air / Earth / Light / Dark / Arcane | 元素字典的「无」对应 Arcane。空选择、空集合另译 |
| 负载、元素池、支付 | Element Yield / Element Pool / Pay | Yield 指卡牌能产生的资源。费用用 Cost |
| 消耗、横置、重置、透支 | Exhaust / Exhausted / Ready / Overexert | 透支不会触发消耗效果，超额负载不进入元素池 |
| 威力、攻击、伤害 | Power / Attack / Damage | 窄槽显示 PWR / ATK。命中为 hit，实际伤害为 damage，支付生命用 pay Life |
| 主攻、主防、强化 | Attack Spell / Defense Spell / Boost | 每次只有一张主法术。标记可用 Attack / Defense / Def. Boost |
| 检索、抽牌、揭示 | Search / Draw / Reveal | 检索视为抽牌。仅向收到展示数据的视角显示卡牌 |
| 冷却、精通、光环、绝技 | Cooldown / Mastery / Aura / Ultimate | 关键词按 K、A、S 编号核对。回合技用 Turn Ability |
| 学习、施放、结束回合、取消 | Learn / Cast / End Turn / Cancel | Your Turn 表示回合归属。Your Move 表示正等待你操作 |
| 大于、至少、至多、可以、必须 | greater than / at least / up to / may / must | 严格区分门槛、可选和强制，并核对生效次数、回合及「本局」限制 |

## 显示边界

- 每页在本地 Vue 之后载入 `web/js/i18n.js` 和所需的 `web/i18n/*.js`。登录页是原生表单。`eraofarcane.preferences.v1.language` 取 `zh-CN` 或 `en`，与账号、房间和存档无关。仅改语言不发出布局或音频设置事件。
- 组件中使用 `$t('范围.键', '中文原句', {count})`。命名参数在整句内替换。英文可以写 `{count} {count|card|cards}`。每个条目保留中文原句和英文，键缺失或原句不同会显示原文。
- 服务端完整提示与固定标签使用 `$m` 或 `ArcaneI18n.message`。同一类型可有多种提示，带变量的提示在对应资源中按整句匹配。`engine.js`、`events.js`、`rooms.js` 分别处理引擎、公开事件、房间文字。单独的 `pending_action` 先遵守原有私有事件过滤，交互窗口仍由后续 `state_sync.pending_action` 驱动。保留原候选、选项值和错误内容。
- 查卡前先检查可见性。`$card(card, 'description')` 按卡号和字段原文匹配。仅有原名的引用使用 `$refName`，同名异译或未登记时保留原文。旧回放和实例的费用、威力、攻击和状态始终从该帧或该实例读取。中英文共用原图、索引和回退路径。
- 官方预组按 `recipeId` 和保存时的原名匹配。旧存档、导入和云端备份缺少来源标识时保留名称。不要根据相同名称猜测玩家是否改名。AI 只对已识别的电脑席位或官方配置翻译。玩家输入不得用于拼接 HTML。
- `game-legacy.html` 仍是独立旧文件，当前大厅、教程、冒险、观战和回放均进入 `game.html`。桌面构建排除旧文件和本地测试台。`stories.html` 沿用外部跳转。

## 更新卡牌或关键词

1. 在游戏仓库根目录运行 `node scripts/check-translations.cjs`。需要结构化报告时加 `--json`。命令只读本地文件，退出码 0 表示检查通过，1 表示待校对，2 表示读取失败。
2. 按报告的卡号对照 `data/supported_card_infos.json`。伙伴写入 `web/i18n/companions.js`，道具写入 `items.js`，人物与技能写入 `skills.js`。只处理新增或发生变化的字段。保留未改字段和已有英文，先校对再更新每对 `[中文原文, 英文]`。核实孤立条目是否属于旧版本或衍生牌。
3. 对照 `data/card_keyword_glossary.json` 更新 `keywords.js` 的编号和对应 Help。教程与冒险的特殊牌按运行时编号查 `tutorial.js` 和 `adventure.js`。这些均指 `web/i18n/` 下的资源。勿手动修改生成的关键词索引、原始表格或卡图。
4. 对照数字、正负号、条件和时序。保持 `\威`、`\攻`、`\光` 等图标的顺序和 JSON 转义。语序改变时，逐个确认数值仍对应同一效果。修改被引用的专名时同步核对相关卡、教程、剧情、提示和日志。
5. 重跑校对和 `node --test web/js/*.test.js`。运行本机服务器并设置 `ARCANE_URL` 后，用 `node tests/frontend_language.cjs` 比较本地 API 与快照、验证设备偏好和模拟登录，用 `python tests/frontend_bilingual.py` 核对混合对局和支付，用 `node tests/frontend_decks_i18n.cjs`、`node tests/frontend_advanced_tutorial.cjs --english`、`node tests/frontend_library_i18n.cjs` 核对组卡、教程、回放和统计。浏览器测试依赖各自的 Playwright，Node 用 `ARCANE_CHROME`，Python 用 `ARCANE_CHROMIUM`。保留原中文用例。
