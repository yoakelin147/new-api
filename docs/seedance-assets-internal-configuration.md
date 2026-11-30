# Seedance 素材库 · 内部运维配置（不对外）

本文仅供运维。不要导入 Apifox 或作为客户资料发布。客户说明与 OpenAPI 不包含渠道配置。

## 渠道配置（管理员）

选 **豆包视频（54）**，使用单 Key 渠道、填供应商根 Base URL，并授权模型和分组。在「请求路径重写」新增或编辑条件 `/v1/seedance/assets`。填写供应商文档中的相对路径，并在「素材查询请求方式」下拉框选择 GET 或 POST。已有重写规则请保留并合并，不要整段覆盖。

目标路径不限定供应商，尾斜杠原样发送：`/assets` 与 `/assets/` 都可保存，但供应商可能只接受其中一种。不填完整 URL 或查询参数。该选项只影响 `GetAsset` / `GetAssetGroup`：GET 把 `Id` 放在查询参数，不发送请求体；POST 把 `Id` 放在 JSON 请求体。创建和删除固定走 POST。选择默认值时，旧 `/seedance-gateway` 规则仍走 GET，其它路径走 POST。

| 供应商 | Base URL | 源路径 `/v1/seedance/assets` 的目标 | 素材查询 | 视频默认目标 |
| --- | --- | --- | --- | --- |
| 宇境 | `https://gate.yujingrealm.com` | `/seedance-gateway` | GET | `/api/v3/contents/generations/tasks`（根域名默认可用；老渠道保留已验证的配置） |
| K23 | `https://ai.k23.cn` | `/seedance/assets/`（保留尾斜杠） | POST | 加 `/seedance` 前缀：`/seedance/api/v3/contents/generations/tasks` |

K23 路径重写示例：

```json
[
  {"conditions":{"request_path":"/v1/seedance/assets"},"target_path":"/seedance/assets/","asset_query_method":"POST"},
  {"conditions":{"request_path":"/api/v3/contents/generations/tasks"},"target_path":"/seedance/api/v3/contents/generations/tasks"}
]
```

宇境将第一条的 `target_path` 换成 `/seedance-gateway`，`asset_query_method` 换成 `GET`；视频使用默认路径时不用第二条。把客户模型名映射到供应商真实模型名，例如 K23 文档里的 `doubao-seedance-2-5-260628`；不要假定两家模型名完全一致。原生路径重写对创建及轮询都生效。带素材的异步任务模板只能使用相对路径，不能覆盖主机或供应商鉴权头。

素材管理默认关闭，只有配置匹配规则的渠道才会被选中。开启后，该渠道的视频只接受平台管理的 `asset://seedasset_...`，防止直接访问共享上游账号的原始素材 ID；未开启的旧渠道保留现有透传行为。现有供应商直连素材不会自动迁移，客户需要重新登记已获授权素材。更换渠道 Key、地址或供应商协议会使旧素材绑定失效，不能自动迁移到新账号。

## 验证与上线

- 素材库操作不走平台的视频扣费流程；供应商是否对审核或存储收费需要用测试账号核对；建议先对单独的测试分组开放。视频生成继续按已有 Seedance 价格和结算规则。
- 改名和组描述只存在平台，不调用渠道商的更新接口。
- 新增 GORM 素材映射表，部署先由主节点运行迁移；表只存归属、上游 ID、供应商账号指纹和审核状态，不存素材文件、源 URL 或上游 Key。
- 宇境文档中的查询走 GET 且不带请求体；K23 查询走 POST。平台只代理当前用户的单项资源，不拉取供应商共享列表；流程已用本地模拟上游覆盖，不代表两家生产账号已真实联通。上线前各用一个测试渠道完成建组、提交、GetAsset 到 Active、生成、轮询和删除。不要在结果未知时重复创建。
- 参考：[宇境素材库](https://gate.yujingrealm.com/docs/assets-library)、[宇境视频任务](https://gate.yujingrealm.com/docs/video-tasks)、[K23 Seedance](https://docs.ai.k23.cn/zh/api/ai-model/%E8%A7%86%E9%A2%91-videos/%E7%81%AB%E5%B1%B1%E6%96%B9%E8%88%9F%E5%AE%98%E6%96%B9%E6%A0%BC%E5%BC%8F-v2/seedance2)。
