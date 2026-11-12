# rc49 上游熔断前置阶段修复

生产日志显示同一请求的多次 HTTPS 读取等待分别达到十几分钟；TCP 读取超时被统一写成“300 秒熔断”。原实现对流式请求只设置 ResponseHeaderTimeout，该计时器在请求发送完成后开始，不能覆盖建连、TLS 和请求发送。

## 官方源码核对

截至 2026-11-12，核对官方 main：`be5e3153d9734ac0a24220d0694fc3fad2f208d3`。

- [官方 HTTP 客户端](https://github.com/QuantumNous/new-api/blob/be5e3153d9734ac0a24220d0694fc3fad2f208d3/service/http_client.go)：继承 http.DefaultTransport 的 30 秒 TCP 拨号、10 秒 TLS 握手超时；SOCKS 使用 proxy.ContextDialer。
- [官方 #6949](https://github.com/QuantumNous/new-api/commit/b518d0033b670f5518b8a2f1cf8ea0142a9d1b8d)：为等待响应头增加超时，防止无限等待造成连接/内存堆积。官方默认 1800 秒，且明确不限制响应头后的流总时长。
- [官方请求代码](https://github.com/QuantumNous/new-api/blob/be5e3153d9734ac0a24220d0694fc3fad2f208d3/relay/channel/api_request.go)：没有本项目的后台上游熔断配置及 300 秒完整前置阶段计时实现。

本次结合官方客户端基础措施，使用本项目已有后台熔断配置补足前置阶段。不移植新的 HTTP/2 策略界面或要求新增 Docker 环境参数。

## 当前行为

1. 开启熔断时，每次流式网络尝试从发起到拿到完整成功响应头共用一个可取消计时器（使用已配置的 timeout_seconds，生产为 300 秒）。该时限覆盖 DNS、连接等待、TLS、请求写入、等待响应头。
2. 收到 HTTP 200 响应头后停止这个计时器及前置客户端取消监听，后续流仍使用现有空闲超时与使用量结算逻辑；正常长流不会被这个前置计时器截断。
3. 前置等待期间客户端取消会取消上游、禁止继续重试；熔断关闭时保留原有行为。错误状态的响应体不进入流扫描器，因此保留前置计时器，避免 io.ReadAll 无限等待。
4. 响应关闭先取消请求，再关闭底层响应体及清理此请求的独立 Transport，解除阻塞读写/未完成拨号。继承官方 TCP/TLS 超时；原代理字段、证书验证设置、连接池参数保持可用。
5. 错误日志增加 phase、elapsed、breaker_limit。真正的前置计时到期与普通网络超时使用不同文案；仍沿用 599/channel_upstream_timeout 的重试分类。关闭熔断后重试开关时，计时到期标记 SkipRetry。
6. 300 秒是每次网络尝试前置阶段的上限，不是整个重试链或整个流的总时限。TLS 和 TCP 基础超时可能更早终止；日志写入、收尾和下一次尝试仍计入页面累计耗时。

## 验证及部署

本地回归使用 1 秒阈值、模拟上游，验证 TLS 不回应、请求写入不前进、拨号等待、错误体不结束、取消、HTTP/1.1 与 HTTP/2 响应头后长流/结算生命周期、真实网络超时文案和关闭重试。TLS 测试在修复前失败，并在修复后确认连接实际关闭。`go test ./relay/channel ./service` 完整通过，主程序 `go build` 编译通过。临时编译产物已删除。

VERSION：`1.4.2-rc49`。不新增数据库字段、Redis 键或 Docker Compose 参数。重新构建镜像后各节点均需升级；旧节点保留原缺口。未在生产或付费上游发起测试。

参考 Go 文档：[context.AfterFunc](https://pkg.go.dev/context#AfterFunc)、[httptrace.ClientTrace](https://pkg.go.dev/net/http/httptrace#ClientTrace)、[Transport](https://pkg.go.dev/net/http#Transport)。
