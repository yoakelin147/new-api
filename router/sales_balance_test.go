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

func TestSalesBalances(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	require.NoError(t, model.DB.AutoMigrate(&model.ManagedUserRelation{}, &model.SalesBalanceThreshold{}))
	const path = "/api/user/managed/balances"
	users := []model.User{
		{Id: 11, Username: "sales-a", Role: common.RoleSalesUser},
		{Id: 12, Username: "sales-b", Role: common.RoleSalesUser},
		{Id: 13, Username: "seller", DisplayName: "North", Role: common.RoleAgentUser, Quota: 200, AgentHeldQuota: 30},
		{Id: 14, Username: "direct", DisplayName: "Buyer", Quota: 100, UsedQuota: 700, Email: "private@example.com"},
		{Id: 15, Username: "inherited", AgentId: 13, Quota: -12, Status: common.UserStatusDisabled},
		{Id: 16, Username: "overlap", AgentId: 13, Quota: 0},
		{Id: 17, Username: "outsider", Quota: 17},
		{Id: 18, Username: "deleted", AgentId: 13, Quota: 18},
		{Id: 19, Username: "cust_1", Quota: 100},
	}
	for i := range users {
		users[i].AffCode = "u" + strconv.Itoa(users[i].Id)
		users[i].AccessToken = common.GetPointer("test-" + users[i].Username)
	}
	require.NoError(t, model.DB.Create(&users).Error)
	require.NoError(t, model.DB.Delete(&model.User{}, 18).Error)
	require.NoError(t, model.AssignManagedCustomers(11, []int{13, 14, 16, 19}, 1))
	require.NoError(t, model.AssignManagedCustomers(12, []int{14, 16, 17}, 1))
	for _, auth := range [][2]string{{"personal-a", "1"}, {"personal-b", "2"}, {"test-seller", "13"}} {
		w := costStatisticsRequest(engine, path, auth[0], auth[1], "127.0.0.1")
		require.Contains(t, w.Body.String(), `"success":false`)
		require.NotContains(t, w.Body.String(), `"quota"`)
	}
	get := func(id int, query string) model.SalesBalancePage {
		t.Helper()
		w := costStatisticsRequest(engine, path+"?threshold=100"+query, "test-"+users[id-11].Username, strconv.Itoa(id), "127.0.0.1")
		require.Equal(t, http.StatusOK, w.Code)
		require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
		for _, key := range []string{"id", "user_id", "agent_id", "subject_id", "email", "password", "access_token", "agent_held_quota", "used_quota", "setting"} {
			require.NotContains(t, w.Body.String(), `"`+key+`":`)
		}
		var response struct {
			Success bool                   `json:"success"`
			Data    model.SalesBalancePage `json:"data"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &response))
		require.True(t, response.Success, w.Body.String())
		return response.Data
	}
	first := get(11, "&page_size=2&manager_user_id=12")
	for i := range first.Items {
		require.NotEmpty(t, first.Items[i].CustomerRef)
		first.Items[i].CustomerRef = ""
	}
	require.Equal(t, model.SalesBalanceCounts{All: 5, Exhausted: 2, Low: 2, Healthy: 1}, first.Counts)
	require.Equal(t, []model.SalesBalance{
		{Username: "inherited", AgentName: "North", Role: common.RoleCommonUser, Status: common.UserStatusDisabled, Quota: -12},
		{Username: "overlap", AgentName: "North", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Quota: 0},
	}, first.Items)
	low := get(11, "&balance=low&p=2&page_size=1")
	require.Equal(t, first.Counts, low.Counts)
	require.Equal(t, 2, low.Total)
	require.Equal(t, "cust_1", low.Items[0].Username)
	require.Equal(t, 1, get(11, "&keyword=%20%20BUYER%20").Total)
	require.Equal(t, 2, get(11, "&kind=direct").Total)
	require.Equal(t, 2, get(11, "&kind=agent_customer&keyword=north").Total)
	require.Equal(t, 0, get(11, "&keyword=outsider").Total)
	require.Equal(t, 0, get(11, "&keyword=%25").Total)
	require.Equal(t, 1, get(11, "&keyword=_").Total)
	require.Equal(t, 200, get(11, "&order=desc").Items[0].Quota)
	require.Equal(t, 1, get(11, "&kind=agent&balance=healthy").Total)
	require.Equal(t, 3, get(12, "").Total)
	require.Empty(t, get(12, "&kind=agent").Items)
	require.NoError(t, model.RemoveManagedCustomer(11, 13))
	require.Equal(t, 3, get(11, "").Total)
	require.Equal(t, 1, get(11, "&balance=exhausted").Total)
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", 14).Update("quota", 600).Error)
	require.Equal(t, 600, get(11, "&keyword=direct").Items[0].Quota)
	for _, invalid := range []string{"balance=unknown", "kind=bad", "threshold=-1", "threshold=2147483648", "threshold=1.5", "page_size=-10", "p=-1", "order=invalid"} {
		w := costStatisticsRequest(engine, path+"?"+invalid, "test-sales-a", "11", "127.0.0.1")
		require.Contains(t, w.Body.String(), `"success":false`, invalid)
	}
}

func TestSalesBalanceThresholdPreferences(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	require.NoError(t, model.DB.AutoMigrate(&model.ManagedUserRelation{}, &model.SalesBalanceThreshold{}))
	const path = "/api/user/managed/balances"
	users := []model.User{
		{Id: 11, Username: "first-sales", Role: common.RoleSalesUser},
		{Id: 12, Username: "second-sales", Role: common.RoleSalesUser},
		{Id: 13, Username: "agent", Role: common.RoleAgentUser, Quota: 200},
		{Id: 14, Username: "buyer", AgentId: 13, Quota: 100},
		{Id: 15, Username: "zero", AgentId: 13},
	}
	for i := range users {
		users[i].AffCode = "c" + strconv.Itoa(users[i].Id)
		users[i].AccessToken = common.GetPointer("fixture" + strconv.Itoa(users[i].Id))
	}
	require.NoError(t, model.DB.Create(&users).Error)
	require.NoError(t, model.AssignManagedCustomers(11, []int{13}, 1))
	require.NoError(t, model.AssignManagedCustomers(12, []int{14}, 1))
	read := func(sales, query string) model.SalesBalancePage {
		t.Helper()
		w := costStatisticsRequest(engine, path+query, "fixture"+sales, sales, "127.0.0.1")
		var res struct {
			Success bool                   `json:"success"`
			Data    model.SalesBalancePage `json:"data"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &res))
		require.True(t, res.Success, w.Body.String())
		return res.Data
	}
	write := func(id, body string) bool {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, path+"/threshold", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer fixture"+id)
		req.Header.Set("New-Api-User", id)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		var res struct {
			Success bool `json:"success"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &res))
		return res.Success
	}
	first := read("11", "")
	require.Nil(t, first.SalesThreshold)
	require.Equal(t, first.PlatformThreshold, first.Threshold)
	require.Len(t, first.Items, 3)
	ref := first.Items[1].CustomerRef
	require.NotEmpty(t, ref)
	require.NotEqual(t, ref, read("12", "").Items[0].CustomerRef)
	for _, bad := range []string{`{}`, `{"scope":"default"}`, `{"scope":"default","threshold":null}`, `{"scope":"default","threshold":-1}`, `{"scope":"default","threshold":2147483648}`, `{"scope":"default","threshold":2.1}`, `{"scope":"customer","threshold":10}`, `{"scope":"customer","customer_ref":"14","threshold":10}`, `{"scope":"default","reset":true,"threshold":0}`, `{"scope":"default","customer_ref":"abc","threshold":0}`} {
		require.False(t, write("11", bad), bad)
	}
	const save = `{"scope":"default","threshold":100}`
	require.False(t, write("13", save))
	require.False(t, write("14", save))
	require.True(t, write("11", save))
	require.True(t, write("12", `{"scope":"default","threshold":50}`))
	// Re-open as the same salesperson after a migration. No session data is needed.
	require.NoError(t, model.DB.AutoMigrate(&model.SalesBalanceThreshold{}))
	require.Equal(t, 100, read("11", "").Threshold)
	require.Equal(t, model.SalesBalanceCounts{All: 3, Low: 1, Healthy: 1, Exhausted: 1}, read("11", "").Counts)
	custom := `{"scope":"customer","customer_ref":"` + ref + `","threshold":0}`
	require.False(t, write("12", custom))
	require.True(t, write("11", custom))
	require.Empty(t, read("11", "?balance=low").Items)
	healthy := read("11", "?balance=healthy&page_size=1")
	require.Equal(t, 2, healthy.Total)
	require.Equal(t, common.GetPointer(0), healthy.Items[0].CustomThreshold)
	require.Equal(t, 1, healthy.Counts.Exhausted)
	other := read("12", "")
	require.Equal(t, 50, other.Threshold)
	require.Nil(t, other.Items[0].CustomThreshold)
	require.True(t, write("11", `{"scope":"default","threshold":0}`))
	require.Equal(t, 0, read("11", "").Threshold)
	require.True(t, write("11", `{"scope":"customer","customer_ref":"`+ref+`","threshold":100}`))
	require.Equal(t, 1, read("11", "?balance=low").Total)
	require.True(t, write("11", `{"scope":"customer","customer_ref":"`+ref+`","reset":true}`))
	require.Equal(t, 0, read("11", "").Counts.Low)
	require.True(t, write("11", `{"scope":"default","reset":true}`))
	require.Equal(t, first, read("11", ""))
	require.NoError(t, model.RemoveManagedCustomer(11, 13))
	require.False(t, write("11", custom))
	require.Empty(t, read("11", "").Items)
	var count int64
	require.NoError(t, model.DB.Model(&model.SalesBalanceThreshold{}).Count(&count).Error)
	require.Equal(t, int64(1), count)
}
