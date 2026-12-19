package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func AgentEditCustomerAccount(c *gin.Context) {
	id, ok := agentPathID(c)
	if !ok {
		return
	}
	var input struct {
		model.AgentAccountEdit
		Username *string `json:"username"`
	}
	if err := common.DecodeJson(c.Request.Body, &input); err != nil || input.Username != nil {
		common.ApiErrorMsg(c, "账号参数无效，不能修改用户名")
		return
	}
	action := "agent.customer_updated"
	if input.Password != "" {
		action = "agent.customer_password_reset"
	}
	c.Set("agent_audit_action", action)
	if err := model.EditAgentCustomerAccount(c.GetInt("id"), id, input.AgentAccountEdit); err != nil {
		common.ApiError(c, err)
		return
	}
	recordAgentAudit(c, id, action, map[string]any{"display_name_changed": input.DisplayName != nil, "remark_changed": input.Remark != nil})
	common.ApiSuccess(c, nil)
}

func AdminResetUserPassword(c *gin.Context) {
	id, ok := agentPathID(c)
	if !ok {
		return
	}
	var input struct {
		model.ManagedPassword
		Username *string `json:"username"`
	}
	if err := common.DecodeJson(c.Request.Body, &input); err != nil || input.Username != nil {
		common.ApiErrorMsg(c, "密码重置参数无效")
		return
	}
	if err := model.ResetManagedUserPassword(c.GetInt("id"), id, input.ManagedPassword); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, id, "user.password_reset", map[string]any{"id": id})
	common.ApiSuccess(c, nil)
}
