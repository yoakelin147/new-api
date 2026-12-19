package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func costStatisticsTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	oldDB, oldLogs, oldRedis, oldRate := model.DB, model.LOG_DB, common.RedisEnabled, common.GlobalApiRateLimitEnable
	oldCurrency := *operation_setting.GetGeneralSetting()
	oldQuota := common.QuotaPerUnit
	operation_setting.GetGeneralSetting().QuotaDisplayType = "USD"
	common.QuotaPerUnit = 500000
	t.Cleanup(func() {
		model.DB, model.LOG_DB, common.RedisEnabled, common.GlobalApiRateLimitEnable = oldDB, oldLogs, oldRedis, oldRate
		*operation_setting.GetGeneralSetting() = oldCurrency
		common.QuotaPerUnit = oldQuota
	})
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	model.DB, model.LOG_DB, common.RedisEnabled, common.GlobalApiRateLimitEnable = db, db, false, false
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Token{}, &model.Log{}))
	users := []model.User{
		{Id: 1, Username: "customer-a", AffCode: "a", Role: common.RoleRootUser, Status: common.UserStatusEnabled, AccessToken: common.GetPointer("personal-a"), Group: "default"},
		{Id: 2, Username: "customer-b", AffCode: "b", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AccessToken: common.GetPointer("personal-b"), Group: "default"},
		{Id: 3, Username: "disabled", AffCode: "c", Role: common.RoleCommonUser, Status: common.UserStatusDisabled, AccessToken: common.GetPointer("personal-disabled")},
	}
	require.NoError(t, db.Create(&users).Error)
	require.NoError(t, db.Create(&model.Token{UserId: 1, Key: "relay-key", Name: "relay-only"}).Error)
	logs := []model.Log{
		{UserId: 1, Username: "customer-a", CreatedAt: 150, Type: model.LogTypeConsume, TokenId: 11, TokenName: "key-a", ModelName: "gpt-5.5", Quota: 100, PromptTokens: 10, CompletionTokens: 5, ChannelId: 21, Other: `{"group_ratio":1}`, Group: "default"},
		{UserId: 1, Username: "customer-a", CreatedAt: 151, Type: model.LogTypeConsume, TokenId: 11, TokenName: "key-a", ModelName: "gpt-5.5", Quota: 200, PromptTokens: 20, CompletionTokens: 10, ChannelId: 21, Other: `{"group_ratio":1}`, Group: "default"},
		{UserId: 1, Username: "customer-a", CreatedAt: 152, Type: model.LogTypeRefund, TokenId: 11, TokenName: "key-a", ModelName: "gpt-5.5", Quota: 50, ChannelId: 21, Other: `{"group_ratio":1}`, Group: "default"},
		{UserId: 2, Username: "customer-b", CreatedAt: 150, Type: model.LogTypeConsume, TokenId: 22, TokenName: "key-b", ModelName: "gpt-5.5", Quota: 999, ChannelId: 99, Other: `{"group_ratio":1}`, Group: "default"},
	}
	require.NoError(t, db.Create(&logs).Error)
	engine := gin.New()
	engine.Use(sessions.Sessions("session", cookie.NewStore([]byte("cost-statistics-test-session-key"))))
	SetApiRouter(engine)
	return engine
}

func costStatisticsRequest(engine *gin.Engine, path, token, userHeader, ip string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if userHeader != "" {
		req.Header.Set("New-Api-User", userHeader)
	}
	req.RemoteAddr = ip + ":1000"
	engine.ServeHTTP(w, req)
	return w
}

const costStatisticsRange = "?period=custom&start_timestamp=100&end_timestamp=200"

func TestCostStatisticsTokenMatchesDashboardSelf(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	for _, suffix := range []string{"", "&type=consume", "&type=refund", "&export=true", "&p=2&page_size=1", "&token_name=key-a&model_name=gpt&group=default", "&granularity=month"} {
		api := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange+suffix, "personal-a", "", "127.0.0.1")
		page := costStatisticsRequest(engine, "/api/cost_statistics/self"+costStatisticsRange+suffix, "personal-a", "1", "127.0.0.1")
		require.Equal(t, http.StatusOK, api.Code)
		var raw struct {
			Data struct {
				Items   []model.CostStatisticsRow   `json:"items"`
				Total   int                         `json:"total"`
				Summary model.CostStatisticsSummary `json:"summary"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(page.Body.Bytes(), &raw))
		var response struct {
			Success bool `json:"success"`
			Data    struct {
				Items []struct {
					Username     string  `json:"username"`
					Cost         float64 `json:"cost"`
					OriginalCost float64 `json:"original_cost"`
					RequestCount int     `json:"request_count"`
				} `json:"items"`
				Total       int    `json:"total"`
				Currency    string `json:"currency"`
				Granularity string `json:"granularity"`
				Summary     struct {
					Cost         float64 `json:"cost"`
					RequestCount int     `json:"request_count"`
				} `json:"summary"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(api.Body.Bytes(), &response))
		require.True(t, response.Success)
		require.Equal(t, raw.Data.Total, response.Data.Total)
		require.Equal(t, raw.Data.Summary.RequestCount, response.Data.Summary.RequestCount)
		require.InDelta(t, float64(raw.Data.Summary.Quota)/500000, response.Data.Summary.Cost, 1e-12)
		require.Equal(t, "USD", response.Data.Currency)
		if suffix == "&granularity=month" {
			require.Equal(t, "month", response.Data.Granularity)
		} else {
			require.Equal(t, "day", response.Data.Granularity)
		}
		require.NotContains(t, api.Body.String(), `"quota"`)
		require.NotContains(t, api.Body.String(), `"model_ratio"`)
		require.NotContains(t, api.Body.String(), `"channel_id"`)
		for i, row := range response.Data.Items {
			require.Equal(t, "customer-a", row.Username)
			require.InDelta(t, float64(raw.Data.Items[i].Quota)/500000, row.Cost, 1e-12)
			require.Equal(t, row.Cost, row.OriginalCost)
			require.Equal(t, raw.Data.Items[i].RequestCount, row.RequestCount)
		}
		if suffix == "" {
			require.Equal(t, .0005, response.Data.Summary.Cost)
			require.Equal(t, 3, response.Data.Summary.RequestCount)
		}
		require.Contains(t, api.Header().Get("Cache-Control"), "no-store")
		require.Equal(t, "sql", api.Header().Get("X-Log-Source"))
	}
	var audit model.Log
	require.NoError(t, model.DB.Where("type = ?", model.LogTypeManage).Order("id DESC").First(&audit).Error)
	require.Contains(t, audit.Content, "查询费用账单 API")
	require.Contains(t, audit.Other, `"success":true`)
	require.NotContains(t, audit.Other, "personal-a")
}

func TestCostStatisticsTokenRejectsInvalidIdentityAndParameters(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	for _, tc := range []struct {
		token, user string
		status      int
	}{
		{"", "", http.StatusUnauthorized}, {"wrong", "", http.StatusUnauthorized}, {"sk-relay-key", "", http.StatusUnauthorized},
		{"personal-disabled", "", http.StatusForbidden}, {"personal-a", "2", http.StatusUnauthorized},
	} {
		w := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange, tc.token, tc.user, "127.0.0.1")
		require.Equal(t, tc.status, w.Code)
		var audit model.Log
		require.NoError(t, model.DB.Where("type = ?", model.LogTypeManage).Order("id DESC").First(&audit).Error)
		require.Contains(t, audit.Other, `"success":false`)
		require.NotContains(t, audit.Other, "personal-a")
	}
	for _, suffix := range []string{"&user_id=2", "&username=customer-b", "&channel=99", "&p=-1", "&page_size=-1", "&p=99999999999999999999999", "&type=error", "&export=maybe", "&granularity=year"} {
		w := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange+suffix, "personal-a", "", "127.0.0.1")
		require.Equal(t, http.StatusBadRequest, w.Code, suffix)
	}
}

func TestCostStatisticsTokenRateLimitIsSharedByUser(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	for i := 0; i < 10; i++ {
		w := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange, "personal-a", "", "192.0.2.1")
		require.Equal(t, http.StatusOK, w.Code)
	}
	// Token rotation and IP changes must not grant a fresh rate-limit bucket.
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", 1).Update("access_token", "personal-a-rotated").Error)
	w := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange, "personal-a-rotated", "", "192.0.2.2")
	require.Equal(t, http.StatusTooManyRequests, w.Code)
	require.Equal(t, "60", w.Header().Get("Retry-After"))
	var audit model.Log
	require.NoError(t, model.DB.Where("type = ?", model.LogTypeManage).Order("id DESC").First(&audit).Error)
	require.Contains(t, audit.Other, `"status":429`)
	require.Contains(t, audit.Other, `"success":false`)
	other := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange, "personal-b", "", "192.0.2.1")
	require.Equal(t, http.StatusOK, other.Code)
}

func TestCostStatisticsTokenRejectsBadRangesAndDeletedUser(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	for _, query := range []string{
		"?period=unknown", "?period=custom&start_timestamp=200&end_timestamp=100",
		"?period=custom&start_timestamp=100&end_timestamp=2678501", "?period=custom&start_timestamp=no&end_timestamp=200",
	} {
		w := costStatisticsRequest(engine, "/api/cost_statistics/token"+query, "personal-a", "", "127.0.0.1")
		require.Equal(t, http.StatusBadRequest, w.Code, query)
	}
	require.NoError(t, model.DB.Delete(&model.User{}, 2).Error)
	w := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange, "personal-b", "", "127.0.0.1")
	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestAgentBillsAPISeparatesCustomerScopeAndCost(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	users := []model.User{
		{Id: 4, Username: "reseller", AffCode: "a004", Role: common.RoleAgentUser, AccessToken: common.GetPointer("personal-reseller")},
		{Id: 5, Username: "agent-customer", AffCode: "a005", AgentId: 4, AccessToken: common.GetPointer("personal-buyer")},
	}
	require.NoError(t, model.DB.Create(&users).Error)
	for _, row := range []model.Log{
		{UserId: 4, Username: "reseller", CreatedAt: 150, Type: model.LogTypeConsume, Quota: 20, Other: `{"group_ratio":0.8}`},
		{UserId: 5, Username: "agent-customer", CreatedAt: 150, Type: model.LogTypeConsume, Quota: 100, Other: `{"group_ratio":1,"token_audit":{"masked_key":"masked-tail"},"agent_billing":{"agent_id":4,"cost_ratio":0.6,"customer_ratio":1,"cost_quota":60,"original_quota":99}}`},
	} {
		require.NoError(t, model.LOG_DB.Create(&row).Error)
	}
	request := func(route, token, header string) *httptest.ResponseRecorder {
		return costStatisticsRequest(engine, route, token, header, "127.0.0.1")
	}
	bills := request("/api/cost_statistics/managed"+costStatisticsRange+"&user_id=5&export=true", "personal-reseller", "4")
	require.Equal(t, http.StatusOK, bills.Code)
	require.Contains(t, bills.Body.String(), `"quota":100`)
	require.Contains(t, bills.Body.String(), `"original_quota":99`)
	require.NotContains(t, bills.Body.String(), "agent_cost_ratio")
	require.NotContains(t, bills.Body.String(), "masked-tail")
	foreign := request("/api/cost_statistics/managed"+costStatisticsRange+"&user_id=2", "personal-reseller", "4")
	require.Equal(t, http.StatusForbidden, foreign.Code)
	internal := request("/api/agents/reconciliation"+costStatisticsRange, "personal-reseller", "4")
	require.Contains(t, internal.Body.String(), `"agent_cost_quota":60`)
	require.Contains(t, internal.Body.String(), `"agent_own_quota":20`)
	require.NotContains(t, internal.Body.String(), "customer-b")
	var exports []model.Log
	require.NoError(t, model.LOG_DB.Where("type = ? AND user_id = ?", model.LogTypeManage, 4).Order("id").Find(&exports).Error)
	require.Len(t, exports, 1)
	require.Contains(t, exports[0].Other, `"action":"agent.bills_exported"`)
	require.Contains(t, request("/api/agents/reconciliation"+costStatisticsRange+"&export=true", "personal-reseller", "4").Body.String(), `"success":true`)
	require.NoError(t, model.LOG_DB.Where("type = ? AND user_id = ?", model.LogTypeManage, 4).Order("id").Find(&exports).Error)
	require.Len(t, exports, 2)
	require.Contains(t, exports[1].Other, `"action":"agent.reconciliation_exported"`)
	admin := request("/api/cost_statistics/"+costStatisticsRange+"&agent_id=4", "personal-a", "1")
	require.Contains(t, admin.Body.String(), `"agent_cost_ratio":0.6`)
	require.Contains(t, admin.Body.String(), `"agent_own_quota":20`)
	buyer := request("/api/agents/reconciliation"+costStatisticsRange, "personal-buyer", "5")
	require.NotContains(t, buyer.Body.String(), "agent_cost_ratio")
	require.Contains(t, buyer.Body.String(), `"success":false`)
}

func TestAgentCreditLedgerAPIScope(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	require.NoError(t, model.DB.AutoMigrate(&model.AgentQuotaTransfer{}))
	users := []model.User{
		{Id: 4, Username: "reseller-ledger", AffCode: "l004", Role: common.RoleAgentUser, AccessToken: common.GetPointer("personal-ledger")},
		{Id: 5, Username: "reseller-other", AffCode: "l005", Role: common.RoleAgentUser},
	}
	require.NoError(t, model.DB.Create(&users).Error)
	require.NoError(t, model.UpdateAgentWallet(4, 1, 5000, "add"))
	require.NoError(t, model.UpdateAgentWallet(5, 1, 7777, "add"))
	own := costStatisticsRequest(engine, "/api/agents/transfers?agent_id=5&kind=platform", "personal-ledger", "4", "127.0.0.1")
	require.Contains(t, own.Body.String(), `"net_quota":5000`)
	require.NotContains(t, own.Body.String(), "reseller-other")
	admin := costStatisticsRequest(engine, "/api/admin/agents/transfers?agent_id=5", "personal-a", "1", "127.0.0.1")
	require.Contains(t, admin.Body.String(), `"net_quota":7777`)
	foreign := costStatisticsRequest(engine, "/api/admin/agents/transfers?agent_id=5", "personal-ledger", "4", "127.0.0.1")
	require.NotContains(t, foreign.Body.String(), "7777")
}

func TestAgentSalesInheritedLogsAndCostStatistics(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	require.NoError(t, model.DB.AutoMigrate(&model.ManagedUserRelation{}))
	require.NoError(t, model.DB.Create(&[]model.User{
		{Id: 4, Username: "reseller-parent", DisplayName: "Reseller", AffCode: "a004", Role: common.RoleAgentUser},
		{Id: 5, Username: "reseller-buyer", AffCode: "a005", AgentId: 4},
		{Id: 6, Username: "sales", AffCode: "a006", Role: common.RoleSalesUser, AccessToken: common.GetPointer("sales-key")},
	}).Error)
	require.NoError(t, model.AssignManagedCustomers(6, []int{4}, 1))
	require.NoError(t, model.LOG_DB.Create(&model.Log{UserId: 4, Username: "reseller-parent", Type: model.LogTypeConsume, Quota: 29, CreatedAt: 150, Ip: "192.0.2.18", ChannelId: 30, Other: `{"admin_info":{"key":"private-route"},"token_audit":{"token":"private-token"},"agent_billing":{"cost_ratio":0.3}}`}).Error)
	require.NoError(t, model.LOG_DB.Create(&model.Log{UserId: 5, Username: "reseller-buyer", Type: model.LogTypeConsume, Quota: 71, CreatedAt: 150, Other: `{"agent_billing":{"agent_id":4,"cost_ratio":0.3,"customer_ratio":0.5,"cost_quota":42}}`}).Error)
	request := func(path string) *httptest.ResponseRecorder {
		return costStatisticsRequest(engine, path, "sales-key", "6", "127.0.0.1")
	}
	options := request("/api/user/managed")
	require.Contains(t, options.Body.String(), `"agent_name":"Reseller"`)
	require.NotContains(t, options.Body.String(), "reseller-parent")
	logOptions := request("/api/user/managed?scope=logs")
	require.Contains(t, logOptions.Body.String(), `"username":"reseller-parent"`)
	require.Contains(t, logOptions.Body.String(), `"role":6`)
	require.Contains(t, logOptions.Body.String(), `"agent_name":"Reseller"`)
	for _, path := range []string{"/api/log/managed?user_id=4", "/api/log/managed/stat?user_id=4"} {
		rsp := request(path)
		require.Equal(t, http.StatusOK, rsp.Code)
		require.Contains(t, rsp.Body.String(), `"quota":29`)
		for _, hidden := range []string{"reseller-buyer", "private-route", "private-token", "192.0.2.18", "cost_ratio"} {
			require.NotContains(t, rsp.Body.String(), hidden)
		}
	}
	require.Contains(t, request("/api/log/managed").Body.String(), `"total":2`)
	require.Contains(t, request("/api/log/managed/stat").Body.String(), `"quota":100`)
	for _, path := range []string{"/api/cost_statistics/managed?user_id=4&scope=logs", "/api/data/managed?user_id=4&scope=logs"} {
		require.Equal(t, http.StatusForbidden, request(path).Code)
	}
	for _, path := range []string{"/api/log/managed?user_id=5", "/api/log/managed/stat?user_id=5", "/api/cost_statistics/managed" + costStatisticsRange + "&user_id=5&export=true"} {
		rsp := request(path)
		require.Equal(t, http.StatusOK, rsp.Code)
		require.Contains(t, rsp.Body.String(), `"quota":71`)
		require.NotContains(t, rsp.Body.String(), `"cost_ratio"`)
	}
	require.Equal(t, http.StatusForbidden, request("/api/log/managed?user_id=2").Code)
	admin := func(path string) *httptest.ResponseRecorder {
		return costStatisticsRequest(engine, path, "personal-a", "1", "127.0.0.1")
	}
	require.Contains(t, admin("/api/log/agent-customers").Body.String(), `"agent_name":"Reseller"`)
	for _, path := range []string{"/api/log/?user_id=5", "/api/log/export?user_id=5", "/api/log/stat?user_id=5", "/api/cost_statistics/" + costStatisticsRange + "&user_id=5"} {
		rsp := admin(path)
		require.Contains(t, rsp.Body.String(), `"quota":71`)
		require.NotContains(t, rsp.Body.String(), "customer-b")
	}
	require.NoError(t, model.RemoveManagedCustomer(6, 4))
	require.Equal(t, http.StatusForbidden, request("/api/log/managed?user_id=5").Code)
	require.NoError(t, model.AssignManagedCustomers(6, []int{5}, 1))
	require.NotContains(t, request("/api/user/managed?scope=logs").Body.String(), "reseller-parent")
	require.Equal(t, http.StatusForbidden, request("/api/log/managed?user_id=4").Code)
	require.Equal(t, http.StatusForbidden, request("/api/log/managed/stat?user_id=4").Code)
	require.Contains(t, request("/api/log/managed/stat").Body.String(), `"quota":71`)
}

func TestAgentBatchGroupAPIUsesAuthenticatedResellerAndWritesAudit(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	agent := model.User{Id: 10, Username: "batch-agent", AffCode: "batch-agent", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, AccessToken: common.GetPointer("batch-agent-token"), AgentUserGroups: `{"vip":{"name":"VIP"}}`}
	require.NoError(t, model.DB.Create(&agent).Error)
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", 2).Update("agent_id", agent.Id).Error)
	send := func(token, userID string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/agents/customers/batch-group", strings.NewReader(`{"customer_ids":[2],"user_group":"vip"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("New-Api-User", userID)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		return w
	}
	require.NotContains(t, send("personal-b", "2").Body.String(), `"success":true`)
	w := send("batch-agent-token", "10")
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"success":true,"message":"","data":{"changed":1}}`, w.Body.String())
	var log model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ? AND type = ?", agent.Id, model.LogTypeManage).First(&log).Error)
	require.Contains(t, log.Other, `"action":"agent.customers_group_changed"`)
}
