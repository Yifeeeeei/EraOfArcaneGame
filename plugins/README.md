# HTTP 插件

主进程只主动请求管理员配置的服务。进程启动方式、语言、部署、重启和资源限制由维护者决定。第一版支持 ai-opponent v1。冒险、教学、真人对战均不依赖插件。

## 本地运行

在相邻目录检出 [官方插件集合](https://github.com/Yifeeeeei/EraOfArcanePlugins)。本地 Compose 示例锁定 official-ai 1.1.2，对应九套对手。该版本兼容雷光战士的可选奖励和原有必选规则。在游戏根目录运行以下命令即可启动。

```sh
docker compose -f compose.yaml -f compose.plugins.yaml up -d --build
```

若插件仓库不在相邻目录，用 ARCANE_PLUGIN_DIR 指向仓库根目录。访问 http://localhost:8080/ ，插件端口仅在内部网络使用。普通 docker compose up 和 go run . 不加载插件。

也可以分别启动。在插件仓库 ai-opponent/ 执行 go run . ，然后在游戏 server/ 执行以下命令。

```sh
go run . -plugins ../plugins/local.json
```

也支持环境变量 ARCANE_PLUGINS 指向同一个 JSON 文件。命令行参数优先。插件地址必须能从游戏进程所在网络访问。生产环境应在隔离网络部署经审核的固定镜像，避免暴露端口。跨主机使用 HTTPS 和鉴权代理。可在每项中填写 token_env 指向专用 Bearer 令牌的环境变量，切勿引用数据库或 AWS 凭证。官方示例服务只供隔离网络使用，不自带鉴权。

## 发现和升级

- 启动时异步加载，此后每 30 秒重新读取配置，按 health、manifest、能力目录的顺序检查。插件暂不可用不阻塞开服。ID 必须匹配，可用 version 指定精确版本。一个服务可声明多个能力，未知能力被忽略。
- 配置文件读不到、JSON 损坏或服务 ID 重复时，保留上一份目录。显式写入 `{"plugins":[]}` 禁用全部。健康检查不通过的服务不再接受新席位。无效牌组只跳过该对手。只对接当前 ARCANE_BALANCE_VERSION（默认 1.0）和兼容的协议版本。
- 客户端从 GET /api/bots 获取可用列表。云端需登录或使用游客。客户端不会得到插件地址、令牌、决策记忆或牌组代码。第三方对手 ID 为 服务ID/对手ID。official-ai 由管理员保留，沿用历史 ID。只由主进程决定哪些对手享有强化。
- 对手可选填 `recipe` 和 `title`。前者是预组目录的 ID，客户端据此显示卡组星级，后者用于赛事称号等简短说明。旧版官方对手可按名称和人物匹配预组。主机依据实际卡组计算 `supportsBase`，基础包房只展示兼容对手，入座时再次校验版本。
- 1v1 和 2v2 多人房都可以邀请 AI。1v1 房更换对手后，真人玩家需重新准备。若对手在选敌时下线，玩家需重新选择。插件暂时离线不清除战胜记录。
- 每个 AI 席位在入座时固定服务地址、版本和卡组。升级时给新实例分配新地址，更改配置并保持旧实例运行到旧局全部结束。主进程不会代为启动或停止服务。原地覆盖会导致旧版本校验失败。
- 决策失败会重试，每个请求限时 2 秒，响应不超过 512 KiB。仅统计当前对局版本的失败。单人练习在等待决策期间断线或重连，主机会丢弃旧连接的决策和错误。连续五次有效失败时回收对应房间，云端标记 interrupted，不授予胜利。客户端收到 WebSocket 关闭码 4002 后提示 AI 服务不可用并停止重连。旧席位不会静默更换策略。普通对局计时和断线规则仍然有效。

## 编写服务

见 [OpenAPI 3.1](openapi.json) 和 [官方实现](https://github.com/Yifeeeeei/EraOfArcanePlugins/tree/main/ai-opponent)。所有请求和响应均为 UTF-8 JSON。每项能力独立协商版本。服务只需响应以下调用。

| 方法 | 路径 | 返回内容 |
| --- | --- | --- |
| GET | /v1/health | ok 为 true |
| GET | /v1/manifest | 服务 ID、版本、协议及支持的能力和卡牌版本 |
| GET | /v1/ai/opponents | 对手列表，带完整合法 deck_code |
| POST | /v1/ai/decide | 当前版本、对应 revision 和一个引擎操作 |

主机根据该席位可见的 [DecisionObservation](../server/game/decision_support.go) 发起请求。state.you.player_id 是座位序号，cards 以实例 ID 索引，含目标和费用等决策提示。不会提供游戏房号、玩家名、账号、随机种子或对手隐藏区域。选择玩家和区域时，候选项不提供 name，请使用 instance_id、player_id、target_owner 和位置字段。插件只能建议 [普通对局操作](../docs/agent-player-protocol.md)，不能调用房间管理命令。最终由引擎验证和执行。忽略新增的未知 JSON 字段。

服务端不必保存对局状态。可返回最多 64 KiB 的 memory，主机按席位独立保管。下次决策会带回上一份 memory 和上次被拒的操作 rejected，成功后 rejected 为空。版本或 revision 不符时丢弃响应。对局取消时请求可能中断。不要用 revision 作为跨对局唯一标识，也不要依赖一次请求恰好执行一次。

大盘保留历史 builtin 和新 plugin 来源，旧查询 source=builtin 兼容两者，source=plugin 可仅查插件。另存 plugin_id 和 plugin_version 供后续分析。外部客户端 --is-bot 仍属于 external。
