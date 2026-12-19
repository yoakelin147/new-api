package router

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAgentCustomerStatusAndAudit(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	db := model.DB
	require.NoError(t, db.AutoMigrate(&model.AgentQuotaTransfer{}))
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	pass, err := common.Password2Hash("test-password")
	require.NoError(t, err)
	users := []model.User{
		{Id: 41, Username: "east", AffCode: "east", Role: common.RoleAgentUser, Quota: 1000, AgentPricing: `{"default":{"cost":1}}`},
		{Id: 42, Username: "west", AffCode: "west", Role: common.RoleAgentUser},
		{Id: 43, Username: "sales", AffCode: "sales", Role: common.RoleSalesUser},
		{Id: 44, Username: "buyer", AffCode: "buyer", Password: pass, AgentId: 41, Quota: 80, UsedQuota: 20, LastLoginAt: 567, AgentHeldQuota: 3},
		{Id: 45, Username: "other", AffCode: "other", AgentId: 42},
		{Id: 46, Username: "legacy", AffCode: "legacy", AgentId: 41, Status: common.UserStatusDisabled, Quota: 25},
	}
	for i := range users {
		users[i].AccessToken = common.GetPointer("fixture-" + strconv.Itoa(users[i].Id))
	}
	require.NoError(t, db.Create(&users).Error)
	require.NoError(t, db.Create(&model.Token{UserId: 44, Key: "sampletoken", Name: "client", UnlimitedQuota: true}).Error)
	const endpoint = "/api/agents/customers"
	run := func(id int, method, path, body string, success bool) string {
		t.Helper()
		token := "fixture-" + strconv.Itoa(id)
		if id == 1 {
			token = "personal-a"
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("New-Api-User", strconv.Itoa(id))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		var result struct {
			Success bool `json:"success"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &result), w.Body.String())
		require.Equal(t, success, result.Success, w.Body.String())
		return w.Body.String()
	}
	// Signed customer handles, pagination and a stable wallet snapshot.
	list := run(41, "GET", endpoint+"?sort=quota&order=desc&page_size=1", "", true)
	var page struct {
		Data struct {
			Items []struct {
				ID       string `json:"id"`
				Username string `json:"username"`
				Used     int    `json:"used_quota"`
				Login    int64  `json:"last_login_at"`
			} `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, common.UnmarshalJsonStr(list, &page))
	require.Len(t, page.Data.Items, 1)
	first := page.Data.Items[0]
	require.Equal(t, "buyer", first.Username)
	require.Equal(t, 20, first.Used)
	require.Equal(t, int64(567), first.Login)
	require.True(t, strings.HasPrefix(first.ID, "u_"))
	require.NotContains(t, list, "agent_disabled_by")
	run(41, "GET", endpoint+"?sort=wrong", "", false)
	run(41, "GET", endpoint+"?sort=quota&order=wrong", "", false)
	path := endpoint + "/" + first.ID
	const disable = `{"status":2,"confirmed":true}`
	const enable = `{"status":1,"confirmed":true}`
	for _, body := range []string{`{"status":2}`, `{"status":3,"confirmed":true}`, `{"status":2,"confirmed":true,"user_group":""}`, `{"status":2,"confirmed":true,"group_ratios":{}}`} {
		run(41, "PATCH", path, body, false)
	}
	for _, op := range []struct {
		actor  int
		target string
	}{{41, "1"}, {41, "41"}, {41, "45"}, {42, "44"}, {42, first.ID}, {43, "44"}, {44, "44"}} {
		run(op.actor, "PATCH", endpoint+"/"+op.target, disable, false)
	}
	run(41, "PATCH", endpoint+"/46", disable, false)
	run(41, "PATCH", endpoint+"/46", enable, false)
	// Exercise authenticated middleware locally; none of these handlers contact an upstream.
	engine.GET("/session-fixture", func(c *gin.Context) {
		s := sessions.Default(c)
		s.Set("id", 44)
		s.Set("username", "buyer")
		s.Set("role", common.RoleCommonUser)
		s.Set("status", common.UserStatusEnabled)
		require.NoError(t, s.Save())
		c.Status(http.StatusNoContent)
	})
	allow := func(c *gin.Context) { c.String(200, "allowed") }
	engine.GET("/private-fixture", middleware.UserAuth(), allow)
	engine.GET("/hybrid-fixture", middleware.TokenOrUserAuth(), allow)
	engine.GET("/relay-fixture", middleware.TokenAuth(), allow)
	engine.GET("/readonly-fixture", middleware.TokenAuthReadOnly(), allow)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest("GET", "/session-fixture", nil))
	cookies := w.Result().Cookies()
	require.NotEmpty(t, cookies)
	assertAccess := func(allowed bool) {
		t.Helper()
		for _, route := range []string{"/private-fixture", "/hybrid-fixture", "/relay-fixture", "/readonly-fixture"} {
			req := httptest.NewRequest("GET", route, nil)
			req.Header.Set("New-Api-User", "44")
			if route == "/relay-fixture" || route == "/readonly-fixture" {
				req.Header.Set("Authorization", "Bearer sampletoken")
			} else {
				for _, cookie := range cookies {
					req.AddCookie(cookie)
				}
			}
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, req)
			require.Equal(t, allowed, w.Body.String() == "allowed", route+" "+w.Body.String())
		}
		buyer := model.User{Username: "buyer", Password: "test-password"}
		require.Equal(t, allowed, buyer.ValidateAndFill() == nil)
		run(44, "GET", "/api/user/self", "", allowed)
	}
	assertAccess(true)
	stale, err := model.GetUserById(44, false)
	require.NoError(t, err)
	run(41, "PATCH", path, disable, true)
	require.NoError(t, stale.Update(false))
	assertAccess(false)
	require.Contains(t, run(41, "GET", endpoint+"?status=2&q=buyer", "", true), `"can_enable":true`)
	run(41, "POST", path+"/quota", `{"amount":5,"request_key":"declined-transfer"}`, false)
	run(41, "PATCH", path, enable, true)
	assertAccess(true)
	run(41, "PATCH", path, disable, true)
	run(1, "POST", "/api/user/manage", `{"action":"disable","id":44}`, true)
	require.NotContains(t, run(41, "GET", endpoint+"?status=2", "", true), `"can_enable":true`)
	run(41, "PATCH", path, enable, false)
	assertAccess(false)
	run(1, "POST", "/api/user/manage", `{"action":"enable","id":44}`, true)
	assertAccess(true)
	saved, err := model.GetUserById(44, false)
	require.NoError(t, err)
	require.Equal(t, 80, saved.Quota)
	require.Equal(t, 3, saved.AgentHeldQuota)
	require.Zero(t, saved.AgentDisabledBy)
	for range 2 {
		run(41, "POST", path+"/quota", `{"amount":10,"request_key":"unique-transfer"}`, true)
	}
	run(41, "POST", path+"/quota", `{"amount":-5,"request_key":"unique-reclaim"}`, true)
	run(41, "POST", "/api/agents/user-groups", `{"key":"vip","name":"VIP"}`, true)
	run(41, "PUT", "/api/agents/user-groups/vip", `{"name":"VIP-2"}`, true)
	run(41, "PATCH", path, `{"user_group":"vip","group_ratios":{"default":1.2}}`, true)
	run(41, "PATCH", path, `{"user_group":""}`, true)
	run(41, "PATCH", path, `{"replace_group_ratios":true,"group_ratios":{}}`, true)
	run(41, "DELETE", "/api/agents/user-groups/vip", "", true)
	run(41, "POST", endpoint, `{"username":"newbuyer","password":"private-test-pass"}`, true)
	var logs []model.Log
	require.NoError(t, db.Where("type = ?", model.LogTypeManage).Order("id").Find(&logs).Error)
	actions := map[string]int{}
	for _, log := range logs {
		for _, secret := range []string{first.ID, "test-password", "private-test-pass", "unique-transfer", "declined-transfer", "fixture-41"} {
			require.NotContains(t, log.Other+log.Content, secret)
		}
		other, err := common.StrToMap(log.Other)
		require.NoError(t, err)
		action := other["op"].(map[string]any)["action"].(string)
		if !strings.HasPrefix(action, "agent.") {
			continue
		}
		info := other["audit_info"].(map[string]any)
		require.Positive(t, log.CreatedAt)
		if action == "agent.operation_failed" {
			require.Equal(t, false, info["success"])
			require.Contains(t, []int{41, 42}, log.UserId)
			continue
		}
		require.Equal(t, true, info["success"])
		require.Contains(t, log.Other, `"admin_username":"east"`)
		actions[action]++
		if action == "agent.customer_disabled" || action == "agent.customer_enabled" {
			require.Equal(t, "buyer", log.Username)
		}
	}
	require.Equal(t, map[string]int{
		"agent.customer_disabled": 2, "agent.customer_enabled": 1,
		"agent.customer_quota_allocated": 1, "agent.customer_quota_reclaimed": 1,
		"agent.user_group_saved": 2, "agent.user_group_deleted": 1,
		"agent.customer_group_pricing_updated": 1, "agent.customer_group_changed": 1,
		"agent.customer_pricing_updated": 1, "agent.customer_created": 1,
	}, actions)
	customerLogs := run(44, "GET", "/api/log/self?type=3", "", true)
	require.Contains(t, customerLogs, "agent.customer_disabled")
	for _, private := range []string{"admin_username", "audit_info", "transfer_id", "agent_quota", "VIP-2"} {
		require.NotContains(t, customerLogs, private)
	}
}
