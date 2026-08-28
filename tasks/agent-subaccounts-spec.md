# Spec: 代理商子账号体系

## Objective

在现有 New API 用户体系上增加代理商与客户子账号能力。平台管理员统一在用户管理中创建和维护代理商账号，并在代理商分组定价页配置各定价分组的成本倍率；代理商只能管理自己创建或归属的普通客户，可以在余额范围内分配额度，并为客户设置不低于自身成本的逐分组倍率。客户继续使用原有登录、Token、分组、渠道和计费流程。

## Commands

- Backend focused tests: `go test ./model ./service ./controller ./middleware -run 'Agent|代理商|Agent' -count=1`
- Backend full tests: `go test ./... -count=1`
- Frontend type check: `bun x tsc -b --pretty false` from `web/default`
- Frontend build: `bun run build` from `web/default`
- Formatting: `gofmt` for Go files and project formatter for frontend

## Project Structure

- `model/agent_*.go`: agent relationship, ledger, and scoped queries
- `service/agent_*.go`: transactional balance/pricing policies
- `controller/agent_*.go`: HTTP contracts and authorization boundaries
- `middleware/auth.go`: role gate only; resource scoping remains in model/service
- `router/api-router.go`: agent route registration
- `web/default/src/features/agent/`: agent and customer management UI
- `web/default/src/routes/_authenticated/agent/`: agent console routes

## API Contract

- `GET /api/agent/profile`: current agent profile and balance summary.
- `GET /api/agent/customers`: paginated customers owned by current agent.
- `POST /api/agent/customers`: create a common user; `agent_id` from request is ignored/rejected.
- `GET /api/agent/customers/:id`: scoped customer detail.
- `PUT /api/agent/customers/:id`: scoped profile/status/ratio update.
- `POST /api/agent/customers/:id/quota`: allocate or reclaim quota with an idempotency-safe ledger request.
- `GET /api/agent/ledger`: paginated agent/customer quota transfer records.
- `GET /api/agent/statistics`: daily/monthly aggregate and model breakdown from existing logs.
- Admin agent endpoints 只提供代理商列表和逐分组倍率更新，并由 `AdminAuth` 保护。代理商账号的创建、状态、资料和额度统一走现有用户管理与额度体系。

All list endpoints are paginated and all errors use the existing `common.ApiError`/`common.ApiSuccess` response conventions.

## Data and Safety

- `users.agent_id` is nullable and indexed; existing users remain unowned.
- `users.agent_group_ratios` 以兼容旧平铺 JSON 的版本化文本 JSON 保存逐分组绝对倍率和管理员额外授权的隐藏分组；代理商创建时只继承用户可选分组，客户创建时继承代理商当前允许分组及倍率。
- `users.agent_ratio` 与 `users.agent_min_ratio` 仅保留为旧数据兼容字段，新接口、页面与计费路径不再使用或回显。
- 倍率字段使用 GORM 跨数据库迁移能力。SQLite 重复 `AutoMigrate` 回归测试覆盖服务重启场景。
- `agent_quota_ledgers` records direction, amount, before/after balances, operator, target, request key, and timestamp. The request key is unique when supplied.
- A transfer must be positive, bounded by the int32 quota range, and committed atomically. Agent quota cannot become negative.
- Customer creation is always `RoleCommonUser`; roles, system settings, channels, and platform groups cannot be changed by an agent.

## Testing Strategy

- Model tests cover scoped queries, role/ownership rules, uniqueness, and cross-database-compatible GORM behavior.
- Service tests cover concurrent-safe quota transfers, insufficient balance, ratio floor enforcement, and idempotency.
- Controller/middleware tests cover admin/agent/common authorization and ID tampering.
- Frontend type/build checks cover route and API contract integration.

## Boundaries

- Always: preserve existing user behavior, validate at HTTP boundaries, use `common/json.go`, use GORM abstractions, add regression tests.
- Ask first: unrelated schema changes, dependency changes, changes to core relay request flow.
- Never: trust client-supplied `agent_id`, let an agent access another agent's customer/logs, allow negative quota, store passwords or API keys in ledger records, or expose admin-only audit fields to customers.

## Success Criteria

- Existing non-agent users and API requests behave identically before and after migration.
- 管理员可在用户管理创建和维护代理商，并可逐分组设置代理商倍率；代理商只能创建和管理自己的普通客户。
- Cross-agent reads/writes return authorization errors and cannot be bypassed by changing URL IDs or query parameters.
- Quota transfer is atomic, auditable, bounded, and cannot overspend the agent.
- 客户逐分组倍率不得低于代理商对应分组成本倍率；管理员提高成本时，已有客户低于新成本的倍率会在同一事务中抬到新下限。
- 隐藏分组不会默认提供给代理商，只有用户可选分组和管理员明确额外授权的隐藏分组可以出现在代理商及其客户的分组选择中。
- Agent statistics match existing consume logs and do not create duplicate billing records.
- Focused tests and frontend build pass; migration works on SQLite, MySQL, and PostgreSQL through GORM.
