# 代理商子账号体系待办

## 代理商客户操作使用日志（2026-08-21）

- [x] 审计日志显式用户名能力和 action 模板
- [x] 客户生命周期操作日志
- [x] Token 与额度操作日志
- [x] 定向回归测试、Go vet 与 TypeScript/差异检查

## 代理商客户日志与账单（2026-08-21）

- [x] 增加代理商客户选项、日志、日志统计和费用统计接口。
- [x] 增加客户归属隔离、空范围和敏感字段脱敏测试。
- [x] 使用日志页面支持代理商查看全部或指定客户。
- [x] 费用统计页面支持代理商客户筛选和 XLSX 账单导出。
- [ ] 补齐六种语言并完成 Go/TypeScript/ESLint/生产构建验证。

## 管理员代理商客户管理补充（2026-08-21）

- [x] 新增管理员代理商客户查询/详情/编辑/删除 API。
- [x] 增加归属隔离、字段防篡改和余额删除约束测试。
- [x] 代理商管理页增加客户列表侧边栏，支持搜索、筛选和分页。
- [x] 全局用户列表增加所属代理商显示。
- [x] 完成后端定向测试、前端类型检查、构建和差异检查。

## Phase 1: 身份与权限

- [x] 新增代理商角色、`agent_id` 和倍率字段，并更新用户缓存/角色校验。
- [x] 新增代理商权限与归属查询模块。
- [x] 新增管理员代理商管理接口和测试。

## Checkpoint 1

- [x] 认证/用户/模型/Token 定向测试通过。

## Phase 2: 客户管理

- [x] 实现代理商客户 CRUD、状态和 Token 作用域接口。
- [x] 增加越权和请求体 `agent_id` 篡改测试。

## Checkpoint 2

- [x] 管理员、代理商、普通用户 API 权限矩阵通过。

## Phase 3: 额度

- [x] 新增额度流水模型和迁移。
- [x] 实现代理商充值、客户分配/回收、并发与幂等测试。

## Phase 4: 分组倍率与统计

- [x] 实现代理商/客户逐分组绝对倍率、成本下限校验和现有价格计算接入。
- [x] 创建代理商时继承平台分组倍率，创建客户时继承代理商分组倍率。
- [x] 管理员提高分组成本时事务化抬高低于成本的已有客户倍率。
- [x] 隐藏分组仅允许管理员显式授权，并贯穿客户、Token、分组列表和计费校验。
- [x] 代理商定价列表增加分页与页面滚动，分组摘要收敛展示，编辑改为可搜索滚动侧边栏。
- [x] 实现代理商日/月/模型统计接口。

## Phase 5: 前端

- [x] 将代理商账号创建统一并入用户管理，增加独立代理商角色图标。
- [x] 将管理员代理商页收敛为逐分组倍率管理。
- [x] 重做代理商中心概览、客户、额度流水和费用统计布局。
- [x] 补齐六种语言的代理商页面文案。
- [x] 补齐路由守卫、类型检查和构建。

## Final Checkpoint

- [x] 定向测试、前端构建、迁移兼容性和差异检查完成；全量测试待单独窗口执行。

## 代理商功能验证结果

- `go test ./model ./controller ./service ./middleware ./relay/helper ./relay/common ./router -run 'TestAgent|TestGetAgentCustomerRatio|TestUpdateAgentProfile|TestTransferAgentQuota|TestCreateAgentCustomer|TestRecalculateTaskQuotaByTokensUsesSubmissionPricingSnapshot|TestHandleGroupRatioAppliesAgentRatioOnce|TestSalesAuth|TestManaged' -count=1`：通过。
- `TestTransferAgentQuotaPreventsConcurrentOverspend` 连续并发分配只允许一个请求成功，最终余额与流水一致。
- `TestAgentUserMigrationIsIdempotentOnSQLite`：连续两次迁移通过，覆盖 SQLite 重启场景。
- `bun x eslint ...`、`bun run build:check`：通过。
- 真实浏览器验证管理员代理商管理、代理商中心、双向 403 路由守卫、桌面/移动端布局和今日/本月统计切换，控制台无错误。
- 临时 SQLite 端到端验证管理员充值、客户创建、归属防伪造、默认分组、额度幂等分配、Token 掩码、流水和费用统计通过。

---

# rc24 同步待办

- [x] 完成官方 rc24 各提交与当前代码的逐项差异审查
- [x] 适配 HTTP/2 请求体 `GetBody` 透明重试并添加测试
- [x] 评估并适配用户级关键限流
- [x] 适配 `web/default` 渠道模型分类
- [x] 适配兑换码额度精度修复
- [x] 补齐 Claude/Gemini 原生渠道测试请求构造和 Gemini 流式路径
- [x] 审查用户/路由 merge 与 CI 变更，按当前定制记录取舍
- [x] 运行定向测试、前端检查和差异检查

## 验证结果

- `go test ./common ./relay/common ./relay/channel`：通过。
- `go test ./model -run 'TestUpdateUserAccessToken|TestUpdateOmits' -count=1`：通过。
- `bun x tsc -b --pretty false`：通过。
- `bun run build`：通过。
- `go test ./common/... ./relay/...`：仅现有 `relay/channel/claude` MIME 内容转换测试失败，本轮未修改该逻辑。
- `git diff --check`：通过。

---

# 客户端断开后的流式 Token 结算

- [x] 调整客户端断开后的文本用量结算
- [x] 删除客户可见的内部提示
- [x] 增加回归测试并完成验证
