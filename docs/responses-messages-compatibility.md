# Responses → Claude Messages 兼容

本功能在 QuantumNous/new-api 的 `codex/rc49` 分支中实现，默认关闭。客户端继续调用 `/v1/responses`，平台转发到供应商 `/v1/messages`，再把普通 JSON 或 SSE 流式结果转换回 Responses。渠道类型保留为 OpenAI 或 Claude，无需新增渠道类型、数据库结构和 Docker 参数。

2026-11-19 完整核对官方 main 后，转换核心改为直接引用官方 RelayKit，固定版本 `v0.3.8-0.20261118102139-3a407cc9b064`（提交 `3a407cc9b064fe79a4ffac4146b2690c465dc929`）。请求使用官方 `ConvertRequest`；返回使用 `ConvertResponse`；流式使用 `NewResponseStreamState`、`ConvertStreamResponseChunk`、`FinalizeStreamResponse` 以及官方 Claude Hosted Stream Bridge。删除上一版手工 namespace/function/custom 转换器，避免两套逻辑分叉。

仅启用策略的渠道/模型调用这套核心。既有 Chat、原生 Messages、DeepSeek 路由和账单结算继续走平台原有逻辑。RelayKit 的媒体解析接入平台现有文件加载器，继续执行 URL、大小及请求取消检查；库本身不会绕过平台直接下载。

## 后台配置

入口：系统设置 → 模型与路由 → 全局模型配置 → Responses → Messages 兼容。

配置保存在 `global.responses_to_messages_policy`，与现有兼容策略使用相同的渠道范围和模型正则结构：

```json
{
  "enabled": true,
  "all_channels": false,
  "channel_ids": [24],
  "model_patterns": ["^claude-.*$"]
}
```

- `enabled`：是否启用；空对象表示关闭。
- `all_channels`：所有支持类型的渠道均参与。为 false 时需提供渠道 ID 或渠道类型范围。
- `channel_ids`：平台渠道 ID。
- `channel_types`：可选，1 为 OpenAI，14 为 Claude。
- `model_patterns`：按客户调用的原始模型名匹配；参数适配按模型映射后的上游模型名执行。正则首尾空白会去除，非法正则不能保存。

仅支持 OpenAI、Claude 两种渠道。需要关闭全局及渠道的请求体透传。新策略与 Responses → Chat 同时命中时，Messages 优先。重试到其他渠道时会重新判断策略，恢复原始请求格式，避免沿用上一渠道的 URL 或转换状态。此策略不处理 `/v1/responses/compact`。

Base URL 使用供应商 API 根地址；上游需支持 `/v1/messages`。转发使用 `x-api-key`、`anthropic-version`，仍可使用已有请求头覆盖设置。

## Claude 参数规则

2026-11-18 对照官方文档确认：

| 模型 | 思考方式 | 关闭思考请求 | 强制工具 |
| --- | --- | --- | --- |
| Opus 5.5 | adaptive，`output_config.effort` 控制强度 | 返回明确 400，不能关闭；可用 low 降低强度 | 不支持 required/指定工具 |
| Sonnet 5.5 | adaptive，`output_config.effort` 控制强度 | 转为 between_tools，不伪装成彻底关闭 | 不支持 required/指定工具 |
| Haiku 5.5 | adaptive，`output_config.effort` 控制强度 | disabled | 支持强制工具 |
| Fable / Mythos 5.1 及后续 | adaptive | 不能关闭 | 不支持强制工具 |
| Opus 4.7 / 4.8 | adaptive | disabled | 启用思考时不支持强制工具 |
| Opus 4.6、Sonnet 4.6 | 优先映射到 adaptive | disabled | 启用思考时不支持强制工具 |
| 较旧模型 | 保留已有 enabled + budget_tokens 逻辑 | 保留既有行为 | 依模型能力 |

Responses 的 `reasoning.effort` 会转换成原生 `output_config.effort`。新 5.x 模型支持 low/medium/high/xhigh/max；旧模型按自身能力限制。minimal 对 adaptive 模型映射为 low。新模型移除不支持的 temperature/top_p/top_k；其他模型原有处理保留。带 -high/-xhigh/-max/-thinking 后缀时解析强度并移除后缀，已有保留后缀名单仍生效。

`max_output_tokens` 对应 `max_tokens`；显式的 0/false 继续保留，不用缺省值覆盖。`parallel_tool_calls=false` 对应 `disable_parallel_tool_use=true`。函数工具的 strict（包括显式 false）和参数 JSON Schema 保留。`text.format=json_schema` 对应 `output_config.format`，可以与 effort 同时存在；不会默默把不支持的格式降级为普通文本。

不支持的强制工具、思考模式和请求形状返回明确 400，避免把 required 静默改成 auto。新的助手预填充限制也会明确报错。

## 调用与工具回填

创建普通 Responses 请求：

```json
{
  "model": "claude-opus-5-5",
  "input": "请简短介绍你能做什么。",
  "reasoning": {"effort": "high"},
  "max_output_tokens": 512,
  "stream": false
}
```

请求头仍为 `Authorization: Bearer <平台调用令牌>`，不把供应商 Key 发给客户。

支持指令、文本、图片、PDF、文本文件、普通函数工具、并行工具调用与工具结果回填。文件 URL/base64 使用官方媒体映射并通过平台加载器获取；文本文件转换为原生文本 document，不再误作 image。工具结果中的文本、图片、文档数组保留原生 content blocks，不把图片 base64 串当成文本。Responses custom 工具由官方核心封装成原生函数的 `input: string`，结果还原为 custom_tool_call。自定义 grammar 通过工具说明提示上游，Claude 不具备 OpenAI 的原生 grammar 校验；普通函数和 custom 的事件遵循官方转换核心。

`input[].type=additional_tools` 会由官方核心提取为工具定义，包含 namespace 时一起展开。混合文本和工具的助手历史采用官方直接映射，保留工具调用 ID 和内容，不再经过旧 Chat 合并器。Codex 在流中断重试后留下的尾部助手文本按官方规则移除，避免被 Claude 当成不支持的 assistant prefill；此调整会写出转换诊断。

### Codex 的 namespace 工具

2026-11-19 对照 new-api 官方 main 提交 `3a407cc9b064fe79a4ffac4146b2690c465dc929` 的 RelayKit 实现补齐。namespace 是 function/custom 工具的容器，不是服务端搜索等 hosted tool。转换遵循官方的命名规则：

- Codex 默认的 `functions` 容器展开后保留工具名，返回调用也使用裸名、不附 namespace 字段。
- 其他容器，例如 `crm` 下的 `lookup`，转发为 `crm__lookup`，容器说明合并到工具说明；JSON、SSE 的工具项及最终 output 均还原成 `name: "lookup", namespace: "crm"`。
- 函数和 custom 工具的历史调用及指定工具的 tool_choice 使用相同映射；带签名的历史保持原生工具名一致，不改动原始思考签名。
- 不同容器允许存在同名工具。若展开后的名称发生冲突，返回明确 400，不静默删除工具；原生 Claude 工具名需满足 `^[a-zA-Z0-9_-]{1,128}$`，过长或非法名字在本地拒绝。

Codex 即使只发送 hello，也可能附带完整工具定义，因此旧转换器会在遇到 namespace 时提前返回 `convert_request_failed`，不会请求上游。修复后无需客户手动删除 tools 或调整 Codex 请求结构。

多轮工具调用需把前一次 Responses 的完整 output（包括 reasoning 项）与 function_call_output / custom_tool_call_output 一并放入下一次 input，保留原始调用 ID 和内容。

有签名的上游助手内容会作为兼容层 opaque envelope 放在 reasoning.encrypted_content 中；这不是新增加密功能。客户端应原样回填，平台还原原始思考签名和助手块，Anthropic 负责校验签名。未提供有效签名的上游思考只作为摘要输出，不伪造签名。签名不允许跨模型使用，助手内容被修改也会报错。这里不新增服务端对话缓存、媒体存储或共享密钥，多节点使用相同代码和配置即可处理 envelope。原生搜索的 provider-private 工具结果也通过同一 envelope 回填（可以不含 thinking），用于保留仅凭公开 web_search_call 无法重建的后续状态；回填的调用 ID 和搜索 action 会与原始内容核对。

Responses 的 web_search/web_search_preview 采用官方映射，转成原生 Claude 搜索工具；搜索上下文、域名和位置等控制按官方能力处理。普通 JSON 和 SSE 都保留 web_search_call 生命周期、完成状态与 URL 引用。Claude 专有结果字段无法逐个放入 Responses 标准字段，这类差异按官方诊断处理，并由 envelope 保留后续所需的私有结果。搜索由支持该能力的上游执行，平台不新增自己的搜索服务。

上游工具块中的 `caller: {"type":"direct"}` 表示默认的直接调用。固定版本的官方 Hosted Stream Bridge 对任何非空 caller 都会中止，因此接入层仅在供转换器使用的副本里去除 direct caller；原始流、私有回填内容和计费统计保持原有数据。程序化 caller（如 code_execution_*）不无条件降级为直接调用；这类执行链的来源信息不能用普通 Responses 搜索项准确表达时仍返回明确失败。

`external_web_access` 在 Claude 搜索工具中没有等价字段。采用官方默认 allow 转换方式，将该字段的损失记录为诊断并继续转发原生搜索工具，不删除搜索能力。传 true/false 都不会因为这个字段在转换阶段被拒绝；其中 false 原本表示 OpenAI 的缓存搜索模式，转换到 Claude 后不能保证只使用缓存。初版接入曾使用 safe 策略及二次诊断拒绝，导致 Codex 携带该字段时出现本地 400；此行为已修正，并增加包含 240 个工具的回归及模拟 HTTP 上游验证。

不支持 previous_response_id、conversation、存储的 prompt、context_management 等依赖服务端 Responses 状态的参数；完整历史应由客户端回填。这些限制官方转换器也存在。音频/视频以及 file_search、computer 等没有可靠 Claude 映射的 hosted tools，保留平台校验返回说明，避免静默丢掉客户要求的能力。除上述外部访问控制的官方兼容行为外，其他错误级转换诊断仍会拒绝请求。支持的映射由官方核心决定，不能把“四种协议之间有转换器”理解为所有协议特有功能都可无损转换。

## 响应、用量和日志

客户始终得到 Responses JSON 或 Responses SSE 事件。上游 JSON/流式的差异可缓冲或转换，缓存读取、5 分钟/1 小时缓存写入和输出 Token 沿用原生 Claude 用量计算；返回给客户的输入总量包含缓存，计费的原生非缓存输入保持独立，避免重复计费。

`pause_turn` 按官方规则返回 incomplete，不再伪装成 completed。搜索次数读取原生 usage.server_tool_use.web_search_requests，JSON 与 SSE 都送入既有 Claude 搜索费用配置；不同时按 OpenAI 和 Claude 两套价格重复计费。用量和搜索次数在写入计费上下文前校验非负整数及上限。内部 billing_usage 不作为客户端 Responses 用量字段输出。

定向回归覆盖 namespace、additional_tools、混合历史、Codex 重试、图片/文件工具结果、JSON/SSE 搜索及引用、搜索用量、pause_turn、思考/搜索私有状态回填、异常用量和策略隔离。测试使用本地模拟上游，不能替代供应商对具体模型和工具的真实支持验证。

错误日志会保留实际转换链，例如 `OpenAI Responses → Claude Messages`。路径仍显示客户端入口 `/v1/responses`，不把它冒充上游 URL。异常流不会伪造 completed，已输出失败事件后不会再拼接普通 JSON 错误。

默认关闭的策略不会改变其他模型的路由。生产多节点应统一更新兼容代码并同步策略，避免新旧节点对同一请求采用不同格式。上游对具体模型及工具的真实支持仍需上线前小量验证。

## 官方依据

- [new-api 官方 Responses → Messages 转换](https://github.com/QuantumNous/new-api/blob/3a407cc9b064fe79a4ffac4146b2690c465dc929/relaykit/relayconvert/internal/oai_responses/to_claude_messages_req.go)
- [new-api 官方 namespace 命名与返回规则](https://github.com/QuantumNous/new-api/blob/3a407cc9b064fe79a4ffac4146b2690c465dc929/relaykit/relayconvert/convmeta/meta.go)
- [OpenAI 官方 namespace 工具定义](https://github.com/openai/openai-python/blob/main/src/openai/types/responses/namespace_tool_param.py)
- [Claude 工具定义和工具名限制](https://platform.claude.com/docs/en/agents-and-tools/tool-use/implement-tool-use)

- [Opus 5.5 更新说明](https://platform.claude.com/docs/en/models/opus-5-5/whats-new-opus-5-5)
- [Sonnet 5.5 更新说明](https://platform.claude.com/docs/en/models/sonnet-5-5/whats-new-sonnet-5-5)
- [Haiku 5.5 迁移说明](https://platform.claude.com/docs/en/models/haiku-5-5/migration-guide)
- [Effort](https://platform.claude.com/docs/en/build-with-claude/effort)
- [结构化输出](https://platform.claude.com/docs/en/build-with-claude/structured-outputs)
