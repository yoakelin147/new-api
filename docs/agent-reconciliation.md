# 代理商组织、授信台账与原价对账

## 操作入口

1. 平台管理员在「用户」创建代理商时，系统自动授权平台默认账号可用且已配置有效倍率的分组（不含 `auto`），并把当时的平台分组倍率保存为该代理商的合同倍率，无需手动首次设置。未开放的分组不自动授权；需要额外授权或更改合同折扣时，再到「代理商列表 → 分组定价」配置。平台全局分组倍率变动不会覆盖已保存的合同倍率；不会回填或覆盖已有代理商的授权。客户倍率为绝对倍率，不得低于对应分组的合同倍率，未单独定价时按合同倍率计费。代理商自用按原有平台规则单独扣费。
2. 代理商从「个人 → 我的组织」进入组织概览、数据看板、客户管理、定价管理、授信台账、使用日志、客户账单和平台对账。客户管理支持按用户名/显示名称、状态、分组筛选和分页。新客户初始额度为零。
3. 「授信台账」记录平台授信调整、客户额度划拨和主动收回。页面按日期、业务类型筛选，管理员可按代理商筛选。流入、流出、净变动按完整筛选范围计算，而非仅当前页。余额列是每笔变动后快照；台账不包含代理商自用消费、客户 API 消费或历史余额补录，因此期间净变动不是实时钱包余额。
4. 「客户账单」按客户、时间和模型筛选，并导出 XLSX。客户可见的口径只有原价、客户倍率、客户实扣，不含合同倍率、合同金额、渠道和令牌脱敏尾缀。管理员从代理商行打开「平台对账」；代理商也可看自己的合同账单。合同对账合计 = 客户用量合同金额 + 代理商自用账单。它是核对金额，不执行额外扣款、返佣、打款或账期余额调整。

## 客户状态与操作记录

- 从「我的组织 → 客户管理」进入。列表支持按用户名、余额、最后登录时间排序，按状态和用户组筛选，自选显示列及每页行数。余额进度对应可用额度占可用与已用额度之和的比例，预扣额度另列。定价进度显示个人已配置的分组数与合同授权分组总数。
- 点击客户行的「更多 → 禁用」并确认后，该客户无法再登录、使用已有会话访问受保护的控制台接口或发起新的 API 调用。账户余额、密钥和历史记录保留，已提交的任务继续按原规则结算。代理商只能重新启用自己禁用的名下普通客户。管理员禁用或旧版无法核实来源的禁用须由平台管理员解除。
- `PATCH /api/agents/customers/:id` 单独提交 `{"status":2,"confirmed":true}` 禁用，提交 `{"status":1,"confirmed":true}` 恢复。状态变更不能与定价、资料或换组混合提交。`GET /api/agents/customers` 支持 `sort=username|quota|last_login_at` 和 `order=asc|desc`。禁用客户仅在允许该代理商恢复时返回 `can_enable: true`。升级通过自动迁移新增 `users.agent_disabled_by`，默认值为 0，不向客户或代理商返回内部编号。
- 「恢复分组定价」经确认后清除客户个人倍率，继承当前用户组定价，未设置时使用合同倍率。不会更换用户组或改写已结算的账单。
- 管理员在「使用日志」筛选「管理」可查看时间、操作人、操作对象和中文操作名称。包括客户创建、资料编辑、密码重置、禁用与启用、定价变更、单独及批量换组、用户组增改删、额度划拨及收回。批量换组按一次操作记录目标组和实际变更数。划拨重试复用原流水，重复请求不会新增操作记录。经鉴权后失败的组织写请求归属操作人。日志不记录密码、备注正文或请求密钥。
- 客户账单和平台对账通过服务端导出时记录查询时间范围，包含单页导出和历史记录重新导出。记录表示服务端已返回导出数据，浏览器本地保存结果不在审计范围。日常列表查询和翻页不产生管理日志。操作明细复用现有日志存储，管理员专属信息在其他角色查询时移除。

## 组织概览与数据看板

- 仅代理商可见，必须经过 `AgentAuth`。组织概览展示账号、默认组、客户数、授权组、可分配余额和授信台账累计值。今日和昨日曲线按小时，近 30 日按天。分组定价继续支持搜索和分页。
- `GET /api/agents/overview` 返回 `customers` 和 `credits`：累计授信 `granted` 只计平台增加额度；累计划拨 `allocated`、累计收回 `reclaimed` 分开计算。均为历史发生额，不能用相减代替当前余额；余额仍取 `/api/agents/profile`。
- `GET /api/agents/dashboard?dimension=model&days=30`：按模型 `model`、客户账号 `customer` 或调用时的平台分组 `group` 汇总，支持含今天的 7 / 14 / 30 个服务器自然日。可传客户列表返回的 `user_id` 引用。后端按当前代理商名下客户校验，排除代理商自用；空客户范围始终返回空序列。调用分组不是自建的客户定价组。
- `dates`、`starts` 是日期和起始秒时间戳，`as_of` 为统计截止时间。按净消费列出前 20 项，其余合并为 `other`。每项 `points` 按日返回消费减退款、请求数、Token 数、输出 Token、响应秒数和错误记录数；图表最多展示 7 种颜色，合并项计入总数。空白日期补零。视频预扣计一次请求，结算差额和退款不重复计次，实际 Token 仍计入用量。
- 平均 RPM、TPM 分母为所选区间已过去的分钟数。平均延迟和吞吐量以请求日志的整数秒耗时估算，分别为总耗时 / 请求数、输出 Token / 总耗时。成功率为消费请求数 /（消费请求数 + 错误记录数），可能含重试，不等于异步任务最终成功率。关闭错误或消费日志、读取备用库、无样本时不显示成功率。消费日志关闭或回退到备用库时标明记录可能不全。最终金额以账单为准。
- 聚合使用现有 SQL 日志库或 ClickHouse，响应不包含渠道、内部用户 ID 或日志原文。无新表，不修改扣费、划拨或结算。

## 销售绑定和代理商用户组

- 管理员为代理商关联销售后，现有和新建客户自动继承，无需逐个绑定。代理商换绑或解绑后继承权限随之变化，客户额外直接绑定的销售仍保留。管理员用户详情中 `inherited_sales_user_ids` 只读，`sales_user_ids` 只表示直接绑定，保存客户资料不复制继承关系。
- 销售的「使用日志」通过 `GET /api/user/managed?scope=logs` 列出直接绑定的代理商本人、其名下客户及直接绑定的客户。`GET /api/log/managed` 和 `/api/log/managed/stat` 可按 `user_id` 查看单个账号，未指定时去重汇总。只绑定客户不授予其代理商本人权限。销售的费用统计和看板仍按客户范围查询，不额外开放代理商本人账单、合同倍率、授信台账或客户管理权限。
- 「我的组织 → 定价管理」可以创建、编辑、删除自建用户组。标识只在本代理商组织内有效，创建后不可修改。 客户管理和定价管理中的「用户分组」列可快捷切换，只改用户组，不会覆盖个人倍率或余额。有客户使用的组不能删除。新建或编辑客户时，只能选择管理员给代理商的默认组或本组织自建组。自建组是共享定价配置，不创建平台渠道或路由。令牌省略平台分组时使用管理员给代理商指定的默认分组；令牌明确指定平台分组仍需通过合同授权。
- 自建用户组按「平台公开 ∩ 代理商合同授权」配置各平台分组倍率，不能低于合同倍率；未配置则沿用合同倍率。已单独定价的客户优先用该客户专属倍率，可清空后继承组织组定价。合同涨价或撤销授权时，实时重算最低倍率或拒绝相应路由，不修改历史账单。
- `GET /api/agents/profile` 返回 `default_group`、`default_group_available`、`public_groups` 和 `user_groups`。`POST /api/agents/user-groups` 提交 `{"key":"vip-team","name":"VIP 客户","description":"可选","ratios":{"default":0.4}}`；`PUT|DELETE /api/agents/user-groups/:key` 更新或删除本组织用户组。客户接口使用 `user_group` 指定组标识，空串表示默认组。`PATCH` 中 `group_ratios` 默认局部更新，带 `replace_group_ratios:true` 可替换全部个人倍率；空对象清空个人倍率。
- 复用 `managed_user_relations` 存代理商与销售的绑定，不额外复制客户关系。组织用户组与客户选择存于 `users.agent_user_groups`、`users.agent_customer_group`，由现有迁移添加两列，无需新增表。

## 三个金额的含义

- **原价**：把同一笔用量按当时模型基础价格与计费规则计算，分组倍率取 1×；不等同于渠道商向平台收取的真实成本。新代理商客户记录保存计算时的原价快照，不按现价或已舍入的客户金额重算。旧记录无快照时按当时倍率从账单反推。页面统一显示原价，XLSX 原价口径保留折算说明。
- **客户实扣**：从客户的钱包扣除。比如代理商有 5000 划拨 1000，代理商剩 4000。某请求原价 100、客户倍率 0.8×、合同倍率 0.6×，客户扣 80 后剩 920，代理商仍剩 4000。合同账单记 60，任何差额都不入代理商钱包。
- **异步任务**：先在客户账户内冻结预估额度，成功按实际用量结算，失败只释放给客户，重复轮询不重复扣。客户账单按各笔余额变动的时间展示预扣、差额和退款；对账对有新快照的任务按最终结算时间统计，不把预扣再算一遍。余额不足以补扣时客户只扣已预扣额度；有实际用量的合同金额仍按合同口径记录。上游用量不可核对而采用预扣时标为估算。

## 接口与部署

- 代理商和销售的客户列表、创建客户响应及可查看账号列表中，`id` 是当前查看者专用的字符串引用，不是平台用户编号。不要转换为数字或展示；按原值传入客户路径、`user_id` 筛选和 `customer_refs`。代理商本人在销售下拉框只显示登录名，客户仍按 `客户名（代理商名）` 区分。管理员继续使用数字 ID。
- 各实例须配置一致且持久的 `CRYPTO_SECRET`。账号改名、切换登录账号或轮换密钥后，重新获取列表再操作。服务端解析引用后仍会校验归属和销售绑定。台账的 `id` 指流水号，`is_customer_transfer` 区分客户划拨与平台调整。

- 管理员用户列表和搜索（`GET /api/user/`、`GET /api/user/search`）支持正整数 `agent_id`，先筛选再分页。代理商客户返回 `agent_id`、`agent_username`、`agent_name`，名称缺失时按 ID 区分。`GET /api/admin/agents/` 的 `q` 可按账号、显示名称或 ID 查询代理商。
- 代理商编辑本组织普通客户：`PATCH /api/agents/customers/:id/account`，可传 `display_name`、`agent_remark`；省略或留空 `password` 保留原密码。代理商备注单独存于 `users.agent_customer_remark`，由用户表自动迁移新增，不读写管理员备注。
- 管理员只可对低权限用户调用 `POST /api/user/:id/reset_password`。两个新入口重置密码时均需提交 `password` 和 `confirmed: true`，不允许修改用户名。密码为 8 至 20 个字符，不能全为空格，最多 72 字节。重置操作写审计日志，不记录密码，不修改 Passkey 或二次验证设置。

- 管理员：`GET /api/admin/agents/`、`GET|PUT /api/admin/agents/:id/pricing`；`PUT` 接收 `{"groups":{"default":{"cost":0.6}}}`，整体替换授权分组。省略某个授权分组的 `cost` 时，保留已约定倍率，新授权则取当前平台分组倍率；旧 `max` 字段不再生效。授信调整复用 `/api/user/manage` 的 `add_quota`。
- 代理商：`GET /api/agents/profile`、`GET|POST /api/agents/customers`、`PATCH /api/agents/customers/:id`、`POST /api/agents/customers/:id/quota`。划拨传 `{"amount":10000,"request_key":"唯一的操作标识"}`；负数只收回客户可用额度；同一请求重试不重复划拨。金额均以内部额度为单位。
- 批量换组：`POST /api/agents/customers/batch-group`。手动选择传 `{"customer_refs":["<列表返回的客户引用>"],"user_group":"vip"}`（最多 500 个）；全选筛选结果传 `{"filter":{"q":"","status":1,"user_group":"old-group"},"expected_count":25,"user_group":"vip"}`，两种方式互斥。筛选字段与客户列表一致（这里只按组织用户组筛选，`status:0` 不限制状态，`user_group:"default"` 筛选默认组）；目标 `user_group:""` 迁回默认组。后端在同一事务核对代理商权限、客户范围、目标组及预期数量，返回实际变更数 `changed`。不更改余额、平台路由或个人倍率；源组可在清空客户后单独删除。
- 台账：`GET /api/agents/transfers`、`GET /api/admin/agents/transfers`；支持 `p`、`page_size`、`start_timestamp`、`end_timestamp`、`kind=platform|allocate|reclaim`，管理员还可传 `agent_id`。
- 对账复用 `cost_statistics`、`log/managed` 与 `log/managed/stat`。管理员 `GET /api/cost_statistics/?agent_id=<ID>`；代理商 `GET /api/agents/reconciliation`。服务端按权限约束可见客户；客户账单 API 和 XLSX 仅返回其口径。
- 本分支既有的 `agent_quota_transfers` 表继续存授信凭证；本次增加操作人字段与时间索引，不再新增表，也不改 ClickHouse DDL。历史划拨归属可见，升级前没有授信凭证的管理员调整不自动补录；旧版已经回填的余额也不自动冲销。
- 钱包变动与授信凭证同主库事务；消费日志走既有日志存储及降级路径，钱包结算与外部日志不是同一个事务。对账需开启消费日志；出现缺日志时按请求 ID 核对。建议全部节点升级后再开放代理商业务。

## 本地独立部署

在仓库根目录的本地 `.env` 文件或启动环境中设置独立的 `AGENT_SESSION_SECRET`、`AGENT_CRYPTO_SECRET`。默认 `docker-compose.yml` 使用 `SESSION_SECRET`、`CRYPTO_SECRET`。两套环境分别生成并保管随机密钥，同一部署的各节点保持一致。未配置加密密钥时回退到会话密钥，两者均未配置时，服务重启将使旧的导出记录无法重新导出。已下载的文件不受影响。

直接使用 `docker build -t <镜像名:标签> .` 和 `docker push <镜像名:标签>` 时，生产服务器启动容器时仍需注入实际的 `SESSION_SECRET` 和 `CRYPTO_SECRET` 等运行配置。仓库的两份 Compose 配置均使用本地构建策略，单独推送镜像不会更新正在运行的容器。使用仓库镜像的生产部署应在自己的运行配置中指定对应镜像标签并拉取更新。

在 `codex/gongyingshang` 的仓库目录执行以下命令

```sh
docker compose -f docker-compose.agent.yml up -d --build --wait
docker compose -f docker-compose.agent.yml ps
```

打开 `http://127.0.0.1:3001`，首次启动走新库初始化。代理商和默认实例使用不同的项目名、应用镜像、Docker 网络与 PostgreSQL / Redis / ClickHouse 数据；不会复用默认实例的账号、配置或日志。默认 `3000` 仍由 `docker-compose.yml` 管理。只在本机访问代理商时保持 `127.0.0.1` 绑定；内置密码仅供本地测试，需替换时在首次启动前设置 `AGENT_POSTGRES_PASSWORD`、`AGENT_REDIS_PASSWORD`、`AGENT_CLICKHOUSE_PASSWORD`，使用不需要 URL 编码的随机值。两套服务同时登录时，建议默认用 `http://localhost:3000`、代理商用 `http://127.0.0.1:3001`，避免同一主机名下的会话 Cookie 相互覆盖。

更新继续用同一条 `up` 命令。停止用 `docker compose -f docker-compose.agent.yml down`，不要加 `-v`，否则会删除代理商测试数据卷；也不要对隔离文件指定默认项目的 `-p` 或 `COMPOSE_PROJECT_NAME`。

## 验证

`go test ./model ./service ./controller ./router ./middleware -run 'Agent|CostStatistics|CustomerBill'`；`cd web/default` 后运行 `bun run typecheck`、`bun test src/features/cost-statistics/lib/export-data.test.ts`。
