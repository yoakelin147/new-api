package controller

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestExportReplayScopeAndExpiry(t *testing.T) {
	withManagedLogControllerDatabase(t)
	users := []model.User{{Id: 210, Username: "reseller", Role: common.RoleAgentUser, AffCode: "repl1", Status: common.UserStatusEnabled}, {Id: 211, Username: "buyer", AgentId: 210, Role: common.RoleCommonUser, AffCode: "repl2", Status: common.UserStatusEnabled}}
	require.NoError(t, model.DB.Create(&users).Error)
	now := time.Now().Unix()
	require.NoError(t, model.LOG_DB.Create(&model.Log{UserId: 211, Username: "buyer", Type: model.LogTypeConsume, Quota: 55, CreatedAt: now, ModelName: "private-model"}).Error)
	const route = "/api/cost_statistics/managed"
	call := func(id, role int, path, receipt string, handler gin.HandlerFunc) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, path, nil)
		c.Set("id", id)
		c.Set("role", role)
		if receipt != "" {
			c.Request.Header.Set("X-Export-Receipt", receipt)
		}
		handler(c)
		return w
	}
	agent := common.RoleAgentUser
	ref := accountRef(210, 211, "buyer")
	first := call(210, agent, route+"?history=1&period=today&granularity=month&user_id="+ref+"&model_name=private-model&token=do-not-store", "", GetManagedCostStatistics)
	receipt := first.Header().Get("X-Export-Receipt")
	require.NotEmpty(t, receipt, first.Body.String())
	require.NotContains(t, receipt, "private-model")
	var result struct {
		Data costStatisticsData `json:"data"`
	}
	require.NoError(t, common.Unmarshal(first.Body.Bytes(), &result))
	require.Equal(t, 1, result.Data.Total)
	replay := ReplayExport(GetManagedCostStatistics)
	again := call(210, agent, route+"/replay", receipt, replay)
	require.Contains(t, again.Body.String(), `"quota":55`)
	require.Contains(t, again.Body.String(), `"period":"custom"`)
	require.Contains(t, again.Body.String(), `"granularity":"month"`)
	require.Contains(t, again.Body.String(), `"end_timestamp":`+strconv.FormatInt(result.Data.EndTimestamp, 10))
	require.NotEmpty(t, again.Header().Get("X-Export-Receipt"))
	for _, test := range []struct {
		id, role  int
		path, key string
	}{
		{209, agent, route + "/replay", receipt}, {210, common.RoleSalesUser, route + "/replay", receipt},
		{210, agent, "/api/agents/reconciliation/replay", receipt}, {210, agent, route + "/replay", receipt + "abc"},
		{210, agent, route + "/replay?user_id=212", receipt}, {210, agent, route + "/replay", ""},
	} {
		require.Equal(t, 400, call(test.id, test.role, test.path, test.key, replay).Code)
	}
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", 211).Update("agent_id", 0).Error)
	require.Equal(t, 403, call(210, agent, route+"/replay", receipt, replay).Code)
	require.Empty(t, call(210, agent, route, "", GetManagedCostStatistics).Header().Get("X-Export-Receipt"))
}

func TestExportReplayRejectsExpiredAndUnexpectedFilters(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/log/export?history=1&request_id=r1&unknown=private&token=secret", nil)
	c.Set("id", 99)
	c.Set("role", common.RoleAdminUser)
	attachExportReceipt(c, 123, 456)
	receipt := w.Header().Get("X-Export-Receipt")
	require.NotEmpty(t, receipt)
	c.Request = httptest.NewRequest("GET", "/api/log/export/replay", nil)
	query, err := openExportReceipt(c, receipt, time.Now())
	require.NoError(t, err)
	require.Equal(t, "r1", query.Get("request_id"))
	require.Empty(t, query.Get("token"))
	require.Empty(t, query.Get("unknown"))
	require.Equal(t, "true", query.Get("export"))
	_, err = openExportReceipt(c, receipt, time.Now().Add(31*24*time.Hour))
	require.Error(t, err)
}
