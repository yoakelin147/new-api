package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAgentDashboardOrganizationIsolation(t *testing.T) {
	withManagedLogControllerDatabase(t)
	require.NoError(t, model.DB.AutoMigrate(&model.AgentQuotaTransfer{}))
	require.NoError(t, model.DB.Create(&[]model.User{
		{Id: 101, Username: "owned", AffCode: "abc", Role: common.RoleCommonUser, AgentId: 5},
		{Id: 102, Username: "outside", AffCode: "def", Role: common.RoleCommonUser, AgentId: 6},
	}).Error)
	for _, user := range []model.User{{Id: 101, Username: "owned"}, {Id: 102, Username: "outside"}} {
		require.NoError(t, model.LOG_DB.Create(&model.Log{UserId: user.Id, Username: user.Username, Type: model.LogTypeConsume, CreatedAt: time.Now().Unix(), Quota: 32, Content: "private", Other: `{"secret":1}`}).Error)
	}
	get := func(handler gin.HandlerFunc, query string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/agents/dashboard?"+query, nil)
		c.Set("id", 5)
		c.Set("role", common.RoleAgentUser)
		handler(c)
		return recorder
	}
	for _, query := range []string{"dimension=customer&agent_id=6", "dimension=customer&user_id=" + accountRef(5, 101, "owned")} {
		res := get(AgentDashboard, query)
		require.Equal(t, "sql", res.Header().Get("X-Log-Source"))
		require.Contains(t, res.Body.String(), `"name":"owned"`)
		for _, term := range []string{"outside", "user_id", "secret", "private", "channel_id"} {
			require.NotContains(t, res.Body.String(), term)
		}
	}
	require.Equal(t, http.StatusForbidden, get(AgentDashboard, "user_id=102").Code)
	require.Equal(t, http.StatusBadRequest, get(AgentDashboard, "dimension=channel").Code)
	require.Equal(t, http.StatusBadRequest, get(AgentDashboard, "days=0").Code)
	require.Contains(t, get(AgentOverview, "").Body.String(), `"customers":1`)
}
