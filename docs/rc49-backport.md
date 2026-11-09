# rc.49 定向同步说明

核对日期：2026-11-09。`codex/rc49` 基于已提交的 `codex/rc48`，基线提交 `7850f016a`；本地版本更新为 `1.4.1-rc49`。

官方来源：[v1.0.0-rc.49](https://github.com/QuantumNous/new-api/releases/tag/v1.0.0-rc.49)。本轮只实现图片支持及 Redis 相关适配，其他内容记录评估结果，不合并整个发布版本或供应商角色分支。

## 本轮实现

### gpt-image-2.6 系列

按 [#8208 / 3374f251e](https://github.com/QuantumNous/new-api/pull/8208) 移植以下内容：

- `ImageRequest` 声明 `complexity`、`svg`、`frame_count`、`frame_duration_ms`、`markup` 五个已知字段，避免落入不转发的 `Extra`。
- 保持原始 JSON 值，包括显式的 `0`、`false` 和 `null`；不擅自替换或删除参数。序列化保留这些值不代表上游接受它们。
- JSON 图片生成和 JSON 编辑均转发新字段。multipart 编辑继续保留普通表单字段，并同时支持 `mask` 和新增 `markup` 文件的转发；文件复制错误也会关闭已打开文件。
- 内置 OpenAI 模型列表增加 `gpt-image-2.6`、`gpt-image-2.6-sunburst`、`gpt-image-2.6-flare`。官方文档列出的可调用型号为后两个具体变体；通用名称须由第三方上游提供，或由管理员配置模型映射。
- 保留现有图片响应原文和 usage 处理。未新增帧数计费倍率或默认单价，模型价格仍需按上游业务设置，输出费用沿用现有 usage 结算。

OpenAI Docs 校对来源：[图片生成](https://developers.openai.com/api/reference/resources/images/methods/generate)、[图片编辑](https://developers.openai.com/api/reference/resources/images/methods/edit)。文档说明 complexity 使用 low/medium/high，GIF 的 frame_count 为 2-16，frame_duration_ms 有格式约束；SVG/GIF 及模型访问权限取决于上游。markup 是标注图层，官方不允许与 mask 同时使用。本轮按官方 new-api 的转发方式保留原值，不将序列化测试中的非法值或组合承诺为可生成请求。

### Redis 跨槽评估和适配

官方 [#8218 / 2de51a19e](https://github.com/QuantumNous/new-api/pull/8218) 修复的是新版鉴权缓存 Lua / MGET 同时访问缓存、围栏和版本键时的跨槽问题。官方最终保留 `user:<id>` 和 `token:<hash>` 缓存键，只给相关围栏/版本键增加相同 hash tag，避免升级时拆分余额和失效通知。

当前二开 `rc48` 没有这套围栏和 AuthVersion 结构：用户/令牌签名写入 Lua 仅声明一个 `KEYS[1]`，同一脚本的读写都落在此键，不存在该发布修复针对的多键跨槽操作。因此：

- 沿用已有单键原子写入、HMAC 完整性校验和实时余额保留逻辑，不新增多键 Lua 或新版登录结构。
- 统一令牌缓存键生成入口，写入、读取、失效和额度增减都使用同一函数。
- 保持缓存键名称不变，不手动清库、不迁移余额，不增加 Compose 参数。
- 新增回归验证：实际发出的签名写入/修复 EVALSHA 命令只有一个 Redis Key；用户和令牌缓存键与 rc48 一致。

这属于当前架构下的等价规避及兼容性保护，不是把官方围栏代码原样移植。当前 `common.RDB` 仍是既有 go-redis Client；本轮不宣称新增直连原生 Redis Cluster、自动跟随 MOVED 或 Sentinel 配置能力，也未改变 Redis 连接方式。

## 其他 rc.49 改动的评估

| 官方改动 | 本地情况 / 同步必要性 | 本轮处理 |
| --- | --- | --- |
| [手动禁用保护 / ada15c050](https://github.com/QuantumNous/new-api/commit/ada15c050eb7e0b25513e5273b797cc3e4ee49f4) | 本地 UpdateChannelStatus 缺少该保护，失败请求可能将手动禁用改为自动禁用。关系到运营控制，建议优先后续同步。 | 未合并，避免超出本轮范围。 |
| [多 Key 重新启用后恢复 / 433830b4e](https://github.com/QuantumNous/new-api/commit/433830b4e201c5eb091f06179fd8de3839db25dc) | 本地启用 Key 仅清除 Key 状态，没有同等的渠道状态恢复判断。建议与上一项配套处理，保留手动禁用的优先级。 | 未合并。 |
| [DeepSeek Responses reasoning 历史 / #8162](https://github.com/QuantumNous/new-api/pull/8162) | 对官方 api.deepseek.com 的思考工具闭环有价值；不是第三方 vLLM 的通用搜索或输出上限修复。当前 OpenAI 类型 DeepSeek 兼容若需要该能力，还需单独适配最终请求处理入口。 | 未合并。 |
| [Vertex 服务账号令牌缓存 / a5a465926](https://github.com/QuantumNous/new-api/commit/a5a46592665e840181e304f29b015a132ed043ac) | 本地仍使用旧 AsyncCache 获取方式；有 Vertex 服务账号渠道时值得同步，可减少重复换取令牌和并发请求开销。 | 条件性建议，未合并。 |
| [SQLite DSN / 9c2c370a6](https://github.com/QuantumNous/new-api/commit/9c2c370a6156b3ac41874231952a938891ac5483) | 使用 SQLite 时值得处理 WAL/busy timeout；本地旧 DSN 与官方现代 SQLite 参数也有差异，不能直接假定默认已开启 WAL。MySQL/PostgreSQL 部署不因本补丁获益。 | 条件性建议，未改数据库配置。 |
| [高级自定义 Search/Fetch / #8250](https://github.com/QuantumNous/new-api/pull/8250) | 本地 channel-form 已有 `/v1/tools/search`、`/v1/tools/fetch` 及相应测试。 | 已具备，不重复同步。 |
| [OAuth 邀请人 / #8247](https://github.com/QuantumNous/new-api/pull/8247) | 本地事务插入接收 inviterId，但没有把它写到新 User 的 InviterId；使用 OAuth 邀请归属时有同步价值。 | 功能建议，未合并。 |
| 渠道亲和性单规则清除、模型价格保存确认 | 主要是界面和配置管理改进，不属于本轮 Redis 跨槽必需修复；定价页面另有二开功能，应单独比较迁移。 | 未合并。 |
| Gemini Omni / 原生任务插件入口 | 本分支没有官方新版 JS 任务插件结构。 | 不原样移植。 |

## 验证与部署边界

- DTO JSON 往返、图片生成/JSON 编辑校验与转换、multipart 可重放及 markup/mask 文件内容验证。
- Redis 缓存键稳定性、Lua 实际参数单键检查；现有签名校验、额度和图片数量边界测试保持。
- 本轮不使用生产 Key，不提交付费出图，不修改生产容器、渠道或 Redis 参数。
- 共享 Redis 的节点仍需保持签名密钥一致。缓存名称没有变化，rc48/rc49 的鉴权字段与单键结构相同；正式升级仍建议协调节点版本，不能用本地单键测试代替真实 Redis Cluster 压测。
- 未自动提交或推送 Git。Redis Cluster/Sentinel、SVG/GIF 实际上游出图和费用精确对账均不在本轮本地测试范围。
