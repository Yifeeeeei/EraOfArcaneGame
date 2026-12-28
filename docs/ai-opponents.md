# 练习对手与策略验证

单人模式和多人房共用 `server/bot/profile.go` 的九套构筑。界面从 `web/assets/preconstructed-decks.json` 按预组 ID 读取卡组星级。星级表示卡组强度，AI 实战表现单独测试。修改名称或调整卡组时保留原有策略 ID，防止玩家的战胜记录丢失。云端按账号统计，本地无账号服务按浏览器和玩家名分别记录。

## 策略来源

采用 [ArcaneCoach-open 的 4c420d04 版本](https://github.com/yutation/ArcaneCoach-open/tree/4c420d04f540468d26b5d1ecca915d7fb466d793)。方案来自 `advisor/plans/`，推理和评分参考 `_overlay/bot/`。分发时保留 [MIT 许可](../server/bot/coach/LICENSE)。

| 对手 | 上游数据 | 游戏内用途 |
| --- | --- | --- |
| 破晓光 | dawnlight.net.gz、zz_child、zz_life | 按局面调整出牌、防御和伙伴顺序，保留日轮法师、万灵药重置破晓的组合 |
| 快攻气 | storm.net.gz、storm.json、zz_storm | 出牌和防御评分，协调弃牌、雷霆兽和斯帕罗 |
| 大哥地 | bigearth.json、zz_earth | 复用腐蚀地的发育和重置策略，补充大型伙伴的部署、技能替换和剩余费用分配 |
| 原火焚天 | brahma.json、zz_generic | 按起手、可见威胁、法术和卷轴决定留牌、学习与进攻时机 |
| 幻梦水、红月暗 | shield.json、moon.json | 只对双方构筑共有的牌使用前后期评分差值 |
| 快攻火、雷光气、腐蚀地 | 本地专用策略 | 沿用各自的组合，应用通用的防御和连续攻击判断 |

`coach_rank.go` 嵌入两份自对弈权重，按英雄和策略 ID 启用。对手特征只取公开信息。`coach/known-cards.txt` 记录上游公开方案的人物及卡牌编号，用于判断对方已展示的组合是否常见。训练贝莉中速水的 water 权重未用于沃尔波特。当前服务使用快速决策，未引入上游的多回合模拟、局面胜率估值或在线训练。教学和冒险沿用各自的逻辑。

## 回归检查

1. 在 `server/` 运行 `go test ./bot ./match ./api`。其中 `TestCoachMatchesPublishedInference` 使用上游推理结果核对特征和分数。更新权重时应同时比对原始文件、公开牌表和推理结果。
2. 更换牌表或策略时固定对方策略、双方构筑和随机种子，交换先手各打一局。区分单独更换牌表与策略的效果。记录胜负、卡住的回合和被引擎拒绝的操作。使用多组种子，避免根据单局结果更改权重。
3. 运行本地对局示例 `go run ./cmd/bot-match --profile-a=royal-big-earth-v1 --profile-b=royal-dawn-light-v1 --seed=850 --out=../agent-data/bot-matches/earth-dawn`。复盘时检查 AI 实际拥有的可用元素、可用法术、公开防御和每次换技能的理由。
4. 在仓库根目录用 `node tests/frontend_solo.cjs` 检查选敌、邀请、重连和结算。云账号记录可在独立测试数据库设置 `ARCANE_SOLO_TEST_DSN` 后用 `go test ./api -run '^TestSoloWins$' -count=1` 验证。
