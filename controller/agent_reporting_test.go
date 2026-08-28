package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func performAgentReportingRequest(t *testing.T, agentID int, path string, handler gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodGet, path, nil)
	context.Set("id", agentID)
	handler(context)
	return recorder
}

func seedAgentReportingUsers(t *testing.T) {
	t.Helper()
	agentA, agentB := 1, 2
	require.NoError(t, model.DB.Create(&[]model.User{
		{Id: agentA, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: agentB, Username: "agent-b", Password: "hash", AffCode: "a2", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: 10, Username: "customer-a", DisplayName: "Customer A", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentA},
		{Id: 11, Username: "customer-a-disabled", Password: "hash", AffCode: "c2", Role: common.RoleCommonUser, Status: common.UserStatusDisabled, AgentId: &agentA},
		{Id: 20, Username: "customer-b", Password: "hash", AffCode: "c3", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentB},
	}).Error)
}

func TestAgentCustomerOptionsOnlyReturnOwnedCustomers(t *testing.T) {
	withAgentControllerTestDatabase(t)
	seedAgentReportingUsers(t)

	recorder := performAgentReportingRequest(t, 1, "/api/agent/customer-options", GetAgentCustomerOptions)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"username":"customer-a"`)
	require.Contains(t, recorder.Body.String(), `"username":"customer-a-disabled"`)
	require.NotContains(t, recorder.Body.String(), "customer-b")
	require.NotContains(t, recorder.Body.String(), "password")
}

func TestAgentLogsAreScopedAndSanitized(t *testing.T) {
	withAgentControllerTestDatabase(t)
	seedAgentReportingUsers(t)
	now := time.Now().Unix()
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		{UserId: 10, Username: "customer-a", Type: model.LogTypeConsume, CreatedAt: now, ChannelId: 7, TokenId: 70, Ip: "192.0.2.10", ModelName: "owned-model", Other: `{"admin_info":{"secret":"hidden"},"safe":"visible"}`},
		{UserId: 20, Username: "customer-b", Type: model.LogTypeConsume, CreatedAt: now, ChannelId: 8, TokenId: 80, Ip: "192.0.2.20", ModelName: "foreign-model"},
	}).Error)

	owned := performAgentReportingRequest(t, 1, "/api/agent/logs?user_id=10&p=1&page_size=20", GetAgentCustomerLogs)
	require.Equal(t, http.StatusOK, owned.Code)
	require.Contains(t, owned.Body.String(), "owned-model")
	require.NotContains(t, owned.Body.String(), "foreign-model")
	require.NotContains(t, owned.Body.String(), "admin_info")
	require.NotContains(t, owned.Body.String(), "192.0.2.10")
	require.Contains(t, owned.Body.String(), `"channel":0`)
	require.Contains(t, owned.Body.String(), `"token_id":0`)

	forbidden := performAgentReportingRequest(t, 1, "/api/agent/logs?user_id=20&p=1&page_size=20", GetAgentCustomerLogs)
	require.Equal(t, http.StatusForbidden, forbidden.Code)
	require.NotContains(t, forbidden.Body.String(), "foreign-model")
}

func TestAgentManageLogsPreserveLocalizedOperationDescriptor(t *testing.T) {
	withAgentControllerTestDatabase(t)
	seedAgentReportingUsers(t)
	now := time.Now().Unix()
	require.NoError(t, model.LOG_DB.Create(&model.Log{
		UserId: 10, Username: "customer-a", Type: model.LogTypeManage, CreatedAt: now,
		Content: "Updated agent customer customer-a (ID: 10)",
		Other:   `{"op":{"action":"agent.customer.update","params":{"id":10,"username":"customer-a"}},"admin_info":{"admin_id":1},"audit_info":{"route":"/api/agent/customers/10"}}`,
		Ip:      "192.0.2.10", ChannelId: 7, TokenId: 70,
	}).Error)

	recorder := performAgentReportingRequest(t, 1, "/api/agent/logs?user_id=10&type=3&p=1&page_size=20", GetAgentCustomerLogs)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), "agent.customer.update")
	require.Contains(t, recorder.Body.String(), "customer-a")
	require.NotContains(t, recorder.Body.String(), "admin_info")
	require.NotContains(t, recorder.Body.String(), "audit_info")
	require.NotContains(t, recorder.Body.String(), "192.0.2.10")
	require.Contains(t, recorder.Body.String(), `"channel":0`)
	require.Contains(t, recorder.Body.String(), `"token_id":0`)
}

func TestAgentCostStatisticsAreScopedAndHideChannels(t *testing.T) {
	withAgentControllerTestDatabase(t)
	seedAgentReportingUsers(t)
	now := time.Now().Unix()
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		{UserId: 10, Username: "customer-a", Type: model.LogTypeConsume, CreatedAt: now, TokenId: 10, TokenName: "owned-token", ModelName: "owned-model", ChannelId: 7, Quota: 125, PromptTokens: 10, CompletionTokens: 5},
		{UserId: 20, Username: "customer-b", Type: model.LogTypeConsume, CreatedAt: now, TokenId: 20, TokenName: "foreign-token", ModelName: "foreign-model", ChannelId: 8, Quota: 900},
	}).Error)

	path := fmt.Sprintf("/api/agent/cost-statistics?period=custom&start_timestamp=%d&end_timestamp=%d&p=1&page_size=20", now-60, now+60)
	recorder := performAgentReportingRequest(t, 1, path, GetAgentCustomerCostStatistics)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"username":"customer-a"`)
	require.Contains(t, recorder.Body.String(), `"quota":125`)
	require.NotContains(t, recorder.Body.String(), "customer-b")
	require.NotContains(t, recorder.Body.String(), "foreign-model")
	require.Contains(t, recorder.Body.String(), `"channel_id":0`)
	require.Contains(t, recorder.Body.String(), `"channel_name":""`)

	forbiddenPath := path + "&user_id=20"
	forbidden := performAgentReportingRequest(t, 1, forbiddenPath, GetAgentCustomerCostStatistics)
	require.Equal(t, http.StatusForbidden, forbidden.Code)
}

func TestAgentReportingEmptyCustomerScopeReturnsNoData(t *testing.T) {
	withAgentControllerTestDatabase(t)
	require.NoError(t, model.DB.Create(&model.User{Id: 1, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled}).Error)
	now := time.Now().Unix()
	require.NoError(t, model.LOG_DB.Create(&model.Log{UserId: 1, Username: "agent-a", Type: model.LogTypeConsume, CreatedAt: now, ModelName: "agent-own-log", Quota: 999}).Error)

	logs := performAgentReportingRequest(t, 1, "/api/agent/logs?p=1&page_size=20", GetAgentCustomerLogs)
	require.Equal(t, http.StatusOK, logs.Code)
	require.Contains(t, logs.Body.String(), `"total":0`)
	require.NotContains(t, logs.Body.String(), "agent-own-log")

	costPath := fmt.Sprintf("/api/agent/cost-statistics?period=custom&start_timestamp=%d&end_timestamp=%d&p=1&page_size=20", now-60, now+60)
	cost := performAgentReportingRequest(t, 1, costPath, GetAgentCustomerCostStatistics)
	require.Equal(t, http.StatusOK, cost.Code)
	require.Contains(t, cost.Body.String(), `"total":0`)
	require.Contains(t, cost.Body.String(), `"quota":0`)
	require.NotContains(t, cost.Body.String(), "agent-own-log")
}

func TestAgentDashboardDataIsScopedToOwnedCustomers(t *testing.T) {
	withAgentControllerTestDatabase(t)
	seedAgentReportingUsers(t)
	require.NoError(t, model.DB.AutoMigrate(&model.QuotaData{}))
	require.NoError(t, model.DB.Create(&[]model.QuotaData{
		{UserID: 10, Username: "customer-a", ModelName: "owned-model", CreatedAt: 3600, Count: 2, Quota: 100, TokenUsed: 20},
		{UserID: 20, Username: "customer-b", ModelName: "foreign-model", CreatedAt: 3600, Count: 9, Quota: 900, TokenUsed: 90},
	}).Error)
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		{UserId: 10, Username: "customer-a", Type: model.LogTypeConsume, CreatedAt: 3600, TokenId: 10, TokenName: "owned-key", Quota: 100, PromptTokens: 10, CompletionTokens: 10},
		{UserId: 20, Username: "customer-b", Type: model.LogTypeConsume, CreatedAt: 3600, TokenId: 20, TokenName: "foreign-key", Quota: 900, PromptTokens: 90},
	}).Error)

	models := performAgentReportingRequest(t, 1, "/api/agent/data?start_timestamp=3600&end_timestamp=7200", GetAgentQuotaDates)
	require.Equal(t, http.StatusOK, models.Code)
	require.Contains(t, models.Body.String(), "owned-model")
	require.NotContains(t, models.Body.String(), "foreign-model")

	keys := performAgentReportingRequest(t, 1, "/api/agent/data/tokens?start_timestamp=3600&end_timestamp=7200", GetAgentTokenQuotaDates)
	require.Equal(t, http.StatusOK, keys.Code)
	require.Contains(t, keys.Body.String(), "owned-key")
	require.NotContains(t, keys.Body.String(), "foreign-key")

	forbidden := performAgentReportingRequest(t, 1, "/api/agent/data?user_id=20&start_timestamp=3600&end_timestamp=7200", GetAgentQuotaDates)
	require.Equal(t, http.StatusForbidden, forbidden.Code)
}
