# Seedance 虚拟人像素材库 · Apifox 导入

导入 [素材库 OpenAPI JSON](openapi/seedance-assets-apifox.openapi.json)。文件有 10 个接口，目录为 `视频（Videos）/Seedance格式/虚拟人像素材库`，不会要求重新导入既有视频接口。[Seedance 视频接口 JSON](openapi/seedance-apifox.openapi.json) 已补充素材引用示例。

在 Apifox 选择平台环境，前置 URL 填平台根域名，不加 `/v1`。鉴权选 Bearer Token，填平台 API Key。接口调用须使用已开通素材库的 Seedance 模型。

## 从登记素材到生成视频

1. **建组**：`POST /v1/seedance/assets/CreateAssetGroup`，传 `{"model":"你的平台 Seedance 模型名","Name":"虚拟角色"}`，保存 `Result.Id`（`seedgroup_...`）。
2. **登记素材**：`POST /v1/seedance/assets/CreateAsset`，传 `GroupId`、公网可访问的媒体 `URL`、`AssetType`（`Image`、`Video` 或 `Audio`），可选 `Name`。保存 `Result.Id`（`seedasset_...`）。只登记媒体链接，不上传文件；请确保链接没有失效，素材也已获得合法授权。
3. **查询审核**：`POST /v1/seedance/assets/GetAsset`，传 `{"Id":"seedasset_..."}`。`Processing` 时每隔 10–15 秒查询；`Failed` 时停止；只有 `Active` 才能用于生成。列表显示最近一次查询保存的状态，实时状态以 `GetAsset` 为准。
4. **生成视频**：仍使用 `POST /api/v3/contents/generations/tasks`。在 `content` 的媒体项中使用 `asset://seedasset_...`，例如 `{"type":"image_url","image_url":{"url":"asset://seedasset_..."},"role":"reference_image"}`。音频和视频素材分别放在 `audio_url`、`video_url`。同一个视频任务应使用同一素材库内、适用于该模型的素材。提交后按原流程轮询视频任务。

素材库只支持 AIGC 虚拟人像和 `default` 项目。名称与描述是平台显示信息，修改不会更换素材或重新审核。删除素材组前请先清空组内素材；创建超时或结果未知时先查列表，不要自动重复提交。素材登记不等于视频生成，视频费用按平台模型广场和账单为准。
