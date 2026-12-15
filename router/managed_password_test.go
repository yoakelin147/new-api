package router

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func TestManagedPasswordAndCustomerAccount(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	// SQLite :memory: databases are private to each connection.
	pool, err := model.DB.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	users := []model.User{
		{Id: 41, Username: "owner", Role: common.RoleAgentUser, AffCode: "owner", AccessToken: common.GetPointer("owner-test")},
		{Id: 42, Username: "other", Role: common.RoleAgentUser, AffCode: "other", AccessToken: common.GetPointer("other-test")},
		{Id: 43, Username: "admin", Role: common.RoleAdminUser, AffCode: "admin", AccessToken: common.GetPointer("admin-test")},
		{Id: 44, Username: "peer", Role: common.RoleAdminUser, AffCode: "peer"},
		{Id: 45, Username: "buyer", Role: common.RoleCommonUser, AgentId: 41, AffCode: "buyer", DisplayName: "Buyer", Remark: "internal-note", Quota: 160, Password: "existing-hash"},
	}
	require.NoError(t, model.DB.Create(&users).Error)
	call := func(actor int, token, method, path, body string) bool {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("New-Api-User", strconv.Itoa(actor))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		require.NotContains(t, w.Body.String(), "fixture-pass")
		require.NotContains(t, w.Body.String(), "internal-note")
		return w.Code == http.StatusOK && strings.Contains(w.Body.String(), `"success":true`)
	}
	read := func() model.User {
		t.Helper()
		var user model.User
		require.NoError(t, model.DB.First(&user, 45).Error)
		require.Equal(t, "buyer", user.Username)
		require.Equal(t, "internal-note", user.Remark)
		require.Equal(t, 160, user.Quota)
		require.Equal(t, 41, user.AgentId)
		return user
	}
	const account = "/api/agents/customers/45/account"
	const adminReset = "/api/user/45/reset_password"
	const reset = `{"password":"fixture-pass1","confirmed":true}`
	require.False(t, call(42, "other-test", http.MethodPatch, account, reset))
	require.False(t, call(41, "owner-test", http.MethodPatch, account, `{"username":"changed","display_name":"changed"}`))
	require.False(t, call(41, "owner-test", http.MethodPatch, account, `{"password":"fixture-pass1","display_name":"changed"}`))
	require.False(t, call(41, "owner-test", http.MethodPatch, account, `{"password":"short","confirmed":true}`))
	require.Equal(t, "Buyer", read().DisplayName)
	require.True(t, call(41, "owner-test", http.MethodPatch, account, `{"display_name":"New Buyer","agent_remark":"agent-only","password":""}`))
	saved := read()
	require.Equal(t, "New Buyer", saved.DisplayName)
	require.Equal(t, "agent-only", saved.AgentCustomerRemark)
	require.Equal(t, "existing-hash", saved.Password)
	list := costStatisticsRequest(engine, "/api/agents/customers", "owner-test", "41", "127.0.0.1")
	require.Contains(t, list.Body.String(), `"agent_remark":"agent-only"`)
	require.NotContains(t, list.Body.String(), "existing-hash")
	require.NotContains(t, list.Body.String(), "internal-note")
	require.True(t, call(41, "owner-test", http.MethodPatch, account, reset))
	saved = read()
	require.True(t, common.ValidatePasswordAndHash("fixture-pass1", saved.Password))
	require.False(t, call(41, "owner-test", http.MethodPost, adminReset, reset))
	require.False(t, call(43, "admin-test", http.MethodPost, "/api/user/44/reset_password", reset))
	require.False(t, call(43, "admin-test", http.MethodPost, "/api/user/1/reset_password", reset))
	require.False(t, call(43, "admin-test", http.MethodPost, adminReset, `{"password":"fixture-pass2"}`))
	require.False(t, call(43, "admin-test", http.MethodPost, adminReset, `{"password":"","confirmed":true}`))
	require.Equal(t, saved.Password, read().Password)
	require.True(t, call(43, "admin-test", http.MethodPost, adminReset, `{"password":"fixture-pass2","confirmed":true}`))
	final := read()
	require.True(t, common.ValidatePasswordAndHash("fixture-pass2", final.Password))
	require.False(t, common.ValidatePasswordAndHash("fixture-pass1", final.Password))
	require.Equal(t, saved.AgentCustomerRemark, final.AgentCustomerRemark)
	var logs []model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ? AND type = ?", 45, model.LogTypeManage).Order("id").Find(&logs).Error)
	require.Len(t, logs, 3)
	require.Contains(t, logs[1].Other, "agent.customer_password_reset")
	require.Contains(t, logs[2].Other, "user.password_reset")
	for _, log := range logs {
		require.NotContains(t, log.Content+log.Other, "fixture-pass")
		require.NotContains(t, log.Content+log.Other, "agent-only")
		require.NotContains(t, log.Content+log.Other, final.Password)
	}
}
