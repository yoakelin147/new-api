package router

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func TestManagedIdentityPrivacy(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	pool, err := model.DB.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	require.NoError(t, model.DB.AutoMigrate(&model.ManagedUserRelation{}, &model.AgentQuotaTransfer{}))
	require.NoError(t, model.DB.Create(&[]model.User{
		{Id: 41, Username: "daili3", DisplayName: "代理商3", Role: common.RoleAgentUser, AffCode: "owner41", AccessToken: common.GetPointer("owner-identity"), AgentUserGroups: `{"vip":{"name":"VIP"}}`, Quota: 1000},
		{Id: 42, Username: "sales", Role: common.RoleSalesUser, AffCode: "sales42", AccessToken: common.GetPointer("sales-identity")},
		{Id: 53791, Username: "kehu5", AgentId: 41, Role: common.RoleCommonUser, AffCode: "buyer53"},
	}).Error)
	require.NoError(t, model.AssignManagedCustomers(42, []int{41}, 1))
	const rawOther = `{"op":{"action":"user.update","params":{"id":53791,"username":"kehu5","sales_user_ids":[42]}},"details":[{"operator_id":42}],"request_id":"keep-me"}`
	require.NoError(t, model.LOG_DB.Create(&model.Log{UserId: 53791, Type: model.LogTypeManage, Username: "kehu5", CreatedAt: 150, Content: "Updated user kehu5 (ID: 53791)", Other: rawOther}).Error)
	call := func(actor int, method, path, body string) string {
		t.Helper()
		token := map[int]string{1: "personal-a", 41: "owner-identity", 42: "sales-identity"}[actor]
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("New-Api-User", strconv.Itoa(actor))
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(w, req)
		return w.Body.String()
	}
	var customers struct {
		Data struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, common.UnmarshalJsonStr(call(41, "GET", "/api/agents/customers", ""), &customers))
	require.Len(t, customers.Data.Items, 1)
	ref := customers.Data.Items[0].ID
	require.True(t, strings.HasPrefix(ref, "u_"))
	var subjects struct {
		Data []struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		} `json:"data"`
	}
	require.NoError(t, common.UnmarshalJsonStr(call(42, "GET", "/api/user/managed?scope=logs", ""), &subjects))
	require.Len(t, subjects.Data, 2)
	require.Equal(t, "daili3", subjects.Data[0].Username)
	salesRef := subjects.Data[1].ID
	require.NotEqual(t, ref, salesRef)
	for actor, subject := range map[int]string{41: ref, 42: salesRef} {
		logs := call(actor, "GET", "/api/log/managed?user_id="+subject, "")
		require.Contains(t, logs, "Updated user kehu5")
		require.Contains(t, logs, "keep-me")
		for _, key := range []string{`"user_id"`, "53791", "sales_user_ids", "operator_id"} {
			require.NotContains(t, logs, key)
		}
		require.Contains(t, call(actor, "GET", "/api/log/managed/stat?user_id="+subject, ""), `"success":true`)
	}
	require.NotContains(t, call(42, "GET", "/api/log/managed?user_id="+ref, ""), `"success":true`)
	require.NotContains(t, call(41, "PATCH", "/api/agents/customers/"+salesRef+"/account", `{"display_name":"forbidden"}`), `"success":true`)
	require.Contains(t, call(41, "PATCH", "/api/agents/customers/"+ref+"/account", `{"display_name":"Buyer"}`), `"success":true`)
	require.Contains(t, call(41, "POST", "/api/agents/customers/batch-group", `{"user_group":"vip","customer_refs":["`+ref+`"]}`), `"changed":1`)
	receipt := call(41, "POST", "/api/agents/customers/"+ref+"/quota", `{"request_key":"test-credit-ref","amount":10}`)
	for _, data := range []string{receipt, call(41, "GET", "/api/agents/transfers", "")} {
		require.Contains(t, data, `"is_customer_transfer":true`)
		for _, key := range []string{`"agent_id"`, `"customer_id"`, `"operator_id"`} {
			require.NotContains(t, data, key)
		}
	}
	admin := call(1, "GET", "/api/log/?user_id=53791", "")
	require.Contains(t, admin, `"user_id":53791`)
	require.Contains(t, admin, "Updated user kehu5 (ID: 53791)")
	require.NoError(t, model.RemoveManagedCustomer(42, 41))
	require.NotContains(t, call(42, "GET", "/api/log/managed?user_id="+salesRef, ""), `"success":true`)
}
