package router

import (
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func TestCostFilterOptionsPermissions(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Ability{}, &model.Channel{}))
	require.NoError(t, model.DB.Create(&model.Channel{Id: 21, Name: "primary route", Key: "fixture-private", Models: "alpha", Group: "team-a"}).Error)
	require.NoError(t, model.DB.Create(&[]model.Ability{{ChannelId: 21, Group: "team-a", Model: "alpha"}, {ChannelId: 22, Group: "team-b", Model: "beta"}}).Error)
	require.NoError(t, model.DB.Create(&[]model.User{{Id: 4, Username: "agency", Role: common.RoleAgentUser, AffCode: "r4", AccessToken: common.GetPointer("fixture-agent")}, {Id: 5, Username: "seller", Role: common.RoleSalesUser, AffCode: "s5", AccessToken: common.GetPointer("fixture-sales")}}).Error)
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", 2).Update("agent_id", 4).Error)
	const path = "/api/cost_statistics/options?field="
	for _, tc := range []struct{ field, expected, excluded string }{
		{"model&channel=21", "alpha", "beta"}, {"group&channel=21", "team-a", "team-b"},
		{"agent_id&q=AGen", "agency", "customer-b"}, {"channel&q=prim", "primary route", "fixture-private"},
		{"username&agent_id=4", "customer-b", "customer-a"}, {"username&q=%25", "[]", "customer-a"},
	} {
		result := costStatisticsRequest(engine, path+tc.field, "personal-a", "1", "127.0.0.1")
		require.Equal(t, http.StatusOK, result.Code)
		require.Contains(t, result.Body.String(), tc.expected)
		require.NotContains(t, result.Body.String(), tc.excluded)
		require.NotContains(t, result.Body.String(), "access_token")
		require.NotContains(t, result.Body.String(), "quota")
	}
	for _, tc := range []struct{ id, key string }{{"2", "personal-b"}, {"4", "fixture-agent"}, {"5", "fixture-sales"}} {
		rsp := costStatisticsRequest(engine, path+"channel", tc.key, tc.id, "127.0.0.1")
		require.Contains(t, rsp.Body.String(), `"success":false`)
		require.NotContains(t, rsp.Body.String(), "primary route")
	}
	for _, field := range []string{"key", "model&channel=invalid", "username&agent_id=-1"} {
		require.Equal(t, http.StatusBadRequest, costStatisticsRequest(engine, path+field, "personal-a", "1", "127.0.0.1").Code)
	}
}

func TestCostFilterOptionsFollowBillScopeBeforePagination(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	require.NoError(t, model.DB.Create(&model.User{Id: 4, Username: "agency", AffCode: "r4", Role: common.RoleAgentUser, AccessToken: common.GetPointer("fixture-agent")}).Error)
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", 2).Update("agent_id", 4).Error)
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		{UserId: 2, Username: "customer-b", ModelName: "visible-model", Group: "visible-group", TokenName: "visible token", CreatedAt: 153, Type: model.LogTypeConsume, Quota: 1},
		{UserId: 1, Username: "customer-a", ModelName: "outside", Group: "outside", TokenName: "outside", CreatedAt: 153, Type: model.LogTypeConsume, Quota: 1},
	}).Error)
	for _, tc := range []struct{ route, token, id string }{{"self", "personal-b", "2"}, {"managed", "fixture-agent", "4"}} {
		q := "/api/cost_statistics/" + tc.route + costStatisticsRange + "&page_size=1"
		response := costStatisticsRequest(engine, q+"&options=1", tc.token, tc.id, "127.0.0.1")
		var body struct {
			Data struct {
				Options map[string][]string       `json:"options"`
				Items   []model.CostStatisticsRow `json:"items"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &body))
		require.Len(t, body.Data.Items, 1)
		require.Equal(t, map[string][]string{"model": {"gpt-5.5", "visible-model"}, "group": {"default", "visible-group"}, "token": {"key-b", "visible token"}}, body.Data.Options)
		require.NotContains(t, response.Body.String(), "outside")
		for _, extra := range []string{"", "&options=1&export=true"} {
			require.NotContains(t, costStatisticsRequest(engine, q+extra, tc.token, tc.id, "127.0.0.1").Body.String(), `"options"`)
		}
	}
}
