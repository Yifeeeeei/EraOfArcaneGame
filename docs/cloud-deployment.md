# 单实例部署

## 本地测试

在仓库根目录启动 Docker Desktop 和 Compose。

```powershell
docker compose up -d --build
docker compose ps
curl.exe http://localhost:8080/healthz
```

浏览器打开 http://localhost:8080/ 。登录页支持注册和游客进入。游客身份保留 24 小时，注册会话保留 7 天。对战双方使用独立浏览器配置或普通窗口和隐私窗口，避免共享 Cookie。卡组默认保存在浏览器，卡组页可手动备份到账号和追加恢复。

本地入口只监听 127.0.0.1:8080。PostgreSQL 与 API 使用 Compose 内网。运行 `docker compose down` 后，数据库卷和冒险存档卷仍会保留。测试用的数据库密码仅用于本地。

## 复测

```powershell
$env:ARCANE_SMOKE="1"
go -C server test ./api -run '^TestCloudMatch$' -count=1 -v
$env:ARCANE_GUEST="1"
go -C server test ./api -run '^TestCloudMatch$' -count=1 -v
```

每次测试会创建独立账号和对局，验证注册、登录、卡组隔离、入座、重连及结算。设置 `ARCANE_INTERRUPT=1` 可在开局后保留对局，随后在专用测试环境中强制终止 API 并重启。

```powershell
docker compose kill api
docker compose start api
docker compose exec -T db psql -U arcane -d arcane -c "SELECT room,status,result FROM matches ORDER BY started DESC LIMIT 1"
```

预期状态为 `interrupted`，结果为空。普通对局在开局时写入席位和卡组。操作流水包含序号、请求 ID 和状态版本，也包括执行后被规则拒绝的操作。进程存活时可重连，重启时中断未结束的对局。冒险沿用原有文件存档，按账号隔离。

教学房间只在内存中运行。刷新同一标签页可以继续练习，确认离开后会释放房间，再次进入从本课开头开始。账号对局列表会忽略旧版写入的教学记录。没有可返回的普通对局时，若最近一局中断，大厅会短暂提示一次，同一浏览器按账号和对局 ID 去重。

云模式按玩家操作回收房间。未开局 15 分钟、开局后 30 分钟无有效操作即关闭，进行中的普通对局记为中断。结算页最多保留 5 分钟。心跳、观战和重连本身不延长时限。

普通多人房还会检查真人席位。最后一名真人离开后，AI 暂停行动。若当前只等 AI 操作，决策倒计时也会暂停，真人重连后按剩余时间继续。仍需真人操作的倒计时照常运行，包括起手换牌和组队回合的共同倒计时。

无人时，等待房保留 30 秒，进行中的房间保留 10 分钟。真人重连会取消无人倒计时，观众无法延长时限。房间另设的断线判负或无操作期限先到时先执行。该机制同样适用于本地多人房。单人练习、教学和冒险各自沿用原有保留期限。

普通 AI 由[可选的 HTTP 服务](../plugins/README.md)提供。协议保持 ai-opponent v1，官方服务 1.1.3 提供九套对手。先更新插件再启用雷光战士的可选奖励，避免旧版 AI 跳过奖励。发布时注意配置中锁定的版本和服务地址，保留原实例直到旧局结束。无插件时真人对战、冒险与教程仍可用。

### 管理员从指定操作分叉 1v1

仅支持启用此功能后开局的双人 1v1。服务端启动时自动更新数据库结构。私有表 `duel_replays` 保存开局参数、牌组顺序、先手、随机种子和 API 可执行文件的 SHA-256。不要导出种子或开局数据给玩家。每条操作在 `actions` 中保存 `rejected` 和 `replay_digest`。旧局和其他模式的这两列为空。

先用只读查询定位操作。将 `<match_id>` 换成对局 UUID，按 `seq` 定位，注意 `revision` 可能重复。

```sql
SELECT seq, slot, command->>'action' AS action, rejected, revision
FROM actions WHERE match_id = '<match_id>' ORDER BY seq;
```

若第 53 步有问题，在服务器上执行以下命令，保留第 1 至 52 步。命令通过容器内的 Unix socket 联系唯一的 API 进程。每次成功执行都会新建一局，重试前先确认大厅是否已出现新房间。

```sh
sudo docker exec eraofarcane-api-1 arcane -fork <match_id> -seq 52
```

命令返回新房间号、对局 UUID 和状态版本。新局复制操作前缀，在 `duel_replays.source_id` 和 `source_seq` 记录来源。原局保留。请双方用原账号刷新大厅，点击新房间的「返回对局」。游客需要原会话仍有效。双方到齐后，当前决策重新计时。新房间遵循正常的 30 分钟无有效操作回收规则。

仅允许同一 API 二进制版本。跨版本、旧局缺少开局信息、序号越界、已结算的目标步骤或任何一步校验失败都会拒绝创建。已结算或中断的原局可以选择结算前的步骤。

## AWS 部署

### 当前公网 IP 部署

当前使用 https://44.215.189.253/ ，卡图由 https://dtiy3vyx7mglh.cloudfront.net/ 分发。使用 CloudFront 按量计费的免费额度，超过额度后按量收费。S3 为私有桶，授权仅限该分发读取 cards/。数据库在默认 VPC 内，安全组仅允许 Lightsail 私网 IP 的 TCP 5432。

服务器目录为 `/opt/arcane`。IP 证书由 Certbot 5.12.1 签发。首次签发时用 standalone，启用 Caddy 后切换到 webroot，目录为 `/opt/arcane/acme`。系统定时器 `arcane-renew.timer` 每天检查两次，续期成功后重新加载 Caddy。证书文件保存在服务器的 `/etc/letsencrypt`。

### 独立发布与版本记录

API、网页、桌面客户端和卡图各自发布。仅修改对战规则、伤害结算或机器人策略时，优先只发布 API。若旧客户端无法处理新选择、状态字段或动作参数，先部署兼容新旧协议的 API，再更新网页和桌面客户端。

| 组件 | 版本示例 | 发布方式 |
| --- | --- | --- |
| API | `api-v1.0.1` | 仅构建 `server/`，保留网页、卡图和桌面版 |
| 网页 | `web-v1.0.1` | 仅构建 `web/`，保留 API 和卡图配置 |
| 桌面 | `desktop-v1.0.0` | 见 [客户端构建说明](../desktop/README.md)，独立发布 GitHub Release |
| 卡图 | ArcaneImages 完整提交号 | 先上传新版本到 S3，再切换前端配置 |

在仓库根目录执行。版本号是示例，每次对外发布使用新版本。建议从已提交的源码构建，工作区中对应组件有改动时，清单会标记 `-dirty`。每个目录包含独立的 `images.tar`、`apply-release.py` 和 `release.json`。单组件打包不依赖卡图下载。

```powershell
python scripts/package-aws-release.py --api-only --version api-v1.0.1
python scripts/package-aws-release.py --web-only --version web-v1.0.1
```

先在本地 Compose 测试。只执行要更新的组件命令。API 发布前使用已发布桌面版本的会话和 WebSocket 代码验证登录、入座、起手操作、断线重连、状态同步和结算。该测试只连接本地测试服，使用随机账号和游客。先在 `desktop/` 安装 npm 依赖。

```powershell
docker compose up -d --build
git fetch origin tag desktop-v1.0.0
npm --prefix desktop ci
python agent-data/aws-release/api-v1.0.1/apply-release.py --local --check
python agent-data/aws-release/api-v1.0.1/apply-release.py --local
node desktop/check-compat.cjs desktop-v1.0.0
```

生产环境只上传需要更新的版本目录到 `/opt/arcane/releases/`。保留环境文件、证书、卡图配置和数据库。先运行 `--check` 预览校验结果和当前版本，再执行发布。只有在完成兼容验证后才填写 `--desktop-version`。网页发布同样使用这个流程，替换目录即可。

```sh
cd /opt/arcane
sudo python3 releases/api-v1.0.1/apply-release.py --check
sudo python3 releases/api-v1.0.1/apply-release.py --desktop-version desktop-v1.0.0
```

脚本核对 SHA-256 和 Docker 镜像 ID，使用两个 Compose 文件，仅重建指定服务。API 退出时保留原有的 10 分钟等待期。发布后检查健康状态、另一个服务的容器 ID 和卡图版本。如果验证失败，尝试恢复原镜像并再次检查健康状态。镜像回滚无法撤销数据库迁移。成功时向 `release-history.jsonl` 追加时间、发布前后的运行版本、镜像 ID、卡图提交号和已验证的桌面版本。旧镜像如果没有版本标签，以镜像 ID 为准。本地记录放在 `agent-data/`。

仅更新卡图时，使用 `scripts/prepare-art-release.py` 和 `scripts/package-aws-release.py --config-only https://dtiy3vyx7mglh.cloudfront.net`。先上传新版本前缀，确认 CDN 可以读取，再替换服务器的 `assets/art-release.js`。已发布的桌面包仍使用构建时选定的卡图版本，保留其 CDN 路径。

### 完整部署

```sh
cd /opt/arcane
sudo docker load -i images.tar
sudo docker compose -f compose.aws.yaml -f compose.ip.yaml up -d
sudo docker compose -f compose.aws.yaml -f compose.ip.yaml ps
sudo systemctl list-timers arcane-renew.timer
```

首选美国东部弗吉尼亚北部（us-east-1），月预算约 30 美元。按低流量配置一台 2 GB Lightsail 和同区域单可用区 PostgreSQL RDS，静态资源独立发布。上线前从美国和中国大陆分别验证站点加载、登录、WebSocket 入座和重连。游客与正式账号独立，注册时不迁移游客数据。

- 构建 `server/` 下的镜像，运行一个 API 实例。设置 `DATABASE_URL` 指向私网 PostgreSQL RDS，使用 TLS 校验及 RDS CA 证书。数据库用户首次启动需要建表权限。持久化挂载 `/data`，确保容器的 nobody 用户可写。
- 设置 `PUBLIC_ORIGIN` 为实际 HTTPS 站点源，例如 `https://game.example.com`。入口转发原始 Host、Origin、Cookie 和 WebSocket Upgrade，禁用 API 缓存。只向公网开放 HTTPS。
- 默认在同一台 Lightsail 上运行独立的前端和 API 容器。Caddy 负责 HTTPS，Nginx 将 `/api/*`、`/ws`、`/healthz` 转给 API。卡图由 CloudFront 直接提供。
- 同一数据库的第二个实例会被 PostgreSQL advisory lock 拒绝。更新时先停止旧实例，等待退出后启动新版。收到 SIGTERM 后停止新建房间和开局，现有对局可以重连，最多等待 10 分钟。全部结束后提前退出，超时的对局在下次启动时标记中断。容器停止宽限期设置为 10 分 15 秒。

### 使用自有域名时的首次上线流程

1. 在 us-east-1 创建 2 GB 的 x86_64 Linux Lightsail 实例，绑定静态 IP，开放 TCP 80 和 443。将游戏域名的 A 记录指向该 IP。安装 Docker Engine 和 Compose 插件。
2. 在同区域默认 VPC 创建私有 PostgreSQL 17 RDS、单可用区、db.t4g.micro、20 GB 存储，创建 arcane 数据库。启用 Lightsail 与默认 VPC 的对等连接，只允许 Lightsail 私网访问 RDS 的 TCP 5432。参考 [AWS 对等连接说明](https://docs.aws.amazon.com/en_en/lightsail/latest/userguide/lightsail-how-to-set-up-vpc-peering-with-aws-resources.html)。
3. 创建私有 S3 桶和 CloudFront 分发，使用 OAC 授予该分发读取桶内 cards/ 的权限。记录 CloudFront 的 HTTPS 域名。应用和卡图使用不同域名，游戏会话仍由游戏域名管理。
4. 在本地仓库根目录准备素材和镜像。已有素材时可跳过第一条命令。首次安装 Pillow 后运行下列命令，替换示例域名。发布脚本支持分支名或完整提交号，校验通过后才切换版本。上传前先配置 AWS CLI，执行打包脚本打印的 S3 同步命令，替换桶名。

```powershell
python -m pip install Pillow
python scripts/prepare-art-release.py main
python scripts/package-aws-release.py https://d123example.cloudfront.net
```

5. 将 `agent-data/aws-release/` 传到 Lightsail。复制 `.env.example` 为 `.env`，填入游戏域名、RDS 地址及 URL 编码后的密码。限制文件读取权限。下载 [RDS CA 证书包](https://truststore.pki.rds.amazonaws.com/global/global-bundle.pem) 保存为同目录的 `rds-ca.pem`。在该目录启动服务。

```sh
docker load -i images.tar
docker compose -f compose.aws.yaml up -d
docker compose -f compose.aws.yaml ps
```

6. 访问游戏域名的 `/healthz` 和 `/assets/art-release.js`，核对当前提交号。用两个浏览器验证登录、高清图、断线重连和结算。另从国内网络检查游戏域名及 CloudFront 域名。发布新卡图时先上传新版本，再更新前端配置。保留上一版目录供回滚。

## 账号战绩与分享回放

在大厅打开「战斗记录」。普通云端对战按账号和席位自动保存，包含与 AI 的单人对战。游客仅在游客会话有效时可访问。教程和冒险不进入云战绩。观战者没有参战席位。已结束的旧对局和中断对局仍可以查阅已有战绩，不会用当前引擎猜测历史操作。管理员分叉对局从分叉点开始录制。

- 列表使用 GET /api/account/replays，参数 page 从 1 开始，每页 20 条，可按 q 查询房间或玩家，用 result 筛选胜负。详情使用 GET /api/account/replays/{match_id}。两者都按登录账号关联 seats，客户端不能指定查看席位。
- 选敌页通过 GET /api/account/solo-wins 读取当前账号在单人或多人 1v1 中战胜的服务器 AI。服务启动时为 seats 增加可空的 bot_profile 字段。旧记录优先使用已归档的策略 ID，更早的内置对手按名称匹配。战绩不依赖回放文件。未启用账号的本地服务器由浏览器按玩家名保存。
- 建表随云服务启动执行。match_replays 以 (match_id,slot) 为主键，操作和战绩先提交，再用独立事务保存回放。回放写入失败时保留战绩。tape 是 gzip 压缩的 format 1 状态差量，数据来源为每席位可见状态和公开事件。另存服务端二进制指纹、可用卡牌快照指纹及卡图提交号。上线时同步更新 Compose 配置并挂载公开卡图配置目录到 /etc/arcane-art（只读），旧图前缀须保留。播放器仅允许在已配置的 CDN 上切换提交号。规则改变后仍显示原状态，界面和关键词说明沿用当前客户端。
- 不限制每个账号的对局数。单个视角设有资源保护，超过 10000 帧、32 MiB 未压缩帧或 8 MiB 压缩数据时仍保留战绩，不保存该视角的云回放。发布前应观察 PostgreSQL 容量、备份及结算延时。用 SELECT count(*), sum(octet_length(tape)) FROM match_replays 查询实际占用的回放内容字节数。
- 分享文件是 gzip 压缩的 JSON，含 kind、version、meta 和 tape。包含该视角手牌和剩余牌库摘要，分享前需确认。导入仅写本机 IndexedDB。云模式按账号隔离本机收藏，无归属的旧收藏保留在原库，不自动分配给登录账号。文件可由分享者编辑，不作为比赛成绩证明。
- 本地 Compose 启动后，用 ARCANE_SMOKE=1 运行 go test ./api -run TestCloudMatch -count=1 验证隔离和断线。配置 Playwright 和 ARCANE_CHROME 后，在仓库根运行 node tests/frontend_cloud_replay.cjs 验证重新登录、观看、导出和跨账号本地导入。可通过 REPLAY_SAMPLE 指定测试回放文件输出路径。

## 公开环境统计

外部 Agent 加入时自报 `is_bot=true`，可附带策略名 `bot_profile`，开局后锁定。席位统计的 `bot_source` 分为 human、builtin 和 external。内置与外部同名策略分别计算。外部策略名可通过 `side=bot` 或 `side=vsbot` 配合 `source=external&profile=codex` 精确查询，不返回外部名称列表。未声明的外部程序和旧记录中的普通账号无法自动识别。首次上线会将已有的机器人统计标为 builtin。

大厅的「环境统计」打开 /stats.html。登录后包括游客均可使用 GET /api/stats。接口按席位统计，公开条件按独立对局数检查，返回汇总而不返回房间、对局、账号、卡组标识或单场数据。统计表的内部关联键仅供服务端使用。聚合与延迟可降低差分推断风险，不能提供数学上的匿名保证。

- 普通 1v1 和 2v2 完赛时，战绩行附带一份去身份化计数。后台任务通过 match_stat_seats、match_stat_cards 和 stat_versions 建立统计，成功后清除临时计数。单局入库失败会回滚，按 5 秒起、最多 1 小时的间隔退避重试，期间继续处理其他对局。对局操作期间不增加数据库写入。可用 SELECT count(*) FROM matches WHERE status='finished' AND NOT stat_done 观察待处理数量。
- 历史战绩由后台自动补录携带和胜负。旧记录用开局时间近似结束时间，平衡版本标为 legacy，详细计数和先手为空。教程、冒险、分叉及中断局不纳入公开数据。历史 AI 仅识别原有 bot_ 席位标记，不猜测策略。旧记录可能无法区分掉线与投降。按先后手分组时仅以先后手已知的席位为分母。低样本提示按各指标实际覆盖的独立对局数判断。
- 携带量只计人物、主牌和技能，忽略卡组代码的额外区。原始实例在开局人物效果前登记。上手按原始卡牌实例去重，含最终保留的起手。伙伴和装备统计入场，技能统计学习与已承诺的施法（含防御、强化、响应），道具统计放置和使用。道具场均取放置与发动次数中的较大值，避免同一反制牌结算重复计数。额外来源按观察到的非原始实例记账，不归入原携带卡的使用。使用胜率只比较实际用过该卡的席位，不能解释为因果效果。
- 支持 mode、side、order、profile、version、days、group 及最多三条 card 条件。例如 /api/stats?mode=1v1&side=pvp&card=own:4311003&card=enemy:3321002 按己方携带和对手携带筛选。used 与 enemyUsed 表示同局使用过，不表示同一时刻同时在场。2v2 的多个敌方条件必须由同一对手满足。
- 生产部署先同步 compose.aws.yaml 中新增的 API 环境变量，再发布 API 和前端。ARCANE_BALANCE_VERSION 默认 1.0，改动平衡性或规则时由发布者指定新版本。构建和卡牌快照指纹独立记录。ARCANE_STAT_MIN 默认 10，ARCANE_STAT_WARN 默认 30，ARCANE_STAT_DELAY_DAYS 默认 1。按 UTC 完整日延迟，例如 3 日查询最晚含 1 日结束的对局。减少样本或延迟只影响公开查询，不能删除存储层记录。
- 本地可设置 ARCANE_TEST_STATS_DSN 指向一次性 PostgreSQL 实例，在 server 下执行 go test ./api -run TestStatPostgres -count=1。浏览器检查用 node tests/frontend_stats.cjs，要求本地 Compose 和 Playwright。测试仅在浏览器中模拟可展示的榜单，不向真实战绩写演示数据。
