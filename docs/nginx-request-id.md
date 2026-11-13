# Nginx 请求 ID 与 NewAPI 日志关联

Nginx 在每个 proxy_pass 所在的 location 加入：

```nginx
proxy_set_header wj-request-id $request_id;
```

现有配置中 /v1/、/v1beta/ 等生图任务路由、location / 三处均应加入。location 已有其他 proxy_set_header 时，不会单独继承 server 层同类配置。由网关覆盖客户端同名字段；多层代理约定哪一层生成 ID，后续层按约定转发，避免覆盖掉需要关联的外层 ID。

后端读取 wj-request-id，保留自己的 X-Oneapi-Request-Id，不把 Nginx ID 回显到客户响应。Nginx ID 只作诊断关联，不参与鉴权、分组、计费或幂等。缺失值为空；去除首尾空白，最多 128 个字符，支持字母、数字、下划线、连字符、点和冒号，无效值忽略，避免日志注入。

消费和错误记录写入现有 other JSON：

```json
{
  "admin_info": {
    "wj_request_id": "4de6ef5b89ef295d5af13db7ba9aeae7"
  }
}
```

管理员使用日志详情在“请求 ID”下方显示“Nginx 请求 ID”。普通用户、令牌查询和销售查询继续通过现有 admin_info 过滤，不返回该字段。SQL 和 ClickHouse 保持现有 other 列；不新增数据库列或 Redis 键。异步任务将提交时 ID 放入现有 private_data JSON，后续退款/差额账单的 other.admin_info 也保留该关联。

请求相关 INFO/ERR 和 GIN 日志末尾追加 `wj-request-id=...`；原有请求 ID、状态、路径顺序保留。无请求上下文或缺失头字段时值为空。后台异步任务日志在没有当前请求 ID 时使用提交任务的 Nginx ID。

部署后可直接关联：

```bash
docker logs new-api --since 30m 2>&1 | grep -F 'wj-request-id=4de6ef5b89ef295d5af13db7ba9aeae7'
```

Nginx access_log 中已有 $request_id 时，可以直接与该值匹配。必须确保后台不能绕过网关公开访问，或只把该字段视作不可信诊断标识。本次不改生产 Nginx 配置、不提交 Git、不改变 VERSION。
