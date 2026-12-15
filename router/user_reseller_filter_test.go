package router

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func TestAdminResellerCustomerFilter(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	pool, err := model.DB.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	users := []model.User{
		{Id: 71, Username: "alpha-owner", DisplayName: "Shared", Role: common.RoleAgentUser, AffCode: "ag71"},
		{Id: 72, Username: "beta-owner", DisplayName: "Shared", Role: common.RoleAgentUser, AffCode: "ag72"},
		{Id: 73, Username: "member-one", AgentId: 71, AffCode: "ag73", Role: common.RoleCommonUser, AgentCustomerRemark: "private-note"},
		{Id: 74, Username: "member-two", AgentId: 71, AffCode: "ag74", Role: common.RoleCommonUser, Status: common.UserStatusDisabled},
		{Id: 75, Username: "member-three", AgentId: 72, AffCode: "ag75", Role: common.RoleCommonUser},
	}
	require.NoError(t, model.DB.Create(&users).Error)
	type item struct {
		ID            int    `json:"id"`
		AgentID       int    `json:"agent_id"`
		AgentUsername string `json:"agent_username"`
		AgentName     string `json:"agent_name"`
	}
	get := func(path string) ([]item, int) {
		t.Helper()
		w := costStatisticsRequest(engine, path, "personal-a", "1", "127.0.0.1")
		require.NotContains(t, w.Body.String(), "private-note")
		var result struct {
			Success bool `json:"success"`
			Data    struct {
				Items []item `json:"items"`
				Total int    `json:"total"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &result))
		require.True(t, result.Success)
		return result.Data.Items, result.Data.Total
	}
	all, _ := get("/api/user/?page_size=20")
	require.Contains(t, all, item{ID: 2})
	require.Contains(t, all, item{ID: 75, AgentID: 72, AgentUsername: "beta-owner", AgentName: "Shared"})
	one := item{ID: 73, AgentID: 71, AgentUsername: "alpha-owner", AgentName: "Shared"}
	rows, total := get("/api/user/?agent_id=71&p=2&page_size=1")
	require.Equal(t, 2, total)
	require.Equal(t, []item{one}, rows)
	rows, total = get("/api/user/search?agent_id=71&keyword=member&status=1&role=1")
	require.Equal(t, 1, total)
	require.Equal(t, []item{one}, rows)
	rows, total = get("/api/admin/agents/?q=ALPHA")
	require.Equal(t, 1, total)
	require.Equal(t, []item{{ID: 71}}, rows)
	bad := costStatisticsRequest(engine, "/api/user/search?agent_id=-1", "personal-a", "1", "127.0.0.1")
	require.Contains(t, bad.Body.String(), `"success":false`)
}
