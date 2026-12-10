# rc52 定向同步

以本分支的 rc49 为基础，参考官方 v1.0.0-rc.52 的转发、计费和模型/任务改动。保留既有多分组/偏好渠道、Seedance 路径重写与异步模板，以及 Claude 渠道的 Responses → Messages 选择策略。不包含官方插件系统、模型广场排序或独立的 Pluginkit 模块。

- 转发：仅当请求模型在所有候选分组均未配置时返回 404；模型已配置而渠道不可用仍返回 503。转发前的本地参数错误不切渠道、不触发自动禁用。
- 计费：Gemini 无输出 usage 时用可测量的 PCM 时长估算输出；Claude 推理 token 不增加输出 token 总量。GPT 12 小时缓存写入以 `cc12h` 单独定价；没有该项时按标准写入价格的两倍计费。默认前端的定价界面和日志详情能区分缓存时长。
- Gemini / Vertex AI 聊天流式响应沿用官方 RelayKit 的累计用量合并逻辑，后续分片缺失的缓存读取量不会覆盖前面的已报值。客户端用量、使用日志与结算使用同一份缓存数，模型的缓存定价配置保持不变。
- Google Search Grounding：同步官方 `d10f11fff` 的计数规则，支持 Gemini 原生 `generateContent` / `streamGenerateContent` 和经 Gemini 转换的聊天请求（包括复用 Gemini 处理器的 Vertex）。按整次响应合并并去重非空网页／图片搜索查询，仅按回包披露的查询计费；Google 实际计费查询数可能更高，不能用本日志直接对账。Gemini 3 及更新模型默认每千次查询 14 美元（`google_search`）；Gemini 2.5、2.0、1.5 默认每千个触发搜索的请求 35 美元（`google_search_grounded_prompt`）。按映射后上游模型选择一种计费单位，工具价格仍可在「工具价格」中按平台模型名覆盖，包括设为 0。工具费随分组倍率结算，计入使用日志的 `tool_usage` 与现有网页搜索明细。平台不代算 Google 项目的免费额度。Google Maps 未纳入此次计费；原生请求可透传，返回的地点、来源或组件令牌不等于实际计费查询数。
- Gemini 工具调用：补齐官方 RC52（`04dfcbb71`）的 `streamFunctionCallArguments`、`functionCall.id`、`partialArgs` 和 `willContinue`。Gemini 原生渠道保留调用 ID；Vertex 在 `remove_function_response_id_enabled` 开启时按官方策略移除调用与结果两侧的 ID，不改函数名。开启请求体透传时不执行这一步。原生 SSE 分片原样返回；与 OpenAI 格式互转时先合并工具参数分片，后续工具结果按 ID 匹配，旧请求没有 ID 时按函数名和调用顺序匹配。模型定价与缓存计费规则不变。
- 任务：Volcengine 支持 Seedream 5.5 单图生成；海螺 MiniMax-H3-Max 和可灵 4.0 使用各自的新版提交/查询协议。渠道需配置模型与适用价格。可灵 4.0 文生视频新增 4:3/3:4。Sora 兼容的异步图片 JSON 请求在模板转换后应用渠道参数覆盖。
- 私有任务媒体：仅允许与显式配置的渠道基础 URL 同源的媒体请求使用私网传输；拒绝该请求的跨源重定向，不为其他媒体 URL 放宽 SSRF 校验。

原生渠道没有官方插件的完整使用量配置。Seedream 5.5 图层拆分、可灵 Omni、插件专用的请求格式与计费画像此次未移植。新增供应商路径应先用测试渠道核对鉴权、状态、媒体下载和实际代扣，再用于生产流量。
