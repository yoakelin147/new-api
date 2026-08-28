package controller

import (
	"fmt"
	"os"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// auditContentTemplates 将稳定的操作标识 action 映射为英文兜底模板，渲染后写入
// Log.Content（供导出 / 经典前端等非本地化消费者使用）。占位符为 ${name}，由该
// action 的 params 填充。本地化展示文案在前端 i18n 模板中维护，本表是语言中立的
// 英文基线——调用方因此无需在每个埋点处手写句子（避免与 params 重复书写同一份值）。
var auditContentTemplates = map[string]string{
	"user.create":           "Created user ${username} (role ${role})",
	"user.update":           "Updated user ${username} (ID: ${id})",
	"user.delete":           "Deleted user ${username} (ID: ${id})",
	"user.manage":           "Performed ${action} on user ${username} (ID: ${id})",
	"user.quota_add":        "Increased user balance by ${amount}",
	"user.quota_subtract":   "Decreased user balance by ${amount}",
	"user.quota_override":   "Changed user balance from ${from} to ${to}",
	"user.binding_clear":    "Cleared ${bindingType} binding for user ${username}",
	"user.2fa_disable":      "Force-disabled two-factor authentication for the user",
	"user.passkey_register": "Registered a passkey",
	"user.passkey_delete":   "Deleted a passkey",
	"user.reset_passkey":    "Reset the user passkey",
	"option.update":         "Updated system setting ${key}",

	"channel.create":             "Created channel ${name} (type ${type}, count ${count})",
	"channel.update":             "Updated channel ${name} (ID: ${id})",
	"channel.delete":             "Deleted channel ${name} (ID: ${id})",
	"channel.delete_batch":       "Batch deleted ${count} channels",
	"channel.delete_disabled":    "Deleted all disabled channels (${count})",
	"channel.key_view":           "Viewed channel key ${name} (ID: ${id})",
	"channel.tag_disable":        "Disabled channels with tag ${tag}",
	"channel.tag_enable":         "Enabled channels with tag ${tag}",
	"channel.tag_edit":           "Edited channels with tag ${tag}",
	"channel.tag_batch_set":      "Batch set tag for ${count} channels",
	"channel.copy":               "Copied channel (source ID: ${sourceId}) to ${name} (new ID: ${id})",
	"channel.multi_key_manage":   "Multi-key management ${action} on channel (ID: ${id})",
	"channel.upstream_apply":     "Applied upstream model changes to channel (ID: ${id})",
	"channel.upstream_apply_all": "Applied upstream model changes to ${count} channels",

	"redemption.create": "Created ${count} redemption codes named ${name} (${amount} each)",

	"agent.customer.create":         "Created agent customer ${username} (ID: ${id})",
	"agent.customer.update":         "Updated agent customer ${username} (ID: ${id})",
	"agent.customer.enable":         "Enabled agent customer ${username} (ID: ${id})",
	"agent.customer.disable":        "Disabled agent customer ${username} (ID: ${id})",
	"agent.customer.delete":         "Deleted agent customer ${username} (ID: ${id})",
	"agent.customer.token_create":   "Created token ${token_name} for agent customer ${username} (ID: ${id})",
	"agent.customer.token_delete":   "Deleted token ${token_name} for agent customer ${username} (ID: ${id})",
	"agent.customer.quota_allocate": "Added ${amount} to agent customer ${username} (ID: ${id})",
	"agent.customer.quota_reclaim":  "Reclaimed ${amount} from agent customer ${username} (ID: ${id})",
	"agent.customer.quota_override": "Changed agent customer ${username} balance from ${from} to ${to} (ID: ${id})",
}

// auditContentEN 按 action 模板渲染英文兜底文本；未登记的 action 退回 action 本身。
func auditContentEN(action string, params map[string]interface{}) string {
	tmpl, ok := auditContentTemplates[action]
	if !ok {
		return action
	}
	displayParams := auditDisplayParams(action, params)
	return os.Expand(tmpl, func(key string) string {
		if v, ok := displayParams[key]; ok {
			return fmt.Sprintf("%v", v)
		}
		return ""
	})
}

// auditDisplayParams 只转换审计文案的展示值；写入 Other.op.params 的仍是原始
// quota 整数，前端可按用户当前货币设置动态格式化历史日志。
func auditDisplayParams(action string, params map[string]interface{}) map[string]interface{} {
	display := make(map[string]interface{}, len(params)+2)
	for key, value := range params {
		display[key] = value
	}
	formatQuotaParam := func(source, target string) {
		if value, ok := params[source].(int); ok {
			display[target] = logger.FormatQuota(value)
		}
	}
	switch action {
	case "user.quota_add", "user.quota_subtract", "redemption.create", "agent.customer.quota_allocate", "agent.customer.quota_reclaim":
		formatQuotaParam("amount_quota", "amount")
	case "user.quota_override", "agent.customer.quota_override":
		formatQuotaParam("from_quota", "from")
		formatQuotaParam("to_quota", "to")
	}
	return display
}

// auditOperatorInfo 从上下文构建操作者身份信息（管理员 id/用户名/角色）。
func auditOperatorInfo(c *gin.Context) map[string]interface{} {
	return map[string]interface{}{
		"admin_id":       c.GetInt("id"),
		"admin_username": c.GetString("username"),
		"admin_role":     c.GetInt("role"),
		"auth_method":    auditAuthMethod(c),
	}
}

func auditAuthMethod(c *gin.Context) string {
	if c.GetBool("use_access_token") {
		return "access_token"
	}
	return "session"
}

// markAuditLogged 标记当前请求已在 handler 内手动记录审计日志，
// 使鉴权链路中的审计兜底（finishAdminAudit）跳过兜底记录，避免重复。
func markAuditLogged(c *gin.Context) {
	common.SetContextKey(c, constant.ContextKeyAuditLogged, true)
}

// recordManageAudit 记录一条由操作者本人归属的管理/高危审计日志（资源类操作：
// 渠道 / 系统设置 / 兑换码等）。content 由 action+params 自动渲染。
func recordManageAudit(c *gin.Context, action string, params map[string]interface{}) {
	recordManageAuditFor(c, c.GetInt("id"), action, params)
}

// recordManageAuditFor 记录一条归属于 logUserId 的管理审计日志（面向用户的操作：
// 对目标用户的额度调整 / 解绑 / 2FA 等，使该用户也能在自己的日志中看到）。
func recordManageAuditFor(c *gin.Context, logUserId int, action string, params map[string]interface{}) {
	model.RecordOperationAuditLog(logUserId, auditContentEN(action, params), c.ClientIP(), action, params, auditOperatorInfo(c), nil)
	markAuditLogged(c)
}

func recordManageAuditForUsername(c *gin.Context, logUserId int, username string, action string, params map[string]interface{}) {
	model.RecordOperationAuditLogWithUsername(logUserId, username, auditContentEN(action, params), c.ClientIP(), action, params, auditOperatorInfo(c), nil)
	markAuditLogged(c)
}

// recordUserSecurityAudit 记录普通用户自己的安全敏感操作（如 passkey 绑定/解绑）。
// 这类日志没有管理员操作者，不写 admin_info；同时不依赖 AdminAuth/RootAuth 的兜底。
func recordUserSecurityAudit(c *gin.Context, userId int, action string, params map[string]interface{}) {
	model.RecordOperationAuditLog(userId, auditContentEN(action, params), c.ClientIP(), action, params, nil, nil)
}
