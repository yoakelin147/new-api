package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func TestExportHistoryRoutes(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.ChannelProfitRatio{}, &model.ManagedUserRelation{}))
	require.NoError(t, model.DB.Create(&model.User{Id: 4, Username: "reseller", AffCode: "a004", Role: common.RoleAgentUser, AccessToken: common.GetPointer("personal-reseller")}).Error)
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", 2).Update("agent_id", 4).Error)
	require.NoError(t, model.LOG_DB.Create(&model.Log{UserId: 2, Username: "customer-b", CreatedAt: 161, Type: model.LogTypeConsume, Quota: 500, Other: `{"agent_billing":{"agent_id":4,"cost_ratio":0.6,"customer_ratio":1,"cost_quota":300,"original_quota":500}}`}).Error)
	for _, tc := range []struct{ route, token, id, filter, expected, forbidden string }{
		{"/api/cost_statistics/self", "personal-b", "2", "", "customer-b", "customer-a"},
		{"/api/cost_statistics/", "personal-a", "1", "&username=customer-a", "customer-a", "customer-b"},
		{"/api/cost_statistics/managed", "personal-reseller", "4", "&user_id=2", "customer-b", "agent_cost_ratio"},
		{"/api/agents/reconciliation", "personal-reseller", "4", "", `"agent_cost_quota":300`, "agent_id"},
		{"/api/profit_statistics/", "personal-a", "1", "&username=customer-a", "customer-a", "customer-b"},
		{"/api/log/export", "personal-a", "1", "&token_name=key-a", "key-a", "key-b"},
	} {
		t.Run(tc.route, func(t *testing.T) {
			first := costStatisticsRequest(engine, tc.route+costStatisticsRange+"&history=1&page_size=1"+tc.filter, tc.token, tc.id, "127.0.0.1")
			receipt := first.Header().Get("X-Export-Receipt")
			require.NotEmpty(t, receipt, first.Body.String())
			require.Equal(t, "100,200", first.Header().Get("X-Export-Range"))
			req := httptest.NewRequest(http.MethodGet, strings.TrimSuffix(tc.route, "/")+"/replay", nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			req.Header.Set("New-Api-User", tc.id)
			req.Header.Set("X-Export-Receipt", receipt)
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, req)
			require.Equal(t, 200, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), `"success":true`)
			require.Contains(t, w.Body.String(), tc.expected)
			require.NotContains(t, w.Body.String(), tc.forbidden)
			require.Equal(t, "100,200", w.Header().Get("X-Export-Range"))
			require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
			require.Empty(t, req.URL.RawQuery)
			if tc.route == "/api/cost_statistics/" {
				require.Contains(t, w.Body.String(), `"quota":-50`)
				require.Contains(t, w.Body.String(), `"quota":300`)
			}
		})
	}
}

func TestExportHistoryRevokedSalesAssignment(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	require.NoError(t, model.DB.AutoMigrate(&model.ManagedUserRelation{}))
	require.NoError(t, model.DB.Create(&model.User{Id: 6, Username: "sales", AffCode: "sales6", Role: common.RoleSalesUser, AccessToken: common.GetPointer("fixture-sales")}).Error)
	require.NoError(t, model.AssignManagedCustomers(6, []int{2}, 1))
	first := costStatisticsRequest(engine, "/api/cost_statistics/managed"+costStatisticsRange+"&history=1&user_id=2", "fixture-sales", "6", "127.0.0.1")
	receipt := first.Header().Get("X-Export-Receipt")
	require.NotEmpty(t, receipt)
	replay := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/cost_statistics/managed/replay", nil)
		req.Header.Set("Authorization", "Bearer fixture-sales")
		req.Header.Set("New-Api-User", "6")
		req.Header.Set("X-Export-Receipt", receipt)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		return w
	}
	require.Contains(t, replay().Body.String(), "customer-b")
	require.NoError(t, model.RemoveManagedCustomer(6, 2))
	denied := replay()
	require.Equal(t, http.StatusForbidden, denied.Code)
	require.NotContains(t, denied.Body.String(), "customer-b")
	require.Empty(t, denied.Header().Get("X-Export-Receipt"))
}
