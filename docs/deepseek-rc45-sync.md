# DeepSeek rc.45 功能同步说明

本次分支为 `codex/deepseek-v4.1-tools`，从 `codex/newapi_to_clickhouse` 的 `ca0d6066e` 创建。仅移植官方 [rc.45](https://github.com/QuantumNous/new-api/releases/tag/v1.0.0-rc.45) 中 [PR #7867](https://github.com/QuantumNous/new-api/pull/7867) 的 DeepSeek 功能，不合并 supplier-role、通知、限流、其他模型等改动，不提交 Git。

## 渠道配置

选择 **DeepSeek** 渠道，Base URL 默认 `https://api.deepseek.com`，填写 DeepSeek API Key。默认模型列表更新为：

- `deepseek-flash`（DeepSeek V4.1 Flash），以及 `-none`、`-low`、`-max` 后缀。
- `deepseek-v4-pro`，以及相同三个后缀。
- `deepseek-search`、`deepseek-fetch`，分别代表 Search 和 Fetch 接口的路由及账单项目。

已有渠道配置不会自动改写，使用两个新接口需要把对应路由模型加入渠道和令牌的模型授权。原 `deepseek-v4-flash`、`deepseek-v4-flash-vision-exp` 按 DeepSeek 官方兼容别名继续识别和计价；不自动删除旧渠道中的其他模型。模型广场能展示工具对应的独立路径。

## 模型与思考控制

Chat、Messages、Responses 三种格式均支持 `deepseek-flash-low`、`deepseek-flash@thinking:off`、`deepseek-v4-pro@effort:max` 等写法。`@thinking` 支持 `on`、`off`、`adaptive` 或非负整数预算；`@effort` 支持 `none/minimal/low/medium/high/xhigh/max`。预算不直接传给 DeepSeek，按官方规则映射为 effort；超过 int32 或格式错误返回 400。未配置控制时保留客户端原有字段。

优先级：显式 `@effort` 高于 `@thinking`，显式修饰符高于 `-none/-low/-max` 和客户端已有的对应字段。Chat 使用 `thinking.type` 和 `reasoning_effort`；Messages 使用 `thinking.type`、`output_config.effort`，保留其他 output_config 字段；Responses 使用 `reasoning.effort`。关闭思考记录 `none`，未指定强度的思考记录 `high`；`minimal` 实际映射为 `low`，`medium/xhigh` 实际映射为 `high`。不会套用 Claude 的预算、采样参数规则。

渠道按完整模型名优先匹配，未配置完整名称时回退到 DeepSeek 基础模型。开启或关闭内存缓存均支持修饰符。已有 Responses → Chat 配置继续生效，转换后的请求走同一 DeepSeek 思考适配。

## Search / Fetch 调用

两个接口均为 POST，复用现有平台令牌认证、分组、渠道分发、参数覆盖、代理及请求路径重写，不新增中间件。支持 DeepSeek 渠道；OpenAI 类型渠道也可以用于对接支持相同路径的聚合上游。接口本身只负责转发，不在 NewAPI 本机下载用户指定网页。

```bash
curl -sS -X POST 'https://YOUR_NEWAPI_DOMAIN/v1/tools/search' \
  -H 'Authorization: Bearer YOUR_PLATFORM_TOKEN' \
  -H 'Content-Type: application/json' \
  --data-binary '{"query":"DeepSeek V4.1 Flash","count":10,"need_content":false}'

curl -sS -X POST 'https://YOUR_NEWAPI_DOMAIN/v1/tools/fetch' \
  -H 'Authorization: Bearer YOUR_PLATFORM_TOKEN' \
  -H 'Content-Type: application/json' \
  --data-binary '{"url":"https://api-docs.deepseek.com/"}'
```

Search：`query` 必填，1～128 个 Unicode 字符且非全空白；`count` 可选 1～50，默认 10；`ori_question` 可选，1～128 字符或 null；`localization` 可选本地化 IP 字符串；`need_content` 可选布尔值，默认 false。Fetch：`url` 必填，最长 8192 字符，HTTP/HTTPS 且包含 host，不能含用户名密码。这些业务字段由 DeepSeek 官方校验，NewAPI 检查有效 JSON 对象并原样转发，包括未知字段与显式零/false。

请求不需要 `model`。即使客户额外填写 model，分发与收费仍分别固定为 `deepseek-search` 和 `deepseek-fetch`，不会绕过按次收费；原始字段仍转发给上游。成功响应内容原样返回。上游非 2xx 经过现有错误及状态码映射流程，400/500 不记成功消费。

## 价格、结算和日志

管理员已有的计费模式、表达式、按次价格、倍率优先；新默认价格不会覆盖已有设置。没有自定义价格时，Flash/V4 Pro 使用官方 PR 的北京时间工作日高峰/空闲表达式，单位 USD/百万 token：

| 模型 | 高峰未命中输入 | 高峰缓存读取 | 高峰输出 | 空闲价格 |
| --- | ---: | ---: | ---: | --- |
| Flash | 0.30 | 0.006 | 1.20 | 高峰的一半 |
| V4 Pro | 1.32 | 0.044 | 3.96 | 高峰的一半 |

高峰：周一至周五 09:00～12:00、14:00～18:00，时区 Asia/Shanghai。复用项目冻结请求开始时间的表达式机制，跨时段请求不重新换价。内置表达式不能识别中国法定节假日，节假日的优惠需要管理员调整。

独立 Search/Fetch 默认 **$0.75/1000 次**，即每次 $0.00075；倍率 1、每单位 500000 quota 时为 **375 quota/次**。Search 仅非空 results 数组收费；Fetch 仅非空字符串 content 收费。空结果退还预扣，不写成功消费日志。两个接口没有 token 用量，但有效调用仍正常更新费用、请求次数和渠道消费并记录日志。

由于当前项目尚无 rc.45 的 `fixed()` 表达式体系，两个独立工具接口复用现有 **按次模型价格**，而不是移植整个计费引擎。管理员在原按次价格配置中调整这两个模型即可。

DeepSeek 原生 Messages/Responses 中的服务端工具按 `deepseek_search`、`deepseek_fetch` 统计。Messages 以 server_tool_use 的累计 usage 替换内容块计数；Responses 区分 Search 与 open_page/Fetch，失败项不计费，完整 output 替换流式累计，事件 ID 防止重复计费。计价跟随 DeepSeek 渠道，客户端映射为 Claude/GPT 名称也不会收取 OpenAI/Claude 搜索价。

服务端工具默认价同样为 $0.75/1000 次，可在工具价格设置中自定义。消费日志的 `other.tool_usage` 保存工具名称、call_count、price（USD/1000 次），前端日志详情显示分别使用的次数和单价。独立接口记录在 deepseek-search/deepseek-fetch 模型名下，token 为 0。继续通过原有日志入口写入 ClickHouse 或 SQL 故障备用库，无新表或字段迁移。

**上线前确认**：截至 2026-10-19，[DeepSeek 官方价格页](https://api-docs.deepseek.com/quick_start/pricing) 说明 Claude Code/Codex 等服务端 Search/Fetch 于北京时间 2026-11-01 00:00 开始收费；rc.45 已默认收费，本次跟随 rc.45。若希望在此之前不收取，可把工具价格 `deepseek_search/deepseek_fetch` 暂设为 0；独立 API 的 deepseek-search/deepseek-fetch 按次价不受这个工具价格设置影响。

参考：[Search](https://api-docs.deepseek.com/zh-cn/api/search)、[Fetch](https://api-docs.deepseek.com/zh-cn/api/fetch)、[更新日志](https://api-docs.deepseek.com/zh-cn/updates/)。

## 验证边界

### OpenAI 渠道工具兼容

OpenAI 类型的渠道高级设置新增 **DeepSeek 工具兼容**，字段 `setting.deepseek_tool_compatibility`，默认 false。仅当开关开启、渠道类型是 OpenAI（1）、模型映射后的上游名以 `deepseek-` 开头时，启用 DeepSeek Search/Fetch 统计与计费。判断跟随上游实际模型：客户别名映射到 DeepSeek 时生效；DeepSeek 别名映射到 GPT 时不生效。同一渠道 GPT/Claude/Gemini 等其他模型保留原有请求转换、工具价格和 token 计费。开关只控制工具兼容，不自动改动模型价格、推理参数，也不自动增加搜索工具。

原生 Responses 和 Responses → Chat/其他客户格式的响应转换均在转换前观察实际工具调用；非流式、流式、缓存流式响应均保留工具计数，失败工具不计费，事件 ID 和最终 usage 覆盖防止重复。跨渠道重试时清空前一渠道工具状态。DeepSeek 官方渠道复用同一个统计入口，行为保持原有专属计费。

Responses 请求带 web_search/web_search_preview 且命中 Responses → Chat 时，DeepSeek 工具兼容返回 400，明确要求关闭该模型的转换策略、保留原生 Responses。这样避免函数工具转换静默丢弃服务端搜索。普通无搜索对话继续使用既有转换。DeepSeek 类型的 Responses → Chat 路径选择也已修正，Chat 请求体发往 Chat 路径。

渠道路径重写可选项增加 `/v1/tools/search`、`/v1/tools/fetch`，可指向第三方等价接口，不配置仍走默认路径。独立接口继续按 deepseek-search/deepseek-fetch 模型价格计费，与开关无关。第三方必须返回兼容的结果/工具结构；本轮不支持任意厂商 JSON 字段映射。DeepSeek Flash 不支持官方 Responses 的内置 web_search，需用 V4 Pro；独立 Search/Fetch API 不要求 Flash/Pro 模型名。

此次增量验证：OpenAI 开关默认关闭、DeepSeek 模型启用、GPT/Claude 不启用、双向模型映射隔离、其他渠道不启用、跨渠道重试清理、原生/转换后的 Responses 非流式及流式统计、重复事件去重、400 转换冲突提示、工具路径重写均通过。前端表单创建/编辑保存自检、类型检查、ESLint、构建通过；独立浏览器预览确认中文开关和两个工具路径选项。原有创建渠道界面存在 p 内嵌 div 的控制台提示，此次新增开关未使用该结构，未混入无关样式修复。预览服务关闭，临时脚本删除，无真实上游调用或现有容器重建。

使用内存 SQLite 与模拟 HTTP 上游验证有效结果收费、空结果退款、400/500 不收成功费用、原始请求体保留、路由 model 防绕过、SQL 消费日志写入、思考适配、时间边界、工具去重、管理员价格优先。独立 Postman Simulation 另行验证五个成功/空结果/错误场景，模拟历史不上传云端。Go 编译、相关包回归、前端类型/lint/构建完成后清理模拟服务与临时脚本。

现有 relay/helper 流式测试默认并行运行时曾出现全局 StreamingTimeout 被并行测试恢复为 0 的 panic，单独串行运行 `go test ./relay/helper -parallel 1 -count=1` 通过；原基线快照另一次默认并行运行也通过，因此该失败具有时序性。对应生产/测试源文件本轮均未改动，此处不引入无关修复。

扩大相关包回归时另有三条 Claude 附件转换测试失败：IgnoresUnsupportedFileContent、SupportsPDFFileContent、ConvertsTextFileContentToText。已在 `ca0d6066e` 原始基线快照复跑，同样三条失败，确认属于已有问题；不将附件转换修复混入此次 DeepSeek 同步。DeepSeek 新增测试、相关工具及 Responses 转发回归、其余相关包、Go 编译和前端类型/lint/构建均通过，不能据此声称整个项目全部测试通过。

实际 DeepSeek 账号调用、生产 ClickHouse/MySQL/PostgreSQL、真实钱包/订阅联调未在本轮执行，现有容器未重建。新增回归测试保留在源码中；临时模拟配置和脚本只放在忽略目录 `.local-tests`，不纳入 Git。
