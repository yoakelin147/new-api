package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func withAgentControllerTestDatabase(t *testing.T) {
	t.Helper()
	previousDB := model.DB
	previousLogDB := model.LOG_DB
	previousRedisEnabled := common.RedisEnabled
	dsn := fmt.Sprintf("file:agent-controller-%d?mode=memory&cache=shared", time.Now().UnixNano())
	testDB, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	model.DB = testDB
	model.LOG_DB = testDB
	common.RedisEnabled = false
	require.NoError(t, testDB.AutoMigrate(&model.User{}, &model.Token{}, &model.AgentQuotaLedger{}, &model.Log{}, &model.ManagedUserRelation{}, &model.TwoFABackupCode{}, &model.TwoFA{}, &model.PasskeyCredential{}, &model.UserOAuthBinding{}))
	t.Cleanup(func() {
		model.DB = previousDB
		model.LOG_DB = previousLogDB
		common.RedisEnabled = previousRedisEnabled
	})
}

func agentControllerRouter(agentID int) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("id", agentID)
		c.Next()
	})
	router.POST("/customers", CreateAgentCustomer)
	router.GET("/customers", GetAgentCustomers)
	router.GET("/customers/:id", GetAgentCustomer)
	router.PUT("/customers/:id", UpdateAgentCustomer)
	router.DELETE("/customers/:id", DeleteAgentCustomer)
	router.POST("/customers/:id/quota", TransferAgentCustomerQuota)
	router.GET("/ledger", GetAgentLedger)
	return router
}

func TestAgentCustomerTokenManagementRoutesAreNotExposed(t *testing.T) {
	withAgentControllerTestDatabase(t)
	router := agentControllerRouter(1)

	for _, request := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/customers/10/tokens", nil),
		httptest.NewRequest(http.MethodPost, "/customers/10/tokens", strings.NewReader(`{"name":"blocked"}`)),
		httptest.NewRequest(http.MethodDelete, "/customers/10/tokens/1", nil),
	} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		require.Equal(t, http.StatusNotFound, recorder.Code)
	}
}

func operationAuditActions(t *testing.T, userID int) []string {
	t.Helper()
	var logs []model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ? AND type = ?", userID, model.LogTypeManage).Order("id asc").Find(&logs).Error)
	actions := make([]string, 0, len(logs))
	for _, log := range logs {
		other, err := common.StrToMap(log.Other)
		require.NoError(t, err)
		op, ok := other["op"].(map[string]interface{})
		require.True(t, ok)
		action, ok := op["action"].(string)
		require.True(t, ok)
		actions = append(actions, action)
	}
	return actions
}

func TestAgentCustomerOperationsWriteManageLogs(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agentID := 1
	require.NoError(t, model.DB.Create(&model.User{
		Id: agentID, Username: "agent-a", Password: "hash", Role: common.RoleAgentUser,
		Status: common.UserStatusEnabled, Quota: 1000,
	}).Error)

	create := httptest.NewRequest(http.MethodPost, "/customers", strings.NewReader(`{"username":"customer-a","password":"password"}`))
	create.Header.Set("Content-Type", "application/json")
	createRecorder := httptest.NewRecorder()
	agentControllerRouter(agentID).ServeHTTP(createRecorder, create)
	require.Contains(t, createRecorder.Body.String(), `"success":true`)
	var customer model.User
	require.NoError(t, model.DB.Where("username = ?", "customer-a").First(&customer).Error)

	disable := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/customers/%d", customer.Id), strings.NewReader(`{"status":2}`))
	disable.Header.Set("Content-Type", "application/json")
	disableRecorder := httptest.NewRecorder()
	agentControllerRouter(agentID).ServeHTTP(disableRecorder, disable)
	require.Contains(t, disableRecorder.Body.String(), `"success":true`)

	quota := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/customers/%d/quota", customer.Id), strings.NewReader(`{"amount":100,"operation":"allocate","request_key":"audit-key-1"}`))
	quota.Header.Set("Content-Type", "application/json")
	quotaRecorder := httptest.NewRecorder()
	agentControllerRouter(agentID).ServeHTTP(quotaRecorder, quota)
	require.Contains(t, quotaRecorder.Body.String(), `"success":true`)

	quotaRetry := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/customers/%d/quota", customer.Id), strings.NewReader(`{"amount":100,"operation":"allocate","request_key":"audit-key-1"}`))
	quotaRetry.Header.Set("Content-Type", "application/json")
	quotaRetryRecorder := httptest.NewRecorder()
	agentControllerRouter(agentID).ServeHTTP(quotaRetryRecorder, quotaRetry)
	require.Contains(t, quotaRetryRecorder.Body.String(), `"success":true`)

	actions := operationAuditActions(t, customer.Id)
	require.Equal(t, []string{"agent.customer.create", "agent.customer.disable", "agent.customer.quota_allocate"}, actions)
	var auditLogs []model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ? AND type = ?", customer.Id, model.LogTypeManage).Find(&auditLogs).Error)
	var quotaLog model.Log
	for _, auditLog := range auditLogs {
		require.NotContains(t, auditLog.Other, "sk-")
		if strings.Contains(auditLog.Other, "agent.customer.quota_allocate") {
			quotaLog = auditLog
		}
	}
	require.NotZero(t, quotaLog.Id)
	require.Contains(t, quotaLog.Content, logger.FormatQuota(100))
	require.NotContains(t, quotaLog.Content, " quota ")
	other, err := common.StrToMap(quotaLog.Other)
	require.NoError(t, err)
	op := other["op"].(map[string]interface{})
	params := op["params"].(map[string]interface{})
	require.Equal(t, float64(100), params["amount_quota"])
}

func TestAgentCustomerQuotaOverrideWritesAuditWithBalanceChange(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agentID := 1
	require.NoError(t, model.DB.Create(&model.User{
		Id: agentID, Username: "agent-a", Password: "hash", AffCode: "agent-a", Role: common.RoleAgentUser,
		Status: common.UserStatusEnabled, Quota: 1000,
	}).Error)
	require.NoError(t, model.DB.Create(&model.User{
		Id: 10, Username: "customer-a", Password: "hash", AffCode: "customer-a", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Quota: 100, AgentId: &agentID,
	}).Error)

	request := httptest.NewRequest(http.MethodPost, "/customers/10/quota", strings.NewReader(`{"amount":300,"operation":"override","request_key":"override-audit"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	agentControllerRouter(agentID).ServeHTTP(recorder, request)

	require.Contains(t, recorder.Body.String(), `"success":true`)
	var log model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ? AND type = ?", 10, model.LogTypeManage).Order("id desc").First(&log).Error)
	require.Contains(t, log.Other, "agent.customer.quota_override")
	other, err := common.StrToMap(log.Other)
	require.NoError(t, err)
	op := other["op"].(map[string]interface{})
	params := op["params"].(map[string]interface{})
	require.Equal(t, float64(100), params["from_quota"])
	require.Equal(t, float64(300), params["to_quota"])
}

func TestAgentCustomerQuotaRejectsNegativeOverrideAtRequestBoundary(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agentID := 1
	require.NoError(t, model.DB.Create(&model.User{
		Id: agentID, Username: "agent-a", Password: "hash", AffCode: "agent-a", Role: common.RoleAgentUser,
		Status: common.UserStatusEnabled, Quota: 1000,
	}).Error)
	require.NoError(t, model.DB.Create(&model.User{
		Id: 10, Username: "customer-a", Password: "hash", AffCode: "customer-a", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Quota: 100, AgentId: &agentID,
	}).Error)

	request := httptest.NewRequest(http.MethodPost, "/customers/10/quota", strings.NewReader(`{"amount":-1,"operation":"override","request_key":"negative-override"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	agentControllerRouter(agentID).ServeHTTP(recorder, request)

	require.Contains(t, recorder.Body.String(), `"success":false`)
	require.Contains(t, recorder.Body.String(), "额度金额无效")
	var agent, customer model.User
	require.NoError(t, model.DB.First(&agent, agentID).Error)
	require.NoError(t, model.DB.First(&customer, 10).Error)
	require.Equal(t, 1000, agent.Quota)
	require.Equal(t, 100, customer.Quota)
}

func TestAgentCustomerUpdateAlwaysKeepsDefaultGroup(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agentID := 1
	require.NoError(t, model.DB.Create(&model.User{
		Id: agentID, Username: "agent-a", Password: "hash", AffCode: "agent-group",
		Role: common.RoleAgentUser, Status: common.UserStatusEnabled,
	}).Error)
	require.NoError(t, model.DB.Create(&model.User{
		Id: 10, Username: "customer-a", Password: "hash", AffCode: "customer-group",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
		Group: "default", AgentId: &agentID,
	}).Error)

	request := httptest.NewRequest(http.MethodPut, "/customers/10", strings.NewReader(`{"group":"vip","display_name":"Customer"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	agentControllerRouter(agentID).ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	var customer model.User
	require.NoError(t, model.DB.First(&customer, 10).Error)
	require.Equal(t, "default", customer.Group)
}

func TestAgentLedgerReturnsCustomerUsernameWithPaginationAndSearch(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agentID := 1
	require.NoError(t, model.DB.Create(&[]model.User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: 10, Username: "alice", DisplayName: "Alice Customer", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID},
		{Id: 11, Username: "bob", Password: "hash", AffCode: "c2", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID},
	}).Error)
	require.NoError(t, model.DB.Create(&[]model.AgentQuotaLedger{
		{AgentId: agentID, CustomerUserId: 10, Operation: model.AgentQuotaAllocate, Amount: 100, OperatorId: agentID},
		{AgentId: agentID, CustomerUserId: 11, Operation: model.AgentQuotaReclaim, Amount: 50, OperatorId: agentID},
	}).Error)

	request := httptest.NewRequest(http.MethodGet, "/ledger?p=1&page_size=1&keyword=Alice&operation=allocate", nil)
	recorder := httptest.NewRecorder()
	agentControllerRouter(agentID).ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"total":1`)
	require.Contains(t, recorder.Body.String(), `"customer_username":"alice"`)
	require.NotContains(t, recorder.Body.String(), `"customer_username":"bob"`)
}

func TestAgentCustomerDeleteAuditKeepsUsernameAfterHardDelete(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agentID := 1
	require.NoError(t, model.DB.Create(&model.User{
		Id: agentID, Username: "agent-a", Password: "hash", AffCode: "agent-delete", Role: common.RoleAgentUser, Status: common.UserStatusEnabled,
	}).Error)
	customer := &model.User{Id: 10, Username: "customer-to-delete", Password: "hash", AffCode: "customer-delete", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID}
	require.NoError(t, model.DB.Create(customer).Error)

	request := httptest.NewRequest(http.MethodDelete, "/customers/10", nil)
	recorder := httptest.NewRecorder()
	agentControllerRouter(agentID).ServeHTTP(recorder, request)
	require.Contains(t, recorder.Body.String(), `"success":true`)

	var log model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ? AND type = ?", 10, model.LogTypeManage).Order("id desc").First(&log).Error)
	require.Equal(t, "customer-to-delete", log.Username)
	require.Contains(t, log.Content, "customer-to-delete")
	require.Contains(t, log.Other, "agent.customer.delete")
}

func TestUpdateAgentCustomerPricingFailureDoesNotPartiallyUpdateProfile(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agent := &model.User{Id: 1, Username: "agent-a", Password: "password", Role: common.RoleAgentUser, Status: common.UserStatusEnabled}
	require.NoError(t, model.CreateAgent(agent))
	customer := &model.User{Username: "customer-a", Password: "password", DisplayName: "Original"}
	require.NoError(t, model.CreateAgentCustomer(agent.Id, customer))

	request := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/customers/%d", customer.Id), strings.NewReader(`{"display_name":"Changed","group_ratios":{"default":0.5}}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	agentControllerRouter(agent.Id).ServeHTTP(recorder, request)

	require.Contains(t, recorder.Body.String(), `"success":false`)
	stored, err := model.GetAgentCustomer(agent.Id, customer.Id)
	require.NoError(t, err)
	require.Equal(t, "Original", stored.DisplayName)
}

func TestGetAgentCustomersAppliesStatusAndGroupFilters(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agentID := 1
	require.NoError(t, model.DB.Create(&[]model.User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: 10, Username: "enabled-default", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default", AgentId: &agentID},
		{Id: 11, Username: "disabled-default", Password: "hash", AffCode: "c2", Role: common.RoleCommonUser, Status: common.UserStatusDisabled, Group: "default", AgentId: &agentID},
		{Id: 12, Username: "enabled-vip", Password: "hash", AffCode: "c3", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "vip", AgentId: &agentID},
	}).Error)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/customers?status=1&group=default", nil)
	agentControllerRouter(agentID).ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), "enabled-default")
	require.NotContains(t, recorder.Body.String(), "disabled-default")
	require.NotContains(t, recorder.Body.String(), "enabled-vip")
	require.Contains(t, recorder.Body.String(), `"total":1`)
}

func adminAgentControllerRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/agents/:id/customers", AdminListAgentCustomers)
	router.GET("/agents/:id/customers/:customer_id", AdminGetAgentCustomer)
	router.PUT("/agents/:id/customers/:customer_id", AdminUpdateAgentCustomer)
	router.DELETE("/agents/:id/customers/:customer_id", AdminDeleteAgentCustomer)
	router.PUT("/agents/:id", AdminUpdateAgent)
	return router
}

func TestAdminAgentCustomersAreScopedAndCanBeManaged(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agentA, agentB := 1, 2
	require.NoError(t, model.DB.Create(&[]model.User{
		{Id: agentA, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: agentB, Username: "agent-b", Password: "hash", AffCode: "a2", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: 10, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default", AgentId: &agentA},
		{Id: 11, Username: "customer-a2", Password: "hash", AffCode: "c2", Role: common.RoleCommonUser, Status: common.UserStatusDisabled, Group: "default", AgentId: &agentA},
		{Id: 20, Username: "customer-b", Password: "hash", AffCode: "c3", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default", AgentId: &agentB},
	}).Error)

	listRecorder := httptest.NewRecorder()
	adminAgentControllerRouter().ServeHTTP(listRecorder, httptest.NewRequest(http.MethodGet, "/agents/1/customers?status=1", nil))
	require.Equal(t, http.StatusOK, listRecorder.Code)
	require.Contains(t, listRecorder.Body.String(), "customer-a")
	require.NotContains(t, listRecorder.Body.String(), "customer-a2")
	require.NotContains(t, listRecorder.Body.String(), "customer-b")
	require.Contains(t, listRecorder.Body.String(), `"total":1`)

	updateRequest := httptest.NewRequest(http.MethodPut, "/agents/1/customers/10", strings.NewReader(`{"display_name":"Managed customer","role":100,"agent_id":2}`))
	updateRequest.Header.Set("Content-Type", "application/json")
	updateRecorder := httptest.NewRecorder()
	adminAgentControllerRouter().ServeHTTP(updateRecorder, updateRequest)
	require.Equal(t, http.StatusOK, updateRecorder.Code)
	var updated model.User
	require.NoError(t, model.DB.First(&updated, 10).Error)
	require.Equal(t, "Managed customer", updated.DisplayName)
	require.Equal(t, common.RoleCommonUser, updated.Role)
	require.NotNil(t, updated.AgentId)
	require.Equal(t, agentA, *updated.AgentId)

	crossAgentRecorder := httptest.NewRecorder()
	adminAgentControllerRouter().ServeHTTP(crossAgentRecorder, httptest.NewRequest(http.MethodGet, "/agents/1/customers/20", nil))
	require.Contains(t, crossAgentRecorder.Body.String(), `"success":false`)
	require.NotContains(t, crossAgentRecorder.Body.String(), "customer-b")
}

func TestAdminDeleteAgentCustomerKeepsQuotaGuard(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agentID := 1
	require.NoError(t, model.DB.Create(&model.User{
		Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled,
	}).Error)
	require.NoError(t, model.DB.Create(&model.User{
		Id: 10, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID, Quota: 1,
	}).Error)

	recorder := httptest.NewRecorder()
	adminAgentControllerRouter().ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/agents/1/customers/10", nil))
	require.Contains(t, recorder.Body.String(), `"success":false`)
	var customer model.User
	require.NoError(t, model.DB.First(&customer, 10).Error)
}

func TestCreateAgentCustomerIgnoresForgedAgentID(t *testing.T) {
	withAgentControllerTestDatabase(t)
	require.NoError(t, model.DB.Create(&[]model.User{
		{Id: 1, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, AgentMinRatio: 1},
		{Id: 2, Username: "agent-b", Password: "hash", AffCode: "a2", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, AgentMinRatio: 1},
	}).Error)

	request := httptest.NewRequest(http.MethodPost, "/customers", strings.NewReader(`{"username":"customer-a","password":"password","agent_ratio":1,"agent_id":2}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	agentControllerRouter(1).ServeHTTP(recorder, request)

	require.Contains(t, recorder.Body.String(), `"success":true`)
	var customer model.User
	require.NoError(t, model.DB.Where("username = ?", "customer-a").First(&customer).Error)
	require.NotNil(t, customer.AgentId)
	require.Equal(t, 1, *customer.AgentId)
	require.Equal(t, common.RoleCommonUser, customer.Role)
}

func TestCreateAgentCustomerUsesDefaultGroupAndLocalizesDuplicateUsername(t *testing.T) {
	withAgentControllerTestDatabase(t)
	previousTranslateMessage := common.TranslateMessage
	common.TranslateMessage = func(_ *gin.Context, key string, _ ...map[string]any) string {
		if key == i18n.MsgUserExists {
			return "用户名已存在，或已注销"
		}
		return key
	}
	t.Cleanup(func() { common.TranslateMessage = previousTranslateMessage })
	agentID := 1
	require.NoError(t, model.DB.Create(&model.User{
		Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1",
		Role: common.RoleAgentUser, Status: common.UserStatusEnabled,
	}).Error)
	require.NoError(t, model.DB.Create(&model.User{
		Id: 2, Username: "existing-customer", Password: "hash", AffCode: "c1",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)

	duplicateRequest := httptest.NewRequest(http.MethodPost, "/customers", strings.NewReader(`{"username":"existing-customer","password":"password","group":"vip"}`))
	duplicateRequest.Header.Set("Content-Type", "application/json")
	duplicateRecorder := httptest.NewRecorder()
	agentControllerRouter(agentID).ServeHTTP(duplicateRecorder, duplicateRequest)
	require.Contains(t, duplicateRecorder.Body.String(), "用户名已存在，或已注销")
	require.NotContains(t, duplicateRecorder.Body.String(), "duplicate key")

	createRequest := httptest.NewRequest(http.MethodPost, "/customers", strings.NewReader(`{"username":"new-customer","password":"password","group":"vip"}`))
	createRequest.Header.Set("Content-Type", "application/json")
	createRecorder := httptest.NewRecorder()
	agentControllerRouter(agentID).ServeHTTP(createRecorder, createRequest)
	require.Contains(t, createRecorder.Body.String(), `"success":true`)
	var customer model.User
	require.NoError(t, model.DB.Where("username = ?", "new-customer").First(&customer).Error)
	require.Equal(t, "default", customer.Group)
}

func TestCreateUserCreatesAgentWithPlatformRatiosAndNoRegistrationBonus(t *testing.T) {
	withAgentControllerTestDatabase(t)
	previousQuota := common.QuotaForNewUser
	previousRedisEnabled := common.RedisEnabled
	common.QuotaForNewUser = 999
	common.RedisEnabled = false
	t.Cleanup(func() {
		common.QuotaForNewUser = previousQuota
		common.RedisEnabled = previousRedisEnabled
	})

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", common.RoleRootUser)
		c.Next()
	})
	router.POST("/users", CreateUser)
	request := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(`{"username":"agent-from-users","password":"password","role":6}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	require.Contains(t, recorder.Body.String(), `"success":true`)
	var agent model.User
	require.NoError(t, model.DB.Where("username = ?", "agent-from-users").First(&agent).Error)
	require.Equal(t, common.RoleAgentUser, agent.Role)
	require.Zero(t, agent.Quota)
	ratios, err := model.GetAgentGroupRatios(agent.Id)
	require.NoError(t, err)
	require.Equal(t, map[string]float64{"default": 1, "vip": 1}, ratios)
}

func TestGetAgentCustomerRejectsCrossAgentAccessAndUsesResponseAllowlist(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agentA, agentB := 1, 2
	require.NoError(t, model.DB.Create(&[]model.User{
		{Id: agentA, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: agentB, Username: "agent-b", Password: "hash", AffCode: "a2", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: 10, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentA, GitHubId: "private-oauth-id", Setting: `{"private":true}`},
		{Id: 20, Username: "customer-b", Password: "hash", AffCode: "c2", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentB},
	}).Error)

	allowedRecorder := httptest.NewRecorder()
	agentControllerRouter(agentA).ServeHTTP(allowedRecorder, httptest.NewRequest(http.MethodGet, "/customers/10", nil))
	require.Contains(t, allowedRecorder.Body.String(), `"success":true`)
	require.NotContains(t, allowedRecorder.Body.String(), "private-oauth-id")
	require.NotContains(t, allowedRecorder.Body.String(), "setting")
	require.NotContains(t, allowedRecorder.Body.String(), "agent_ratio")

	deniedRecorder := httptest.NewRecorder()
	agentControllerRouter(agentA).ServeHTTP(deniedRecorder, httptest.NewRequest(http.MethodGet, "/customers/20", nil))
	require.Contains(t, deniedRecorder.Body.String(), `"success":false`)
	require.NotContains(t, deniedRecorder.Body.String(), "customer-b")
}

func TestAdminUpdateAgentOnlyChangesGroupPricing(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agent := model.User{
		Id:          1,
		Username:    "agent-a",
		Password:    "hash",
		AffCode:     "a1",
		Role:        common.RoleAgentUser,
		Status:      common.UserStatusEnabled,
		DisplayName: "Agent A",
	}
	require.NoError(t, model.DB.Create(&agent).Error)

	request := httptest.NewRequest(
		http.MethodPut,
		"/agents/1",
		strings.NewReader(`{"status":2,"display_name":"forged","group_ratios":{"default":0.75}}`),
	)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	adminAgentControllerRouter().ServeHTTP(recorder, request)

	require.Contains(t, recorder.Body.String(), `"success":true`)
	var stored model.User
	require.NoError(t, model.DB.First(&stored, agent.Id).Error)
	require.Equal(t, common.UserStatusEnabled, stored.Status)
	require.Equal(t, "Agent A", stored.DisplayName)
	ratios, err := model.GetAgentGroupRatios(agent.Id)
	require.NoError(t, err)
	require.Equal(t, 0.75, ratios["default"])
}

func TestAdminUpdateAgentExplicitlyAssignsHiddenGroup(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agent := model.User{Id: 1, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled}
	require.NoError(t, model.DB.Create(&agent).Error)

	request := httptest.NewRequest(http.MethodPut, "/agents/1", strings.NewReader(`{"group_ratios":{"default":0.75,"vip":1,"svip":1.2},"extra_groups":["svip"]}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	adminAgentControllerRouter().ServeHTTP(recorder, request)

	require.Contains(t, recorder.Body.String(), `"success":true`)
	saved, err := model.GetAgentByID(agent.Id)
	require.NoError(t, err)
	require.True(t, model.AgentGroupAllowed(saved.AgentGroupRatios, "svip"))
}

func TestAdminAgentStatisticsRemainScopedToSelectedAgent(t *testing.T) {
	withAgentControllerTestDatabase(t)
	agentA, agentB := 1, 2
	require.NoError(t, model.DB.Create(&[]model.User{
		{Id: agentA, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: agentB, Username: "agent-b", Password: "hash", AffCode: "a2", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: 10, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentA},
		{Id: 20, Username: "customer-b", Password: "hash", AffCode: "c2", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentB},
	}).Error)
	now := time.Now().Unix()
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		{UserId: 10, Username: "customer-a", Type: model.LogTypeConsume, CreatedAt: now, ModelName: "model-a", Quota: 100},
		{UserId: 20, Username: "customer-b", Type: model.LogTypeConsume, CreatedAt: now, ModelName: "model-b", Quota: 900},
	}).Error)

	request := httptest.NewRequest(http.MethodGet, "/statistics?period=month", nil)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = request
	getAgentStatisticsForID(context, agentA, true)

	require.Contains(t, recorder.Body.String(), `"quota":100`)
	require.Contains(t, recorder.Body.String(), "customer-a")
	require.NotContains(t, recorder.Body.String(), "customer-b")
	require.NotContains(t, recorder.Body.String(), "model-b")
}
