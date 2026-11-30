# Seedance 客户接口文档与 Apifox 导入

导入文件：[seedance-apifox.openapi.json](openapi/seedance-apifox.openapi.json)。格式为 OpenAPI 3.0.1，只有以下两个接口。素材库单独导入 [seedance-assets-apifox.openapi.json](openapi/seedance-assets-apifox.openapi.json)，不会覆盖本文件中的视频接口。

```text
视频（Videos）
└─ Seedance格式
   ├─ POST 生成视频接口
   │  /api/v3/contents/generations/tasks
   └─ GET 获取视频接口
      /api/v3/contents/generations/tasks/{task_id}
```

## 导入步骤

1. 在现有 `ai-quickdesk` 项目、当前分支中打开“项目设置 → 导入数据 → OpenAPI/Swagger”。
2. 选择 `seedance-apifox.openapi.json` 文件，进入导入预览。
3. 文件中的 `x-apifox-folder` 使用 `视频（Videos）/Seedance格式`，用于创建或匹配该目录层级。预览中应只有“生成视频接口”和“获取视频接口”，避免选择导入到另一个“视频”目录下而造成重复嵌套。
4. 确认导入后，检查两个接口位于现有“视频（Videos）”目录下的“Seedance格式”。
5. 选择项目环境。前置 URL 填平台根域名，例如 `https://api.quickdeskai.com`，不附加 `/v1` 或 `/api/v3`。文件不写死 server，继续使用项目环境的前置 URL。
6. 在 Auth 的 Bearer Token 中填写平台 API Key；请求会自动带 `Authorization: Bearer ...`。不需要 `New-Api-User`。

OpenAPI 无法绑定现有目录的数字 ID；目录名称及 `x-apifox-folder` 是导入依据，最终以 Apifox 导入预览的目录位置为准。

## 客户调用流程

1. 在“生成视频接口”选择请求示例。文生视频无需素材；图片、首尾帧、视频参考及音频参考示例需替换真实素材链接。
2. 必填字段只有 `model`、`content`。`duration`、`resolution`、`ratio`、`generate_audio` 等可选字段均保留说明和示例值。
3. 发送生成请求，保存响应中的 `id`。这只是提交成功，不表示视频已经生成。
4. 在“获取视频接口”的 `task_id` 中填写该 `id`，使用同一用户的 API Key 查询。
5. 每隔 10～15 秒查询一次。`queued`、`running` 继续等待；`succeeded` 读取 `content.video_url`；`failed` 读取 `error` 并停止轮询。

请求示例由 Apifox 根据已选环境自动生成，不需要在文档里维护固定域名的长 cURL。

## 已包含的客户说明

- 四个当前 Seedance 模型名称示例，不将模型字段限制为四个型号。
- 文生视频、图片参考、首尾帧、视频参考、图片加音频参考五种完整 JSON 示例。
- 提交响应及排队、运行、成功、失败查询响应。
- 成功视频链接、可选尾帧链接、视频计费 Token 用量和实际规格字段。
- “有参考视频／无参考视频”的计价区别，提交预扣、最终按实际用量结算、多退少补。
- 视频 Token 用量不是金额，最终金额在模型价格页和费用统计／账单确认。
- 任务归属、平台 Key、媒体地址有效性、媒体链接有效期、当前不支持 callback_url 等边界。

文档根据当前本地路由、豆包视频适配器、任务渲染器及既有接入记录生成；本次不创建付费视频任务。
