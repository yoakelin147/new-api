package controller

import (
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"

	"github.com/gin-gonic/gin"
)

type agentCustomerRequest struct {
	Username    string             `json:"username" validate:"required,max=20"`
	Password    string             `json:"password" validate:"required,min=8,max=20"`
	DisplayName string             `json:"display_name" validate:"max=20"`
	Group       string             `json:"group" validate:"max=64"`
	GroupRatios map[string]float64 `json:"group_ratios"`
}

type agentCustomerUpdateRequest struct {
	DisplayName *string            `json:"display_name" validate:"omitempty,max=20"`
	Password    *string            `json:"password" validate:"omitempty,min=8,max=20"`
	Status      *int               `json:"status"`
	Group       *string            `json:"group" validate:"omitempty,max=64"`
	GroupRatios map[string]float64 `json:"group_ratios"`
}

type agentQuotaRequest struct {
	Amount     int    `json:"amount"`
	Operation  string `json:"operation"`
	RequestKey string `json:"request_key" validate:"max=128"`
}

type agentUpdateRequest struct {
	GroupRatios map[string]float64 `json:"group_ratios" validate:"required"`
	ExtraGroups *[]string          `json:"extra_groups"`
}

func validateAgentRequest(c *gin.Context, request any) bool {
	if err := common.Validate.Struct(request); err != nil {
		common.ApiError(c, err)
		return false
	}
	return true
}

func agentUserID(c *gin.Context) int {
	return c.GetInt("id")
}

func GetAgentProfile(c *gin.Context) {
	agent, err := model.GetAgentByID(agentUserID(c))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var customerCount int64
	if err := model.DB.Model(&model.User{}).Where("agent_id = ? AND role = ? AND deleted_at IS NULL", agent.Id, common.RoleCommonUser).Count(&customerCount).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	groupRatios, err := model.GetAgentGroupRatios(agent.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	allowedGroups := model.AgentAllowedGroupNames(agent.AgentGroupRatios)
	common.ApiSuccess(c, gin.H{
		"id": agent.Id, "username": agent.Username, "display_name": agent.DisplayName,
		"status": agent.Status, "quota": agent.Quota, "used_quota": agent.UsedQuota,
		"group_ratios": groupRatios, "allowed_groups": allowedGroups, "customer_count": customerCount,
	})
}

func GetAgentCustomers(c *gin.Context) {
	page := common.GetPageQuery(c)
	status, _ := strconv.Atoi(c.Query("status"))
	items, total, err := model.ListAgentCustomers(agentUserID(c), page.GetStartIdx(), page.GetPageSize(), model.AgentCustomerListFilter{
		Keyword: c.Query("keyword"),
		Status:  status,
		Group:   c.Query("group"),
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(items)
	common.ApiSuccess(c, page)
}

func CreateAgentCustomer(c *gin.Context) {
	var request agentCustomerRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil || !validateAgentRequest(c, &request) {
		if err != nil {
			common.ApiError(c, err)
		}
		return
	}
	customer := &model.User{Username: strings.TrimSpace(request.Username), Password: request.Password, DisplayName: request.DisplayName, Group: "default"}
	if exists, err := model.CheckUserExistOrDeleted(customer.Username, ""); err != nil {
		common.ApiErrorI18n(c, i18n.MsgDatabaseError)
		return
	} else if exists {
		common.ApiErrorI18n(c, i18n.MsgUserExists)
		return
	}
	if err := model.CreateAgentCustomer(agentUserID(c), customer); err != nil {
		if model.IsUsernameDuplicateError(err) {
			common.ApiErrorI18n(c, i18n.MsgUserExists)
			return
		}
		common.ApiError(c, err)
		return
	}
	if request.GroupRatios != nil {
		if err := model.UpdateAgentCustomerGroupRatios(agentUserID(c), customer.Id, request.GroupRatios); err != nil {
			_ = model.HardDeleteUserById(customer.Id)
			common.ApiError(c, err)
			return
		}
	}
	recordManageAuditFor(c, customer.Id, "agent.customer.create", agentCustomerAuditParams(customer))
	common.ApiSuccess(c, gin.H{"id": customer.Id})
}

func GetAgentCustomer(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("客户 ID 无效"))
		return
	}
	customer, err := model.GetAgentCustomer(agentUserID(c), id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	groupRatios, err := model.GetAgentCustomerGroupRatios(agentUserID(c), id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"id":           customer.Id,
		"username":     customer.Username,
		"display_name": customer.DisplayName,
		"status":       customer.Status,
		"quota":        customer.Quota,
		"used_quota":   customer.UsedQuota,
		"group":        customer.Group,
		"group_ratios": groupRatios,
		"created_at":   customer.CreatedAt,
	})
}

func UpdateAgentCustomer(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("客户 ID 无效"))
		return
	}
	var request agentCustomerUpdateRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil || !validateAgentRequest(c, &request) {
		if err != nil {
			common.ApiError(c, err)
		}
		return
	}
	current, err := model.GetAgentCustomer(agentUserID(c), id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	previousStatus := current.Status
	if request.DisplayName != nil {
		current.DisplayName = *request.DisplayName
	}
	if request.Status != nil {
		current.Status = *request.Status
	}
	// 代理商创建的客户统一使用 default 分组；客户可自行选择可用分组。
	// 忽略请求中的 group，避免代理商绕过前端修改客户所属分组。
	current.Group = "default"
	updatePassword := request.Password != nil && *request.Password != ""
	if updatePassword {
		current.Password = *request.Password
	}
	if request.GroupRatios != nil {
		err = model.UpdateAgentCustomerWithGroupRatios(agentUserID(c), current, updatePassword, request.GroupRatios)
	} else {
		err = model.UpdateAgentCustomer(agentUserID(c), current, updatePassword)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	action := "agent.customer.update"
	if request.Status != nil && previousStatus != *request.Status {
		if *request.Status == common.UserStatusEnabled {
			action = "agent.customer.enable"
		} else if *request.Status == common.UserStatusDisabled {
			action = "agent.customer.disable"
		}
	}
	recordManageAuditFor(c, current.Id, action, agentCustomerAuditParams(current))
	common.ApiSuccess(c, nil)
}

func DeleteAgentCustomer(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("客户 ID 无效"))
		return
	}
	customer, err := model.GetAgentCustomer(agentUserID(c), id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.DeleteAgentCustomer(agentUserID(c), id); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditForUsername(c, customer.Id, customer.Username, "agent.customer.delete", agentCustomerAuditParams(customer))
	common.ApiSuccess(c, nil)
}

func TransferAgentCustomerQuota(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("客户 ID 无效"))
		return
	}
	var request agentQuotaRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil || !validateAgentRequest(c, &request) {
		if err != nil {
			common.ApiError(c, err)
		}
		return
	}
	if request.Amount < 0 || request.Amount > common.MaxQuota || (request.Operation != model.AgentQuotaOverride && request.Amount == 0) {
		common.ApiError(c, errors.New("额度金额无效"))
		return
	}
	customer, err := model.GetAgentCustomer(agentUserID(c), id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	result, err := model.TransferAgentQuota(agentUserID(c), id, agentUserID(c), request.Amount, request.Operation, request.RequestKey)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if result.Created {
		action := "agent.customer.quota_allocate"
		params := map[string]interface{}{
			"id": customer.Id, "username": customer.Username, "amount_quota": request.Amount,
		}
		switch request.Operation {
		case model.AgentQuotaReclaim:
			action = "agent.customer.quota_reclaim"
		case model.AgentQuotaOverride:
			action = "agent.customer.quota_override"
			params = map[string]interface{}{
				"id": customer.Id, "username": customer.Username,
				"from_quota": result.Ledger.CustomerBefore,
				"to_quota":   result.Ledger.CustomerAfter,
			}
		}
		recordManageAuditFor(c, customer.Id, action, params)
	}
	common.ApiSuccess(c, result)
}

func GetAgentLedger(c *gin.Context) {
	page := common.GetPageQuery(c)
	var customerID *int
	if raw := c.Query("customer_id"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil || id <= 0 {
			common.ApiError(c, errors.New("客户 ID 无效"))
			return
		}
		if _, err := model.GetAgentCustomer(agentUserID(c), id); err != nil {
			common.ApiError(c, err)
			return
		}
		customerID = &id
	}
	items, total, err := model.ListAgentQuotaLedgers(agentUserID(c), customerID, model.AgentQuotaLedgerFilter{
		Keyword: c.Query("keyword"), Operation: c.Query("operation"),
	}, page.GetStartIdx(), page.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(items)
	common.ApiSuccess(c, page)
}

func GetAgentStatistics(c *gin.Context) {
	getAgentStatisticsForID(c, agentUserID(c), false)
}

func getAgentStatisticsForID(c *gin.Context, agentID int, isAdmin bool) {
	ids, err := model.ListAgentCustomerIDs(agentID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	start, end, period, err := resolveCostStatisticsPeriod(c.Query("period"), isAdmin, c.Query("start_timestamp"), c.Query("end_timestamp"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page := common.GetPageQuery(c)
	rows, total, summary, err := model.GetCostStatistics(model.CostStatisticsQuery{UserIds: ids, LogType: model.LogTypeUnknown, StartTimestamp: start, EndTimestamp: end}, page.GetStartIdx(), page.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetTotal(total)
	page.SetItems(rows)
	common.ApiSuccess(c, gin.H{"page": page.Page, "page_size": page.PageSize, "total": total, "items": rows, "summary": summary, "period": period, "start_timestamp": start, "end_timestamp": end})
}

func AdminListAgents(c *gin.Context) {
	page := common.GetPageQuery(c)
	items, total, err := model.ListAgents(c.Query("keyword"), page.GetStartIdx(), page.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(items)
	common.ApiSuccess(c, page)
}

// AdminListAgentCustomers 返回指定代理商名下的客户，管理员也必须通过归属范围访问，
// 避免把普通用户表中的其他客户混入代理商管理页面。
func AdminListAgentCustomers(c *gin.Context) {
	agentID, err := strconv.Atoi(agentIDParam(c))
	if err != nil || agentID <= 0 {
		common.ApiError(c, model.ErrAgentNotFound)
		return
	}
	if _, err := model.GetAgentByID(agentID); err != nil {
		common.ApiError(c, err)
		return
	}
	page := common.GetPageQuery(c)
	status, _ := strconv.Atoi(c.Query("status"))
	items, total, err := model.ListAgentCustomers(agentID, page.GetStartIdx(), page.GetPageSize(), model.AgentCustomerListFilter{
		Keyword: c.Query("keyword"),
		Status:  status,
		Group:   c.Query("group"),
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(items)
	common.ApiSuccess(c, page)
}

// AdminGetAgentCustomer 只返回客户管理所需字段，不把用户表敏感字段透传给前端。
func AdminGetAgentCustomer(c *gin.Context) {
	agentID, customerID, ok := parseAgentCustomerIDs(c)
	if !ok {
		return
	}
	customer, err := model.GetAgentCustomer(agentID, customerID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	groupRatios, err := model.GetAgentCustomerGroupRatios(agentID, customerID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, agentCustomerResponse(customer, groupRatios))
}

// AdminUpdateAgentCustomer 仅允许修改客户资料，不允许通过代理商管理接口改变角色或归属。
func AdminUpdateAgentCustomer(c *gin.Context) {
	agentID, customerID, ok := parseAgentCustomerIDs(c)
	if !ok {
		return
	}
	var request agentCustomerUpdateRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil || !validateAgentRequest(c, &request) {
		if err != nil {
			common.ApiError(c, err)
		}
		return
	}
	current, err := model.GetAgentCustomer(agentID, customerID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	previousStatus := current.Status
	if request.DisplayName != nil {
		current.DisplayName = *request.DisplayName
	}
	if request.Status != nil {
		current.Status = *request.Status
	}
	if request.Group != nil {
		current.Group = *request.Group
	}
	updatePassword := request.Password != nil && *request.Password != ""
	if updatePassword {
		current.Password = *request.Password
	}
	if request.GroupRatios != nil {
		err = model.UpdateAgentCustomerWithGroupRatios(agentID, current, updatePassword, request.GroupRatios)
	} else {
		err = model.UpdateAgentCustomer(agentID, current, updatePassword)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	action := "agent.customer.update"
	if request.Status != nil && previousStatus != *request.Status {
		if *request.Status == common.UserStatusEnabled {
			action = "agent.customer.enable"
		} else if *request.Status == common.UserStatusDisabled {
			action = "agent.customer.disable"
		}
	}
	recordManageAuditFor(c, current.Id, action, agentCustomerAuditParams(current))
	common.ApiSuccess(c, nil)
}

// AdminDeleteAgentCustomer 复用代理商客户删除约束，余额非零时仍然拒绝删除。
func AdminDeleteAgentCustomer(c *gin.Context) {
	agentID, customerID, ok := parseAgentCustomerIDs(c)
	if !ok {
		return
	}
	customer, err := model.GetAgentCustomer(agentID, customerID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.DeleteAgentCustomer(agentID, customerID); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditForUsername(c, customer.Id, customer.Username, "agent.customer.delete", agentCustomerAuditParams(customer))
	common.ApiSuccess(c, nil)
}

func agentCustomerAuditParams(customer *model.User) map[string]interface{} {
	return map[string]interface{}{"id": customer.Id, "username": customer.Username}
}

func parseAgentCustomerIDs(c *gin.Context) (int, int, bool) {
	agentID, agentErr := strconv.Atoi(agentIDParam(c))
	customerID, customerErr := strconv.Atoi(c.Param("customer_id"))
	if agentErr != nil || customerErr != nil || agentID <= 0 || customerID <= 0 {
		common.ApiError(c, errors.New("代理商或客户 ID 无效"))
		return 0, 0, false
	}
	if _, err := model.GetAgentByID(agentID); err != nil {
		common.ApiError(c, err)
		return 0, 0, false
	}
	return agentID, customerID, true
}

func agentIDParam(c *gin.Context) string {
	if value := c.Param("agent_id"); value != "" {
		return value
	}
	return c.Param("id")
}

func agentCustomerResponse(customer *model.User, groupRatios map[string]float64) gin.H {
	return gin.H{
		"id": customer.Id, "username": customer.Username, "display_name": customer.DisplayName,
		"status": customer.Status, "quota": customer.Quota, "used_quota": customer.UsedQuota,
		"group": customer.Group, "group_ratios": groupRatios, "created_at": customer.CreatedAt,
	}
}

func AdminListAgentGroups(c *gin.Context) {
	platformRatios := model.CurrentPlatformGroupRatios()
	userSelectable := setting.GetUserUsableGroupsCopy()
	groups := make([]gin.H, 0, len(platformRatios))
	for group, ratio := range platformRatios {
		_, selectable := userSelectable[group]
		groups = append(groups, gin.H{"name": group, "platform_ratio": ratio, "user_selectable": selectable})
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i]["name"].(string) < groups[j]["name"].(string)
	})
	common.ApiSuccess(c, groups)
}

func AdminUpdateAgent(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("代理商 ID 无效"))
		return
	}
	var request agentUpdateRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil || !validateAgentRequest(c, &request) {
		if err != nil {
			common.ApiError(c, err)
		}
		return
	}
	var updateErr error
	if request.ExtraGroups == nil {
		updateErr = model.UpdateAgentGroupRatios(id, request.GroupRatios)
	} else {
		updateErr = model.UpdateAgentGroupPricing(id, request.GroupRatios, *request.ExtraGroups)
	}
	if updateErr != nil {
		common.ApiError(c, updateErr)
		return
	}
	common.ApiSuccess(c, nil)
}
