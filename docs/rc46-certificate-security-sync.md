# rc.46 证书安全修复同步

在 `codex/rc45` 同步官方 [v1.0.0-rc.46](https://github.com/QuantumNous/new-api/releases/tag/v1.0.0-rc.46) 的 [PR #7942](https://github.com/QuantumNous/new-api/pull/7942)，修复官方公告中的 CVE-2026-111943。仅同步 Go 工具链及构建入口，保留当前分支业务代码和依赖版本。

## 修改范围

- `go.mod`：最低 Go 版本和 Heroku 构建版本改为 `1.26.10`。
- `Dockerfile`：后端构建镜像和最终镜像均改为官方 PR 使用的 `golang:1.26.10-alpine`，使用同一镜像摘要。
- `Dockerfile.dev`：后端构建镜像改为 `golang:1.26.10-alpine`。
- GitHub Release 和 Electron 构建：通过 `go-version-file: go.mod` 选择 Go 版本。

修复来自 Go 标准库的证书验证逻辑，会拒绝部分已不再可信的中间证书。没有在渠道适配器中另写证书黑名单，也没有更改代理、计费、ClickHouse 或协议转换逻辑。

## 部署与确认

使用现有 Docker Compose 构建并更新应用即可，无需新增配置参数或数据库迁移：

```bash
docker compose build --pull new-api
docker compose up -d --no-deps new-api
```

必须重新构建应用二进制；仅重启旧容器或替换运行镜像不能更新已经编译进程序的 Go 标准库。

源码构建需要 Go `1.26.10` 或更新的受支持版本。允许自动下载工具链的环境会由 `go.mod` 选择满足要求的版本；离线或设置 `GOTOOLCHAIN=local` 的环境需要先安装匹配版本。

可在构建机检查实际编译版本：

```bash
go version
go version -m ./new-api
```

`go version -m` 应显示 Go `1.26.10` 或更新版本。若在其他系统构建，请检查该系统生成的二进制文件。

如果上游 HTTPS 服务使用被此次修复拒绝的中间证书，连接会失败，应由该服务修复证书链。验证功能被显式跳过的连接不受证书验证修复保护。

## 本地验证

- `go version` 和实际生成的应用二进制构建信息均确认使用 `go1.26.10`；二进制按现有 Dockerfile 的 `GOEXPERIMENT=greenteagc` 构建成功，验证后已删除。
- `go build -mod=readonly ./...` 通过，现有依赖版本及 `go.sum` 未变。
- Go 标准库 `crypto/x509` 的 `TestGoVerify`、`TestSystemVerify` 通过，并确认所用工具链包含 `containsDistrustedSPKIHash` 证书链过滤逻辑。
- HTTP 转发、重定向、DeepSeek 适配与工具计费、费用统计、配额转换及受保护 HTTP 获取相关回归测试通过。
- 所有 Go 构建入口和 `git diff --check` 检查通过。

Docker Hub 镜像摘要查询因 TLS 握手超时未完成，尚未验证完整 Docker 镜像构建及生产上游连接。Dockerfile 版本和摘要采用官方 PR #7942 的值；未重建或重启现有容器。
