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

func TestProfitRatioAdminAPI(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	// Audit writes and API reads must use the same in-memory SQLite database.
	sqlDB, err := model.DB.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.ChannelProfitRatio{}))
	require.NoError(t, model.DB.Create(&model.Channel{Id: 21, Name: "test", Key: "fixture", Group: "default"}).Error)
	source := model.ChannelProfitRatio{ChannelId: 21, Group: "vip", ModelName: "gpt-5.5", Enabled: true, UpstreamRatio: .123, Remark: "prior"}
	require.NoError(t, model.DB.Create(&source).Error)
	const path = "/api/profit_statistics/ratios"
	request := func(method, suffix, body string, admin bool) bool {
		t.Helper()
		req := httptest.NewRequest(method, path+suffix, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if admin {
			req.Header.Set("Authorization", "Bearer personal-a")
			req.Header.Set("New-Api-User", "1")
		} else {
			req.Header.Set("Authorization", "Bearer personal-b")
			req.Header.Set("New-Api-User", "2")
		}
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		var response struct {
			Success bool `json:"success"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &response))
		return response.Success
	}
	list := func() []model.ChannelProfitRatio {
		t.Helper()
		w := costStatisticsRequest(engine, path, "personal-a", "1", "127.0.0.1")
		var response struct {
			Success bool                       `json:"success"`
			Data    []model.ChannelProfitRatio `json:"data"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &response))
		require.True(t, response.Success, w.Body.String())
		return response.Data
	}
	id := strconv.Itoa(source.Id)
	legacy := list()
	require.Len(t, legacy, 1)
	require.NotEmpty(t, legacy[0].Revision)
	require.Equal(t, "test", legacy[0].ChannelName)
	require.False(t, request(http.MethodPost, "", `{"channel_id":21,"group":"default","upstream_ratio":0.9}`, true))
	require.False(t, request(http.MethodPost, "", `{"channel_id":21,"id":`+id+`,"upstream_ratio":0.9}`, true))
	require.False(t, request(http.MethodDelete, "/"+id, "", true))
	body := `{"revision":"` + legacy[0].Revision + `","keep":"legacy"}`
	merge := "/" + id + "/merge"
	require.False(t, request(http.MethodPost, merge, body, false))
	require.False(t, request(http.MethodPost, merge, `{}`, true))
	require.False(t, request(http.MethodPost, merge, `{"revision":"`+legacy[0].Revision+`","keep":"current"}`, true))
	require.Equal(t, legacy, list())
	require.True(t, request(http.MethodPost, merge, body, true))
	rows := list()
	require.Len(t, rows, 1)
	require.Empty(t, rows[0].Group)
	require.Equal(t, source.Id, rows[0].Id)
	require.Equal(t, source.ModelName, rows[0].ModelName)
	require.Equal(t, source.UpstreamRatio, rows[0].UpstreamRatio)
	require.Equal(t, source.Remark, rows[0].Remark)
	require.False(t, request(http.MethodDelete, "/"+id+"?revision="+legacy[0].Revision, "", true))
	require.True(t, request(http.MethodPost, "", `{"channel_id":21,"model_name":"gpt-5.5","group":"","upstream_ratio":0.9,"enabled":true}`, true))
	require.True(t, request(http.MethodPost, "", `{"channel_id":21,"upstream_ratio":0.5,"enabled":true}`, true))
	rows = list()
	require.Len(t, rows, 2)
	require.Equal(t, .5, rows[0].UpstreamRatio)
	require.Equal(t, .9, rows[1].UpstreamRatio)
	require.False(t, request(http.MethodPost, merge, `{"revision":"`+rows[1].Revision+`","keep":"legacy"}`, true))
	require.True(t, request(http.MethodDelete, "/"+id, "", true))
}
