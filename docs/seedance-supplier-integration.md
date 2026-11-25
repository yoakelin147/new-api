# Seedance 供应商接入与手动测试

当前工作分支：`codex/rc49`。本次未修改 VERSION，未增加数据库结构或 Docker 参数。

## 实现范围与来源

以 QuantumNous/new-api `main@ce8fc49e4b1a874aa917dce4f1a8416c52ec8ec0` 的 `plugins/tasks/doubao/plugin.js` 为参考，将原生请求保留、通用请求转换、任务状态及用量处理适配到当前 Go 豆包视频适配器。没有引入新版插件框架或替换全局价格系统。

供应商资料：

- 视频任务：`https://gate.yujingrealm.com/docs/video-tasks`
- 素材库：`https://gate.yujingrealm.com/docs/assets-library`

新兼容仅在豆包视频渠道（类型 54）生效。火山引擎渠道（类型 45）的视频仍保留旧处理；OpenAI/Sora 的异步上游模板保持原有行为。

本版中转请求并返回供应商直链，不下载、存储或转存图片、视频、音频。任务 ID、状态及消费/退款日志继续复用平台已有机制；不新增素材库管理和文件上传接口。供应商“视频上传 Beta”是 Kimi 视频理解功能，与本次 Seedance 生成无关。

## 渠道配置

1. 渠道类型选择 **豆包视频 / DoubaoVideo（54）**。
2. Base URL 填 `https://gate.yujingrealm.com`，不要加 `/v1`、`/api/v3` 或 `/seedance-gateway`。
3. Key 填供应商提供的 Key。
4. 在渠道模型中加入实际获授权的模型：

```text
dreamina-seedance-2-5-260628
dreamina-seedance-2-0-260128
dreamina-seedance-2-0-fast-260128
dreamina-seedance-2-0-mini-260615
```

5. 按下面的“异步视频计费”配置销售单价和分组；给测试令牌授权对应模型和分组。需要单独验证这家供应商时，使用仅能访问该供应商渠道的测试令牌/分组。

原生接口使用默认上游路径时不需要配置“异步任务上游模板”。豆包视频类型也支持该模板：可按渠道 ID、类型、客户原始创建请求路径及原始模型匹配，配置上游提交/查询地址、请求头、请求体和回参映射。OpenAI 类型继续走原有模板链路，不会启用豆包原生请求转换。

## 自定义路径与异步模板

如果供应商要求增加 `/seedance` 前缀，可选以下两种方式，渠道代理地址建议填写供应商根域名。

### 渠道请求路径重写

在豆包视频渠道的“请求路径重写”中填写：

```json
[
  {
    "conditions": {"request_path": "/api/v3/contents/generations/tasks"},
    "target_path": "/seedance/api/v3/contents/generations/tasks"
  }
]
```

该创建路径规则也用于后台 GET 查询，自动追加实际的上游任务 ID。需要分别配置查询时，将查询规则放在创建规则前面，查询条件使用 `/api/v3/contents/generations/tasks/{task_id}`，目标可使用 `{task_id}` 占位符；未使用占位符时自动追加 ID。匹配顺序仍为首条命中。规则按转换后的豆包原生路径匹配，客户使用 `/v1/videos` 提交时也可命中该规则。只替换上游路径，不改变供应商域名。

### 后台异步任务上游模板

在“模型与路由 → 全局模板配置 → 异步上游模板”中点击“Seedance 任务模板”，选择实际渠道和模型后启用。预设初始为禁用，Body、参数映射及字段删除均为空，保留原有原生参数。

配置参考（将 `channel_id` 换为实际渠道 ID）：

```json
[
  {
    "enabled": true,
    "name": "Seedance 路径适配",
    "channel_id": 123,
    "channel_type": 54,
    "request_path": "/api/v3/contents/generations/tasks",
    "submit_path": "/seedance/api/v3/contents/generations/tasks",
    "fetch_path": "/seedance/api/v3/contents/generations/tasks/{task_id}",
    "method": "POST",
    "headers": {"Authorization": "Bearer {api_key}"},
    "body": {},
    "response_mapping": {
      "submit_task_id_paths": ["id"],
      "fetch_status_paths": ["status"],
      "fetch_result_url_paths": ["content.video_url"],
      "fetch_error_message_paths": ["error.message"]
    }
  }
]
```

`request_path` 指客户创建任务时的原始路径，不能填供应商带前缀的路径。后台轮询使用已保存的渠道、创建路径和原始模型匹配当前启用模板，不按客户 GET 查询路径重新选择；`{task_id}` 为供应商任务 ID，`{model}` 为原始模型，`{upstream_model}` 为模型映射后的名称。查询固定为 GET，`method` 仅控制上游提交方法（POST/GET）。

明确填写的 `submit_path` / `fetch_path` 分别优先于渠道路径重写；某项留空时，该阶段仍使用默认路径及渠道重写。没有命中模板或重写规则时保留原流程。修改正在执行任务的模板配置会影响后续轮询，应核对原路径的兼容性。

请求体模板、字段增删和参数条件映射沿用已有能力，参数条件按客户原始 JSON 值匹配；模型映射及显式 `0` / `false` 继续保留。回参映射支持任务 ID、状态、进度、结果链接和失败原因；原始响应仍保留用于计费。如果供应商将视频用量包在 `data` 等层级中，需要在现有模型定价的 `video()` 表达式中指定实际 usage 字段路径，并相应配置响应分辨率字段，不能将缺失用量当作零费用。

客户调用路径保持标准豆包接口，公开任务 ID、任务归属校验以及预扣/结算/退款逻辑不变。平台仍返回供应商媒体链接，不上传或转存媒体。

## 统一模型定价与可视化表达式

入口：**计费与支付 → 模型定价 → 选择模型 → 编辑 → 表达式 → 可视化编辑器**。页面路由为 `/system-settings/billing/model-pricing`。预设模板新增“异步视频”，提供 Seedance 2.0、2.0 Fast、2.0 Mini 和 2.5 四个模板。选择模板后直接编辑分辨率以及无/有参考视频的两列价格，编辑器自动生成表达式。后续其他视频模型可套用并修改模板、增加分辨率行。

可视化编辑器支持自定义“无参考视频规格名”和“有参考视频规格名”，名称写入原表达式的 tier 标签。模型广场按“分辨率 × 规格”展示价格矩阵；480p 与 720p 两列价格都相同时合并显示，所有分组价格默认展开，也可点击分组标题手动折叠。规格改名仅影响展示和账单档位名称，不改变参考视频的判断条件或价格。

没有单独的“异步视频计费”设置页面。视频定价与其他表达式都存入已有 `billing_setting.billing_mode` 和 `billing_setting.billing_expr`，计费模式为 `tiered_expr`，仍使用 `PUT /api/option/` 保存，`GET /api/pricing` 返回表达式供客户价格页展示。

### 四个可编辑模板

价格单位为销售价美元/百万视频计费 Token，实际费用再乘分组倍率。以下沿用供应商 `/api/pricing` 在 **2026-11-17** 的参考报价，不会自动同步上游改价。价格档位不代表模型实际支持的分辨率。

| 模型 | 480p / 720p（无 / 有参考视频） | 1080p（无 / 有） | 4k（无 / 有） |
| --- | --- | --- | --- |
| dreamina-seedance-2-0-260128 | 46 / 28 | 51 / 31 | 26 / 16 |
| dreamina-seedance-2-0-fast-260128 | 37 / 22 | 37 / 22 | 37 / 22 |
| dreamina-seedance-2-0-mini-260615 | 23 / 14 | 23 / 14 | 23 / 14 |
| dreamina-seedance-2-5-260628 | 70 / 42 | 77 / 46 | 70 / 42 |

空单价不能保存，填 0 表示明确零单价。分辨率用小写且不能重复，可添加 `default` 行为其他分辨率兜底。没有兜底价格的未知分辨率会在提交时拒绝；上游完成时改到未定价的分辨率，则保留预扣并记“待核对”日志。视频表达式仅用于异步视频任务接口；普通 Chat/Responses 请求不会把这些视频价格当作文本价格使用。

### 表达式结构

`video(usageField, reservedTokens, requestResolutionField, responseResolutionField, referenceVideoField, defaultResolution, costExpression)` 将用量映射、预扣策略和价格写在同一条表达式中。前六项为静态声明，最后一项使用已有的 `tier()`、`c` 等表达式语法；没有另一份价格表参与计算。

| 参数或变量 | 含义 |
| --- | --- |
| `c` | 提交时为预估视频计费 Token，结算时为上游实际计费 Token |
| `video_resolution` | 本次计价分辨率：提交时取请求；上游完成响应提供分辨率时可用于结算 |
| `video_has_reference` | 已验证请求中有无实际参考视频；图片、音频不算视频 |
| `usageField` | 默认 auto，先取有效的 `usage.completion_tokens`，再取 `usage.total_tokens`。可填 `data.usage.billed_tokens` 等完整路径 |
| `reservedTokens` | 0～2147483647 的固定预扣 Token 数，0 表示按宽×高×秒数×24÷1024 估算 |
| `requestResolutionField` | 可选请求路径，例如 parameters.resolution；空时读顶层 resolution / metadata.resolution / 通用 size |
| `responseResolutionField` | 可选响应路径，例如 data.resolution；空时读 resolution / content.resolution，未返回则沿用请求档位 |
| `referenceVideoField` | 可选实际视频引用路径；空时识别方舟 content 和通用 video_url(s)，空数组不算参考视频 |
| `defaultResolution` | 请求省略分辨率时的档位，模板为 720p，应与上游默认值一致；配置不会改写请求 |

例如：`video("auto", 50000, "", "", "", "720p", video_has_reference ? tier("with_video", c * 22) : tier("without_video", c * 37))`。这是原始表达式示例；可视化模板会生成逐分辨率的条件分支。

字段映射支持点分隔路径及数字数组索引，不支持脚本。上游用量必须为非负整数或整数字符串；缺失、null、负数、小数不能冒充有效用量。预扣的帧数估算主要适用于 Seedance；其他供应商可配置固定预扣 Token。平台不下载参考视频读取时长。

### 预扣、结算与账单

提交时冻结表达式、分组倍率、额度单位、请求时间以及表达式实际需要的标量参数。原始提示词、媒体内容和鉴权头不写入表达式快照。可视化的请求/时间倍率规则仍可叠加，结算复用同一个冻结时间，避免跨时段后临时变价。

最终额度 = 表达式实际输出 ÷ 1,000,000 × 提交时 QuotaPerUnit × 提交时分组倍率。`c * 37` 表示 37 美元/百万计费 Token。与预扣额度做差，补扣或退款；差额为零也记录结算和真实用量。

预扣、结算、退款继续在原有使用日志显示，保留实际 Token、档位、预扣金额、最终金额和差额。视频日志的任务平均单价包含表达式中的请求倍率，四个线性模板的单价就是对应档位报价。费用统计、客户账单 API、XLSX 导出共用 SQL/ClickHouse 日志聚合，差额不重复计请求数。上游提供实际宽高、时长、FPS 时展示，未返回时不把预估尺寸冒充实际尺寸。

新提交任务在现有 private_data 中保留原始平台请求 ID、上游请求 ID、请求路径和 wj-id，结算/退款日志继续使用该关联信息。普通用户可查看平台请求 ID、预估和实际视频 Token、预扣/结算/退款金额，以及动态计费的完整分档价格表、倍率明细和日志内容。上游 ID、内部诊断、用量字段路径和 FPS 继续仅管理员可见。任务耗时使用平台提交到确认终态的时间（含排队及轮询延迟），与成片视频时长分开展示；上游未提供参考视频时长时不拼接“未返回 + 时长”。历史任务没有保存这些字段时保持为空，不猜测或改写历史账单。

例：分组倍率 1、QuotaPerUnit=500000、单价37/M，预估38430 Token预扣710955（$1.42191），实际40176 Token结算743256（$1.486512），只补扣32301（$0.064602）。

### 旧配置迁移和部署

已经保存的 `VideoTokenPricing` 会在新程序加载设置时，通过事务转成模型表达式；已有显式模型定价优先保留，迁移成功才清空旧配置。旧功能创建的在途任务仍读取自身的旧价格快照，避免改价或重复结算。多节点会锁住同一旧配置记录，防止相互覆盖。

新视频模板依赖本次更新的表达式引擎。多节点部署应统一更新所有节点，不能让旧二进制节点执行新增模板；如已有旧视频配置需要自动迁移，建议停止旧节点后再启动新版本。其他模型的原有表达式语法保留。没有新增 Docker 参数或数据库字段，部署沿用现有流程。

## 接口与字段

推荐按供应商的方舟格式调用：

| 方法 | 平台接口 | 用途 |
| --- | --- | --- |
| POST | `/api/v3/contents/generations/tasks` | 创建任务，返回 `{"id":"task_..."}` |
| GET | `/api/v3/contents/generations/tasks/{task_id}` | 查询任务，返回原生状态、`content.video_url` 等结果 |

请求头使用 `Authorization: Bearer <平台调用令牌>`；不需要 `New-Api-User`。供应商 Key 只填写在渠道中，不给客户。

| 字段 | 说明 |
| --- | --- |
| `model` | 渠道已配置并授权的完整模型名 |
| `content` | 原生接口必填，支持文本及多个图片、视频、音频参考，顺序与 role 保留 |
| `duration` | 秒数，可传整数或整数字符串；供应商当前文档规定 4～15 秒，默认 5 秒 |
| `resolution` | 480p / 720p / 1080p / 4k；是否支持由实际模型决定 |
| `ratio` | 例如 16:9、9:16、1:1 |
| `generate_audio` | 生成音频开关，显式 false 会传给上游 |
| `return_last_frame` | 请求尾帧；上游返回时保留 `content.last_frame_url` |
| `seed` | 随机种子，显式 0 会保留 |
| `watermark`、`camera_fixed` | 水印、固定镜头等高级参数，显式 false 会保留 |
| `draft`、`tools` | 草稿/工具参数可传递；仅在上游及模型支持时使用 |

平台允许 `duration=-1` 自动时长，但这家供应商文档没有承诺支持；初次测试使用明确的 4～15 秒。官方模型上限不代表第三方供应商上限。

可继续使用 `POST /v1/videos` 或 `POST /v1/video/generations`。通用格式使用 `prompt`、`seconds`/`duration`、`image`/`images`/`input_reference`、`metadata`；类型 54 也接受顶层 `content` 及原生参数。顶层参数覆盖同名 metadata 参数，`seconds` 优先于 `duration`。显式提供顶层 content 时，按原生 content 转发，不重写其中的文本；否则通用 prompt 会构造文本条目并与参考媒体合并。

## 可直接导入 Postman 的调用

以下域名使用本地 `http://localhost:3000`；部署后换成平台域名。替换平台令牌和模型名。`example.com` 的媒体地址只是占位符，必须换成真实、公网可访问的媒体地址。

### 1. 文生视频

```bash
curl -sS -X POST 'http://localhost:3000/api/v3/contents/generations/tasks' \
  -H 'Authorization: Bearer YOUR_PLATFORM_KEY' \
  -H 'Content-Type: application/json' \
  --data-binary '{"model":"dreamina-seedance-2-0-260128","content":[{"type":"text","text":"夕阳下的海边，镜头缓慢推进，海浪拍打沙滩"}],"duration":5,"resolution":"720p","ratio":"16:9","generate_audio":true}'
```

### 2. 参考图片生成视频 / 保持角色一致

```bash
curl -sS -X POST 'http://localhost:3000/api/v3/contents/generations/tasks' \
  -H 'Authorization: Bearer YOUR_PLATFORM_KEY' \
  -H 'Content-Type: application/json' \
  --data-binary '{"model":"dreamina-seedance-2-0-260128","content":[{"type":"text","text":"保持参考人物和服装一致，让人物走向镜头"},{"type":"image_url","image_url":{"url":"https://example.com/character.jpg"},"role":"reference_image"}],"duration":5,"resolution":"720p","ratio":"16:9"}'
```

可以增加多个 `reference_image` 条目。已有供应商审核通过的素材，可把 URL 替换为 `asset://供应商素材ID`；平台不创建、审核、存储或列举素材。

### 3. 首尾帧控制

```bash
curl -sS -X POST 'http://localhost:3000/api/v3/contents/generations/tasks' \
  -H 'Authorization: Bearer YOUR_PLATFORM_KEY' \
  -H 'Content-Type: application/json' \
  --data-binary '{"model":"dreamina-seedance-2-0-260128","content":[{"type":"text","text":"从首帧平滑过渡到尾帧，保持主体一致"},{"type":"image_url","image_url":{"url":"https://example.com/first.jpg"},"role":"first_frame"},{"type":"image_url","image_url":{"url":"https://example.com/last.jpg"},"role":"last_frame"}],"duration":5,"resolution":"720p","return_last_frame":true}'
```

`first_frame` / `last_frame` 为方舟格式角色，本平台会保留；具体模型及供应商是否支持需要实测。供应商当前文档明确展示的是 `reference_image`。

### 4. 参考视频 / 视频内容改编

```bash
curl -sS -X POST 'http://localhost:3000/api/v3/contents/generations/tasks' \
  -H 'Authorization: Bearer YOUR_PLATFORM_KEY' \
  -H 'Content-Type: application/json' \
  --data-binary '{"model":"dreamina-seedance-2-0-260128","content":[{"type":"text","text":"参考视频的运镜和动作，生成相同节奏的赛博朋克场景"},{"type":"video_url","video_url":{"url":"https://example.com/reference.mp4"},"role":"reference_video"}],"duration":5,"resolution":"720p","ratio":"16:9"}'
```

### 5. 图片与音频联合参考

```bash
curl -sS -X POST 'http://localhost:3000/api/v3/contents/generations/tasks' \
  -H 'Authorization: Bearer YOUR_PLATFORM_KEY' \
  -H 'Content-Type: application/json' \
  --data-binary '{"model":"dreamina-seedance-2-0-260128","content":[{"type":"text","text":"让参考人物跟随音频节奏进行自然表演"},{"type":"image_url","image_url":{"url":"https://example.com/character.jpg"},"role":"reference_image"},{"type":"audio_url","audio_url":{"url":"https://example.com/reference.mp3"},"role":"reference_audio"}],"duration":5,"resolution":"720p","generate_audio":true}'
```

参考音频必须搭配图片或视频参考。只有音频的请求会在平台校验阶段返回 400。

### 6. 查询生成结果

创建响应的 `id` 是平台公开任务 ID，用它查询：

```bash
curl -sS 'http://localhost:3000/api/v3/contents/generations/tasks/task_REPLACE_WITH_RETURNED_ID' \
  -H 'Authorization: Bearer YOUR_PLATFORM_KEY'
```

状态为 `queued`、`running`、`succeeded`、`failed`。后台轮询沿用现有机制，通常约每 15 秒一轮，查询显示可能有延迟。成功时读 `content.video_url`，有尾帧时读 `content.last_frame_url`。两者都是供应商原始直链，平台不转存；注意上游链接有效期。

使用 `GET /v1/videos/{task_id}` 时，沿用平台 OpenAI 视频格式：`status=completed`、`video_url` / `metadata.url`、`metadata.last_frame_url`。客户只能查询本人的任务；方舟查询接口仅接受类型 54 的任务。

### 7. 草稿生成与草稿继续生成（上游支持时）

第一次创建任务时增加 `"draft": true`。查询成功后，用第一次返回的平台任务 ID 作为草稿引用：

```bash
curl -sS -X POST 'http://localhost:3000/api/v3/contents/generations/tasks' \
  -H 'Authorization: Bearer YOUR_PLATFORM_KEY' \
  -H 'Content-Type: application/json' \
  --data-binary '{"model":"dreamina-seedance-2-0-260128","content":[{"type":"draft_task","draft_task":{"id":"task_REPLACE_WITH_DRAFT_ID"}}],"duration":5,"resolution":"720p"}'
```

平台会校验任务属于当前客户、已经成功，且本次使用同一供应商渠道与同一上游账号，再将 ID 转换为供应商内部 ID。不要填写供应商内部任务 ID。多密钥渠道必须命中草稿原来的上游账号，否则返回明确错误；不会绕过管理员的密钥启停设置。供应商未在公开文档承诺草稿功能，请确认支持后再使用。

## 手动验收建议

先对四个模型分别进行一次 5 秒文生任务；再在支持的模型上测试图片、视频、音频参考和首尾帧。核对：

- 提交返回公开任务 ID，生成后拿到可播放的供应商链接。
- 使用日志、任务日志记录对应模型、渠道、平台任务 ID；请求失败有具体原因。
- 按 Token 收费时，实际返回的 usage 与结算日志一致；没有 usage 时先确认计价配置。
- 原有 OpenAI 异步模板和普通模型调用继续正常。

后台原有聊天模型“测试”按钮不能代替异步视频验收，应使用上面的任务接口。更新应用使用原有构建方式，例如 `docker compose up -d --build`，无需增加参数。

## 本轮供应商验证记录

2026-11-17 使用供应商临时 Key 直连完成两次 `dreamina-seedance-2-0-fast-260128` 任务，参数均为 4 秒、480p、16:9、无生成音频。第一次纯文生视频，第二次使用第一次结果的供应商链接作参考视频；没有下载或保存媒体文件。

| 项目 | 纯文生视频 | 有参考视频 |
| --- | --- | --- |
| 结果 | succeeded | succeeded |
| `usage.completion_tokens` | 40594 | 80770 |
| `usage.total_tokens` | 40594 | 80770 |
| 按报价的基础费用，未乘供应商分组/折扣 | $1.501978（37/M） | $1.77694（22/M） |

这两次确认了参考视频请求及真实用量字段；供应商实际账号扣款/分组折扣没有独立核验。上游仅返回分辨率、时长和 FPS，没有实际宽高。其余三个模型、多种分辨率、草稿/首尾帧及音频参考未开展收费实测；本地单元测试覆盖请求转换与计费分支。报告与文档不保存临时 Key 或带签名的媒体 URL。

## 四个模板的原始表达式

### dreamina-seedance-2-0-260128

```text
video("auto", 0, "", "", "", "720p", video_resolution == "480p" && video_has_reference == false ? tier("480p_no_video", c * 46) : video_resolution == "480p" && video_has_reference == true ? tier("480p_has_video", c * 28) : video_resolution == "720p" && video_has_reference == false ? tier("720p_no_video", c * 46) : video_resolution == "720p" && video_has_reference == true ? tier("720p_has_video", c * 28) : video_resolution == "1080p" && video_has_reference == false ? tier("1080p_no_video", c * 51) : video_resolution == "1080p" && video_has_reference == true ? tier("1080p_has_video", c * 31) : video_resolution == "4k" && video_has_reference == false ? tier("4k_no_video", c * 26) : video_resolution == "4k" && video_has_reference == true ? tier("4k_has_video", c * 16) : -1)
```

### dreamina-seedance-2-0-fast-260128

```text
video("auto", 0, "", "", "", "720p", video_resolution == "480p" && video_has_reference == false ? tier("480p_no_video", c * 37) : video_resolution == "480p" && video_has_reference == true ? tier("480p_has_video", c * 22) : video_resolution == "720p" && video_has_reference == false ? tier("720p_no_video", c * 37) : video_resolution == "720p" && video_has_reference == true ? tier("720p_has_video", c * 22) : video_resolution == "1080p" && video_has_reference == false ? tier("1080p_no_video", c * 37) : video_resolution == "1080p" && video_has_reference == true ? tier("1080p_has_video", c * 22) : video_resolution == "4k" && video_has_reference == false ? tier("4k_no_video", c * 37) : video_resolution == "4k" && video_has_reference == true ? tier("4k_has_video", c * 22) : -1)
```

### dreamina-seedance-2-0-mini-260615

```text
video("auto", 0, "", "", "", "720p", video_resolution == "480p" && video_has_reference == false ? tier("480p_no_video", c * 23) : video_resolution == "480p" && video_has_reference == true ? tier("480p_has_video", c * 14) : video_resolution == "720p" && video_has_reference == false ? tier("720p_no_video", c * 23) : video_resolution == "720p" && video_has_reference == true ? tier("720p_has_video", c * 14) : video_resolution == "1080p" && video_has_reference == false ? tier("1080p_no_video", c * 23) : video_resolution == "1080p" && video_has_reference == true ? tier("1080p_has_video", c * 14) : video_resolution == "4k" && video_has_reference == false ? tier("4k_no_video", c * 23) : video_resolution == "4k" && video_has_reference == true ? tier("4k_has_video", c * 14) : -1)
```

### dreamina-seedance-2-5-260628

```text
video("auto", 0, "", "", "", "720p", video_resolution == "480p" && video_has_reference == false ? tier("480p_no_video", c * 70) : video_resolution == "480p" && video_has_reference == true ? tier("480p_has_video", c * 42) : video_resolution == "720p" && video_has_reference == false ? tier("720p_no_video", c * 70) : video_resolution == "720p" && video_has_reference == true ? tier("720p_has_video", c * 42) : video_resolution == "1080p" && video_has_reference == false ? tier("1080p_no_video", c * 77) : video_resolution == "1080p" && video_has_reference == true ? tier("1080p_has_video", c * 46) : video_resolution == "4k" && video_has_reference == false ? tier("4k_no_video", c * 70) : video_resolution == "4k" && video_has_reference == true ? tier("4k_has_video", c * 42) : -1)
```
