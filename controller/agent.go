package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

type agentCustomerRow struct {
	Id           int                `json:"id"`
	Username     string             `json:"username"`
	DisplayName  string             `json:"display_name"`
	AgentRemark  string             `json:"agent_remark,omitempty" gorm:"column:agent_customer_remark"`
	Group        string             `json:"group"`
	UserGroup    string             `json:"user_group" gorm:"column:agent_customer_group"`
	Status       int                `json:"status"`
	DisabledBy   int                `json:"-" gorm:"column:agent_disabled_by"`
	CanEnable    bool               `json:"can_enable,omitempty" gorm:"-"`
	UsedQuota    int                `json:"used_quota"`
	LastLoginAt  int64              `json:"last_login_at"`
	Quota        int                `json:"quota"`
	Held         int                `json:"agent_held_quota" gorm:"column:agent_held_quota"`
	AgentPricing string             `json:"-"`
	Ratios       map[string]float64 `json:"group_ratios" gorm:"-"`
}

func AgentProfile(c *gin.Context) {
	user, err := model.GetUserById(c.GetInt("id"), false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	policies, err := model.AgentGroupPolicies(user.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	groups, err := model.ListAgentUserGroups(user)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	_, defaultGranted := policies[user.Group]
	common.ApiSuccess(c, gin.H{"quota": user.Quota, "groups": policies, "user_groups": groups, "public_groups": model.AgentPublicPricingGroups(policies), "default_group": user.Group, "default_group_available": defaultGranted && ratio_setting.ContainsGroupRatio(user.Group)})
}

func AgentCustomers(c *gin.Context) {
	page := common.GetPageQuery(c)
	var rows []agentCustomerRow
	var total int64
	status, _ := strconv.Atoi(c.Query("status"))
	if status != common.UserStatusEnabled && status != common.UserStatusDisabled {
		status = 0
	}
	db, err := model.AgentCustomerQuery(model.DB, c.GetInt("id"), model.AgentCustomerFilter{
		Keyword: c.Query("q"), Status: status, UserGroup: c.Query("user_group"), PlatformGroup: c.Query("group"),
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := db.Count(&total).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	order := "id DESC"
	switch field := c.Query("sort"); field {
	case "", "newest":
	case "username", "quota", "last_login_at":
		switch c.Query("order") {
		case "", "asc":
			order = field + " ASC, id DESC"
		case "desc":
			order = field + " DESC, id DESC"
		default:
			common.ApiErrorMsg(c, "排序方向无效")
			return
		}
	default:
		common.ApiErrorMsg(c, "排序字段无效")
		return
	}
	if err := db.Select("id", "username", "display_name", "group", "status", "agent_disabled_by", "quota", "used_quota", "last_login_at", "agent_held_quota", "agent_pricing", "agent_customer_group", "agent_customer_remark").Order(order).Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Find(&rows).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	for i := range rows {
		rows[i].CanEnable = rows[i].Status == common.UserStatusDisabled && rows[i].DisabledBy == c.GetInt("id")
		rows[i].Ratios = map[string]float64{}
		if rows[i].AgentPricing != "" {
			if err := common.UnmarshalJsonStr(rows[i].AgentPricing, &rows[i].Ratios); err != nil {
				common.ApiError(c, err)
				return
			}
		}
	}
	type customer struct {
		agentCustomerRow
		Ref string `json:"id"`
	}
	items := make([]customer, 0, len(rows))
	for _, row := range rows {
		items = append(items, customer{row, accountRef(c.GetInt("id"), row.Id, row.Username)})
	}
	page.SetTotal(int(total))
	page.SetItems(items)
	common.ApiSuccess(c, page)
}

func AgentCreateCustomer(c *gin.Context) {
	var req struct {
		Username  string `json:"username"`
		Password  string `json:"password"`
		Group     string `json:"group"`
		UserGroup string `json:"user_group"`
	}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	customer, err := model.CreateAgentCustomer(c.GetInt("id"), req.Username, req.Password, req.Group, req.UserGroup)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordAgentAudit(c, customer.Id, "agent.customer_created", map[string]any{"user_group": customer.AgentCustomerGroup})
	common.ApiSuccess(c, gin.H{"id": accountRef(c.GetInt("id"), customer.Id, customer.Username)})
}

func AgentUpdateCustomer(c *gin.Context) {
	id, ok := agentPathID(c)
	if !ok {
		return
	}
	var req model.AgentCustomerPatch
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	action := "agent.customer_updated"
	details := map[string]any{}
	if req.DisplayName != nil {
		details["display_name_changed"] = true
	}
	if req.UserGroup != nil || req.Group != nil {
		action = "agent.customer_group_changed"
		details["user_group"] = ""
		if req.UserGroup != nil {
			details["user_group"] = *req.UserGroup
		}
	}
	if req.Ratios != nil {
		action = "agent.customer_pricing_updated"
		if req.UserGroup != nil || req.Group != nil {
			action = "agent.customer_group_pricing_updated"
		}
		details["rates"] = req.Ratios
		details["replace_rates"] = req.ReplaceRatios
	}
	if req.Status != nil {
		switch *req.Status {
		case common.UserStatusEnabled:
			action = "agent.customer_enabled"
		case common.UserStatusDisabled:
			action = "agent.customer_disabled"
		}
	}
	c.Set("agent_audit_action", action)
	if err := model.PatchAgentCustomer(c.GetInt("id"), id, req); err != nil {
		common.ApiError(c, err)
		return
	}
	recordAgentAudit(c, id, action, details)
	common.ApiSuccess(c, nil)
}

func AgentMoveCustomers(c *gin.Context) {
	var req struct {
		model.AgentCustomerBatchGroup
		CustomerRefs []string `json:"customer_refs"`
	}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	if req.CustomerRefs != nil {
		if req.Filter != nil || req.CustomerIDs != nil {
			common.ApiError(c, errInvalidManagedUserId)
			return
		}
		ids, err := accountIDs(c, req.CustomerRefs)
		if err != nil {
			common.ApiError(c, errInvalidManagedUserId)
			return
		}
		req.CustomerIDs = ids
	}
	changed, err := model.MoveAgentCustomers(c.GetInt("id"), req.AgentCustomerBatchGroup)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if changed > 0 {
		recordAgentAudit(c, c.GetInt("id"), "agent.customers_group_changed", map[string]any{"count": changed, "user_group": *req.UserGroup})
	} else {
		markAuditLogged(c) // no membership changed
	}
	common.ApiSuccess(c, gin.H{"changed": changed})
}

func AgentSaveUserGroup(c *gin.Context) {
	var req struct {
		Key string `json:"key"`
		model.AgentUserGroup
	}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	key := c.Param("key")
	create := key == ""
	if create {
		key = req.Key
	}
	if err := model.SaveAgentUserGroup(c.GetInt("id"), key, &req.AgentUserGroup, create); err != nil {
		common.ApiError(c, err)
		return
	}
	recordAgentAudit(c, c.GetInt("id"), "agent.user_group_saved", map[string]any{"user_group": key, "group_name": strings.TrimSpace(req.Name), "create": create, "rates": req.Ratios})
	common.ApiSuccess(c, nil)
}

func AgentDeleteUserGroup(c *gin.Context) {
	key := c.Param("key")
	if err := model.SaveAgentUserGroup(c.GetInt("id"), key, nil, false); err != nil {
		common.ApiError(c, err)
		return
	}
	recordAgentAudit(c, c.GetInt("id"), "agent.user_group_deleted", map[string]any{"user_group": key})
	common.ApiSuccess(c, nil)
}

func AgentTransferQuota(c *gin.Context) {
	id, ok := agentPathID(c)
	if !ok {
		return
	}
	var req struct {
		Amount     int    `json:"amount"`
		RequestKey string `json:"request_key"`
	}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	action := "agent.customer_quota_allocated"
	if req.Amount < 0 {
		action = "agent.customer_quota_reclaimed"
	}
	c.Set("agent_audit_action", action)
	receipt, err := model.TransferAgentQuota(c.GetInt("id"), id, req.Amount, req.RequestKey)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if receipt.Replayed {
		markAuditLogged(c) // the original transfer has already been recorded
	} else {
		recordAgentAudit(c, id, action, map[string]any{"amount": receipt.Amount, "transfer_id": receipt.Id, "customer_quota": receipt.CustomerAfter, "agent_quota": receipt.AgentAfter})
	}
	common.ApiSuccess(c, publicCredit(*receipt))
}

func publicCredit(row model.AgentQuotaTransfer) gin.H {
	return gin.H{
		"id": row.Id, "request_key": row.RequestKey, "amount": row.Amount,
		"agent_quota": row.AgentAfter, "customer_quota": row.CustomerAfter,
		"created_at": row.CreatedAt, "is_customer_transfer": row.CustomerId > 0,
	}
}

func AgentTransfers(c *gin.Context) {
	listAgentTransfers(c, c.GetInt("id"))
}

func AdminAgentTransfers(c *gin.Context) {
	agentID := 0
	if raw := c.Query("agent_id"); raw != "" {
		var err error
		agentID, err = strconv.Atoi(raw)
		if err != nil || agentID <= 0 {
			common.ApiError(c, errors.New("代理商 ID 无效"))
			return
		}
	}
	listAgentTransfers(c, agentID)
}

func listAgentTransfers(c *gin.Context, agentID int) {
	page := common.GetPageQuery(c)
	query := model.AgentCreditQuery{AgentID: agentID, Kind: c.Query("kind")}
	for key, bound := range map[string]*int64{"start_timestamp": &query.Start, "end_timestamp": &query.End} {
		if raw := c.Query(key); raw != "" {
			value, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || value <= 0 {
				common.ApiError(c, errors.New("台账日期范围无效"))
				return
			}
			*bound = value
		}
	}
	rows, summary, err := model.ListAgentCredits(c.Request.Context(), query, page.GetStartIdx(), page.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetTotal(int(summary.Total))
	if c.GetInt("role") == common.RoleAgentUser {
		items := make([]gin.H, 0, len(rows))
		for _, row := range rows {
			item := publicCredit(row.AgentQuotaTransfer)
			item["agent_name"], item["customer_name"], item["operator_name"] = row.AgentName, row.CustomerName, row.OperatorName
			items = append(items, item)
		}
		page.SetItems(items)
	} else {
		page.SetItems(rows)
	}
	common.ApiSuccess(c, struct {
		*common.PageInfo
		Summary model.AgentCreditSummary `json:"summary"`
	}{page, summary})
}

func AdminAgents(c *gin.Context) {
	page := common.GetPageQuery(c)
	var total int64
	var rows []agentCustomerRow
	db := model.DB.Model(&model.User{}).Where("role = ?", common.RoleAgentUser)
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		if len([]rune(q)) > 80 {
			common.ApiErrorMsg(c, "搜索词过长")
			return
		}
		pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(q)) + "%"
		id, _ := strconv.Atoi(q)
		db = db.Where("(id = ? OR LOWER(username) LIKE ? ESCAPE '!' OR LOWER(display_name) LIKE ? ESCAPE '!')", id, pattern, pattern)
	}
	if err := db.Count(&total).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	if err := db.Select("id", "username", "display_name", "group", "status", "quota", "used_quota", "last_login_at").Order("id DESC").Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Find(&rows).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(rows)
	common.ApiSuccess(c, page)
}

func AdminAgentPricing(c *gin.Context) {
	id, ok := agentPathID(c)
	if !ok {
		return
	}
	policies, err := model.AgentGroupPolicies(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"groups": policies, "platform_groups": ratio_setting.GetGroupRatioCopy()})
}

func AdminSetAgentPricing(c *gin.Context) {
	id, ok := agentPathID(c)
	if !ok {
		return
	}
	var req struct {
		Groups map[string]model.AgentGroupPolicyInput `json:"groups"`
	}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.UpdateAgentGroupPolicies(id, req.Groups); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, id, "agent.pricing_updated", map[string]any{"id": id, "groups": req.Groups})
	common.ApiSuccess(c, nil)
}

func agentPathID(c *gin.Context) (int, bool) {
	id, err := managedAccountID(c, c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("账号 ID 无效"))
		return 0, false
	}
	return id, true
}

func agentReportingIDs(c *gin.Context) ([]int, bool) {
	var id int
	if raw := c.Query("user_id"); raw != "" {
		var err error
		id, err = managedAccountID(c, raw)
		if err != nil || id <= 0 {
			common.ApiError(c, errInvalidManagedUserId)
			return nil, false
		}
	}
	ids, err := model.AgentCustomerScope(c.GetInt("id"), id)
	if errors.Is(err, model.ErrAgentAccess) {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "无权查看该客户数据"})
		return nil, false
	}
	if err != nil {
		common.ApiError(c, err)
		return nil, false
	}
	return ids, true
}
