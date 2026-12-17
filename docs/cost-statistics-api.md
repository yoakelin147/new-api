# 客户消费账单 API

适用于 `codex/rc49`。接口返回费用统计 XLSX 对应的账单字段：实际费用、折扣前原价、分组倍率、历史单价、Token 用量及异步视频计费信息。金额取自平台扣费和退款记录，包含 Token 和工具附加费，不重新根据单价计算，也不向客户返回 quota。

## 调用与认证

```bash
curl -sS --get 'https://YOUR_NEWAPI_DOMAIN/api/cost_statistics/token' \
  -H 'Authorization: Bearer YOUR_PERSONAL_ACCESS_TOKEN' \
  --data-urlencode 'period=month' \
  --data-urlencode 'type=all' \
  --data-urlencode 'p=1' \
  --data-urlencode 'page_size=20'
```

兼容 curl 7，可直接导入 Postman。令牌来自 **个人资料 → 访问令牌**，不是模型调用 Key 或上游 Key。新访问令牌生成后旧值失效。不要求 New-Api-User；如果提供，必须与访问令牌用户 ID 一致。Cookie 不替代访问令牌。用户禁用/删除后不能调用；管理员也只能查自己的账单。

## 查询参数

所有参数可选，访问令牌必填。

| 参数 | 默认/范围 | 含义 |
| --- | --- | --- |
| period | today；yesterday、week、month、last_month、custom | 今天、昨天、本周、本月、上月、自定义区间；本周从周一开始 |
| granularity | day；month | 账单聚合粒度：按日或按月，未传默认 day；与 period 时间范围独立 |
| start_timestamp | custom 必填 | Unix 秒，正整数，含边界 |
| end_timestamp | custom 必填 | Unix 秒，不早于开始时间，含边界，区间最多 31×24 小时 |
| type | all；consume、refund | 全部、消费、退款，不包含错误或审计日志 |
| model_name | 不限制 | 复用页面模型搜索，至少 2 字符时包含匹配 |
| token_name | 不限制 | 模型调用令牌名称，不是个人访问令牌内容 |
| group | 不限制 | 请求分组名称 |
| p | 1 | 正整数页码 |
| page_size | 站点默认（默认10） | 1～100，兼容 ps、size |
| export | false | true 返回筛选下全部聚合账单 JSON 行，仍限流；不直接下载 XLSX |

预设时间和日期分桶按 NewAPI 服务器时区，与页面后端一致；北京时间部署统一使用 Asia/Shanghai。不接受 user_id、username、channel，防止客户指定其他用户或管理渠道。

查询北京时间 2026-10-21 全天并返回全部行：

```bash
curl -sS --get 'https://YOUR_NEWAPI_DOMAIN/api/cost_statistics/token' \
  -H 'Authorization: Bearer YOUR_PERSONAL_ACCESS_TOKEN' \
  --data-urlencode 'period=custom' \
  --data-urlencode 'start_timestamp=1792512000' \
  --data-urlencode 'end_timestamp=1792598399' \
  --data-urlencode 'model_name=deepseek' \
  --data-urlencode 'token_name=客户业务令牌' \
  --data-urlencode 'group=default' \
  --data-urlencode 'export=true'
```

## 返回示例

以下记录为 1000 输入、200 输出 Token，单价 $1.32/M、$3.96/M，分组倍率 1，实际费用 $0.002112。

```json
{
  "success": true,
  "message": "",
  "data": {
    "page": 1,
    "page_size": 20,
    "total": 1,
    "currency": "USD",
    "currency_symbol": "$",
    "unit_price_currency": "USD",
    "items": [{
      "date": "2026-10-21",
      "type": "consume",
      "model": "deepseek-v4-pro",
      "token_name": "客户业务令牌",
      "api_key_masked": "sk-***",
      "group": "default",
      "username": "customer",
      "request_count": 1,
      "billing_mode": "tiered_expr",
      "matched_tier": "peak",
      "prompt_tokens": 1000,
      "input_tokens": 1000,
      "input_unit_price": 1.32,
      "completion_tokens": 200,
      "output_unit_price": 3.96,
      "cache_read_tokens": 0,
      "cache_read_unit_price": 0.044,
      "cache_write_tokens": 0,
      "cache_write_unit_price": null,
      "cache_write_1h_tokens": 0,
      "cache_write_1h_unit_price": null,
      "fixed_unit_price": null,
      "group_ratio": 1,
      "cost": 0.002112,
      "original_cost": 0.002112
    }],
    "summary": {
      "cost": 0.002112,
      "request_count": 1,
      "prompt_tokens": 1000,
      "completion_tokens": 200,
      "total_tokens": 1200
    },
    "period": "custom",
    "start_timestamp": 1792512000,
    "end_timestamp": 1792598399
  }
}
```

## XLSX 字段对应

XLSX 导出按本次筛选的全部记录（不只当前页）决定列：没有视频计费记录时，数据表隐藏 7 个视频专属列，说明表也省略视频说明。存在视频预扣、结算、退款或待核对记录时保留这些列，普通记录对应的单元格留空。没有参考视频的文生视频也计入判断。JSON 接口字段保持不变。

| API 字段 | XLSX 列与含义 |
| --- | --- |
| date | 日期 YYYY-MM-DD |
| type | 类型：consume=消耗，refund=退款 |
| model | 模型 |
| token_name | 调用令牌名称 |
| api_key_masked | API Key 脱敏，不返回完整 Key |
| group | 分组 |
| username | 本人用户 |
| request_count | 请求数 |
| billing_mode | ratio=按量倍率、per_call=按次计费、tiered_expr=动态计费；已有其他模式值保留 |
| matched_tier | 匹配阶梯 |
| prompt_tokens | 提示词 Token，上游口径 |
| input_tokens | 输入 Token（不含缓存），复用页面统计 |
| input_unit_price | 提示词单价，USD/百万 Token |
| completion_tokens | 补全 Token |
| output_unit_price | 补全单价，USD/百万 Token |
| cache_read_tokens | 缓存读取 Token |
| cache_read_unit_price | 缓存读取单价，USD/百万 Token |
| cache_write_tokens | 通用/5m 缓存写入 Token |
| cache_write_unit_price | 通用/5m 缓存写入单价，USD/百万 Token |
| cache_write_1h_tokens | 1h 缓存写入 Token |
| cache_write_1h_unit_price | 1h 缓存写入单价，USD/百万 Token |
| fixed_unit_price | 固定单价，USD/次 |
| group_ratio | 分组倍率，无有效值为 null |
| cost | 平台已实际结算费用；消费为正，退款为负，包含工具等附加费 |
| original_cost | 原价=费用÷分组倍率；倍率0/缺失时为费用，与导出一致 |
| billing_phase | 视频计费阶段：precharge=预扣，settlement=结算，refund=失败退款，unresolved=待核对；普通请求为空 |
| video_resolution | 视频分辨率；普通请求为空 |
| video_has_reference | 是否有参考视频；普通请求为 null |
| video_estimated_tokens | 预估视频 Token，仅在预扣行汇总，其他阶段为 0，避免重复累加 |
| video_tokens | 实际视频 Token，仅在已完成结算行汇总，与 completion_tokens 为同一用量，不要相加 |
| video_settlement_count | 完成结算的视频任务数；结算行 request_count=0，防止重复统计发起请求 |

视频单价复用 `output_unit_price`（USD/百万视频 Token），对应 XLSX 的“视频单价 ($/1M)”列。视频预扣行 `cost` 是预扣金额，结算行 `cost` 仅是补扣或退款差额，失败退款行为退还的预扣。查询范围同时包含预扣和后续调整时，净费用为任务最终费用。跨日/月结算、仅筛选消费或退款时，结果仅代表该范围和类型内的资金变动；不可用结算行费用直接除以实际 Token 来推算单价。各阶段、视频分辨率、参考视频状态及历史名称/价格/倍率独立聚合。

新增视频字段直接从已有日志 `other.video_token_billing` 读取，SQL 与 ClickHouse 共用聚合代码，无需迁移表结构；历史日志未保存视频元数据时无法补齐这些字段。XLSX 的请求数和 Token 采用整数格式，价格及金额保留小数精度。

单价或倍率为0/不存在时使用 null，对应 XLSX 空单元格，不表示新费用。金额最多保留12位小数，保留微额消费。客户直接使用 cost，无需换算平台内部额度。

currency/currency_symbol 表示费用、原价、汇总金额的币种：USD 为美元，CNY 按平台汇率换算，CUSTOM 按平台自定义符号和汇率换算。平台为 TOKENS 展示时，账单接口仍返回 USD 金额。unit_price_currency 固定 USD，与 XLSX 历史美元单价一致。

summary.cost 为整个筛选结果的消费减退款净金额，不是当前页合计。total 是聚合账单行数；同日同模型/令牌/分组的历史价格档或倍率不同会保留多行。账单不是逐条聊天请求原文，不返回管理渠道或内部模型倍率。

按月查询示例：`/api/cost_statistics/token?period=month&granularity=month&p=1&page_size=100`。`period=month` 表示查询本月时间范围，`granularity=month` 才表示把范围内记录按月归并。响应 `data.granularity` 返回实际粒度；`date` 在 day 下为 YYYY-MM-DD，在 month 下为 YYYY-MM。月聚合仍按日志中的 Key ID、历史 Key 名称、脱敏标识、分组、历史倍率、模型单价及价格阶梯区分账单行；Key 改名或倍率改动后的记录不合并，也不使用当前 Key 名称覆盖历史。消费和退款分别成行，summary 保留净金额。所有查询/导出使用同一粒度，原有 31 天自定义区间与调用限流不变。

X-Log-Source 为 clickhouse 或 sql。备用 SQL 可能不包含 ClickHouse 完整历史，接口与页面使用相同灾备逻辑。Cache-Control 禁止缓存用户账单。

## 管理员调用审计

每次调用写入现有日志库，类型为 **管理日志（3）**。管理员在 **使用日志 → 管理类型** 中查找内容“查询费用账单 API”，可按用户筛选。记录请求 ID、调用人、IP、时间、方法、状态、业务成败、耗时和筛选条件。成功、400参数错误、401/403鉴权失败、429限流、503不可用均记录。

鉴权失败无法确定用户时 ID 为0，不伪造归属。筛选字段为白名单，单值最多256字节；不记录 Authorization、完整个人访问令牌或返回账单内容。结构化信息位于 other.audit_info，仅管理员可见。审计日志不参与消费统计、不增加费用。既有全站 API 限流在专属审计之前执行，其提前拒绝的请求仍按全站日志规则处理。

## 限流与错误

每用户滚动60秒最多10次，查询和export共用计数，换IP或重新生成个人令牌不能重置。共享Redis时跨节点原子计数，无Redis时按单进程计数。超限返回429与Retry-After秒数；无Redis保守返回60，Redis返回剩余窗口。Redis故障返回503，不转为每节点独立放行。已有全站API限流继续生效。

| HTTP状态 | 含义 |
| --- | --- |
| 200 | 检查success，现有统计业务错误仍可为success=false |
| 400 | 参数无效或指定了其他用户/渠道 |
| 401 | 个人访问令牌缺少/无效或New-Api-User不匹配 |
| 403 | 用户禁用 |
| 429 | 按Retry-After等待 |
| 503 | 鉴权数据库或Redis限流暂不可用 |

响应包含 X-RateLimit-Limit:10 和 X-RateLimit-Window:60。OpenAPI 位于 docs/openapi/api.json。页面 /api/cost_statistics/self 保留原有结构，账单格式与新限流仅应用 /token。
