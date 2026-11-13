# Kimi K3.1 流式业务头与缓存参数兼容

## 核对材料

根据用户提供的 new-api-stream-header-dev-note.md 和 run_messages_responses_test.zip 检查当前 codex/rc49。

测试包包含 18 个样例：Chat、Responses、Messages 各覆盖流式/非流式，以及默认、5m、1h。包内模型为 kimi-k3，测试 kimi-k3.1-pro 时必须改模型名或确认映射。脚本只把 HTTP 2xx 判为成功，不校验响应头、缓存量或 TTL；每个请求会随机修改缓存键和正文前缀，因此主要用于观察缓存写入，不能单独验证读取命中或 1h 缓存保持。读取包内容用于分析，未直接执行包内脚本或发起付费测试。

## 已修复

- 公共 SSE 路径在写入正文前复制已返回的 Msh-Usage-Cache-Write-Tokens-5m、Msh-Usage-Cache-Write-Tokens-1h、Msh-Trace-Mode、Msh-Uid、X-Request-Id。
- 字符串 0 原样保留；上游缺失则不生成默认 0。同一请求多次复制幂等，切换上游时移除上一响应复制的业务头。
- 本地 X-Oneapi-Request-Id 保留；上游同名 ID 仍按现有逻辑记录在 context。业务头合并到已有 Access-Control-Expose-Headers，按不区分大小写去重。
- 不透传上游 CORS、Set-Cookie 或传输控制字段；Content-Type、Cache-Control、Connection、Transfer-Encoding 由 SSE 网关处理，移除 Content-Length 和 Content-Encoding。
- 等待上游响应头时不提前发送/Flush PING。上游头部可用后才准备 SSE 响应，流扫描器继续承担原有保活和超时处理。HTTP 头已经发送后无法再补业务头，因此外层代理/客户端等待时限必须足以覆盖上游响应头等待。
- Chat DTO 新增原样保存 prompt_cache_options；Chat/Responses 双向转换保留缓存参数和缓存键。
- Moonshot 类型的 K3 及后续模型在启用 Messages 转 Chat 时，将顶层 cache_control.type=ephemeral、ttl=5m/1h 映射为 prompt_cache_options.mode=implicit 及对应 ttl；原生 Messages 保留原请求。无参数时不补造，其他旧模型不额外注入该选项。

## 验证边界

使用实际 OaiStreamHandler、OaiResponsesStreamHandler 和 Messages 转换流处理路径复现：修复前业务头缺失，修复后保留原值，同时正文、usage、DONE/message_stop/completed 保持。使用真实本地 HTTP mock 验证响应头等待超过保活间隔时不提前提交空头；响应头可正确到达客户端。

验证：relay/channel、openai、moonshot、service、relayconvert 的完整测试通过；公共 relay/helper 测试因现有测试共享超时配置，以 -parallel 1 完整通过；主程序 go build 编译通过。未执行用户包内的 6 并发收费请求，未修改原 ZIP 或样例文件，临时编译产物已删除。

这次只补响应头透传和已确认的请求参数丢失。没有从头部伪造 usage，没有改变缓存 Token 计费规则，不代表供应商一定返回 Msh 头、支持原生 Responses/Messages 或实际维持 1h 缓存。外层 Nginx 仍可能覆盖同名 X-Request-Id，需对照真实供应商响应及网关配置。

VERSION 不变；不新增数据库或 Docker 参数，不提交 Git。
