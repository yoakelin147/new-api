package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func costStatisticsTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	oldDB, oldLogs, oldRedis, oldRate := model.DB, model.LOG_DB, common.RedisEnabled, common.GlobalApiRateLimitEnable
	oldCurrency := *operation_setting.GetGeneralSetting()
	oldQuota := common.QuotaPerUnit
	operation_setting.GetGeneralSetting().QuotaDisplayType = "USD"
	common.QuotaPerUnit = 500000
	t.Cleanup(func() {
		model.DB, model.LOG_DB, common.RedisEnabled, common.GlobalApiRateLimitEnable = oldDB, oldLogs, oldRedis, oldRate
		*operation_setting.GetGeneralSetting() = oldCurrency
		common.QuotaPerUnit = oldQuota
	})
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	model.DB, model.LOG_DB, common.RedisEnabled, common.GlobalApiRateLimitEnable = db, db, false, false
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Token{}, &model.Log{}))
	users := []model.User{
		{Id: 1, Username: "customer-a", AffCode: "a", Role: common.RoleRootUser, Status: common.UserStatusEnabled, AccessToken: common.GetPointer("personal-a"), Group: "default"},
		{Id: 2, Username: "customer-b", AffCode: "b", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AccessToken: common.GetPointer("personal-b"), Group: "default"},
		{Id: 3, Username: "disabled", AffCode: "c", Role: common.RoleCommonUser, Status: common.UserStatusDisabled, AccessToken: common.GetPointer("personal-disabled")},
	}
	require.NoError(t, db.Create(&users).Error)
	require.NoError(t, db.Create(&model.Token{UserId: 1, Key: "relay-key", Name: "relay-only"}).Error)
	logs := []model.Log{
		{UserId: 1, Username: "customer-a", CreatedAt: 150, Type: model.LogTypeConsume, TokenId: 11, TokenName: "key-a", ModelName: "gpt-5.5", Quota: 100, PromptTokens: 10, CompletionTokens: 5, ChannelId: 21, Other: `{"group_ratio":1}`, Group: "default"},
		{UserId: 1, Username: "customer-a", CreatedAt: 151, Type: model.LogTypeConsume, TokenId: 11, TokenName: "key-a", ModelName: "gpt-5.5", Quota: 200, PromptTokens: 20, CompletionTokens: 10, ChannelId: 21, Other: `{"group_ratio":1}`, Group: "default"},
		{UserId: 1, Username: "customer-a", CreatedAt: 152, Type: model.LogTypeRefund, TokenId: 11, TokenName: "key-a", ModelName: "gpt-5.5", Quota: 50, ChannelId: 21, Other: `{"group_ratio":1}`, Group: "default"},
		{UserId: 2, Username: "customer-b", CreatedAt: 150, Type: model.LogTypeConsume, TokenId: 22, TokenName: "key-b", ModelName: "gpt-5.5", Quota: 999, ChannelId: 99, Other: `{"group_ratio":1}`, Group: "default"},
	}
	require.NoError(t, db.Create(&logs).Error)
	engine := gin.New()
	engine.Use(sessions.Sessions("session", cookie.NewStore([]byte("cost-statistics-test-session-key"))))
	SetApiRouter(engine)
	return engine
}

func costStatisticsRequest(engine *gin.Engine, path, token, userHeader, ip string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if userHeader != "" {
		req.Header.Set("New-Api-User", userHeader)
	}
	req.RemoteAddr = ip + ":1000"
	engine.ServeHTTP(w, req)
	return w
}

const costStatisticsRange = "?period=custom&start_timestamp=100&end_timestamp=200"

func TestCostStatisticsTokenMatchesDashboardSelf(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	for _, suffix := range []string{"", "&type=consume", "&type=refund", "&export=true", "&p=2&page_size=1", "&token_name=key-a&model_name=gpt&group=default", "&granularity=month"} {
		api := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange+suffix, "personal-a", "", "127.0.0.1")
		page := costStatisticsRequest(engine, "/api/cost_statistics/self"+costStatisticsRange+suffix, "personal-a", "1", "127.0.0.1")
		require.Equal(t, http.StatusOK, api.Code)
		var raw struct {
			Data struct {
				Items   []model.CostStatisticsRow   `json:"items"`
				Total   int                         `json:"total"`
				Summary model.CostStatisticsSummary `json:"summary"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(page.Body.Bytes(), &raw))
		var response struct {
			Success bool `json:"success"`
			Data    struct {
				Items []struct {
					Username     string  `json:"username"`
					Cost         float64 `json:"cost"`
					OriginalCost float64 `json:"original_cost"`
					RequestCount int     `json:"request_count"`
				} `json:"items"`
				Total       int    `json:"total"`
				Currency    string `json:"currency"`
				Granularity string `json:"granularity"`
				Summary     struct {
					Cost         float64 `json:"cost"`
					RequestCount int     `json:"request_count"`
				} `json:"summary"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(api.Body.Bytes(), &response))
		require.True(t, response.Success)
		require.Equal(t, raw.Data.Total, response.Data.Total)
		require.Equal(t, raw.Data.Summary.RequestCount, response.Data.Summary.RequestCount)
		require.InDelta(t, float64(raw.Data.Summary.Quota)/500000, response.Data.Summary.Cost, 1e-12)
		require.Equal(t, "USD", response.Data.Currency)
		if suffix == "&granularity=month" {
			require.Equal(t, "month", response.Data.Granularity)
		} else {
			require.Equal(t, "day", response.Data.Granularity)
		}
		require.NotContains(t, api.Body.String(), `"quota"`)
		require.NotContains(t, api.Body.String(), `"model_ratio"`)
		require.NotContains(t, api.Body.String(), `"channel_id"`)
		for i, row := range response.Data.Items {
			require.Equal(t, "customer-a", row.Username)
			require.InDelta(t, float64(raw.Data.Items[i].Quota)/500000, row.Cost, 1e-12)
			require.Equal(t, row.Cost, row.OriginalCost)
			require.Equal(t, raw.Data.Items[i].RequestCount, row.RequestCount)
		}
		if suffix == "" {
			require.Equal(t, .0005, response.Data.Summary.Cost)
			require.Equal(t, 3, response.Data.Summary.RequestCount)
		}
		require.Contains(t, api.Header().Get("Cache-Control"), "no-store")
		require.Equal(t, "sql", api.Header().Get("X-Log-Source"))
	}
	var audit model.Log
	require.NoError(t, model.DB.Where("type = ?", model.LogTypeManage).Order("id DESC").First(&audit).Error)
	require.Contains(t, audit.Content, "查询费用账单 API")
	require.Contains(t, audit.Other, `"success":true`)
	require.NotContains(t, audit.Other, "personal-a")
}

func TestCostStatisticsTokenRejectsInvalidIdentityAndParameters(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	for _, tc := range []struct {
		token, user string
		status      int
	}{
		{"", "", http.StatusUnauthorized}, {"wrong", "", http.StatusUnauthorized}, {"sk-relay-key", "", http.StatusUnauthorized},
		{"personal-disabled", "", http.StatusForbidden}, {"personal-a", "2", http.StatusUnauthorized},
	} {
		w := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange, tc.token, tc.user, "127.0.0.1")
		require.Equal(t, tc.status, w.Code)
		var audit model.Log
		require.NoError(t, model.DB.Where("type = ?", model.LogTypeManage).Order("id DESC").First(&audit).Error)
		require.Contains(t, audit.Other, `"success":false`)
		require.NotContains(t, audit.Other, "personal-a")
	}
	for _, suffix := range []string{"&user_id=2", "&username=customer-b", "&channel=99", "&p=-1", "&page_size=-1", "&p=99999999999999999999999", "&type=error", "&export=maybe", "&granularity=year"} {
		w := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange+suffix, "personal-a", "", "127.0.0.1")
		require.Equal(t, http.StatusBadRequest, w.Code, suffix)
	}
}

func TestCostStatisticsTokenRateLimitIsSharedByUser(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	for i := 0; i < 10; i++ {
		w := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange, "personal-a", "", "192.0.2.1")
		require.Equal(t, http.StatusOK, w.Code)
	}
	// Token rotation and IP changes must not grant a fresh rate-limit bucket.
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", 1).Update("access_token", "personal-a-rotated").Error)
	w := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange, "personal-a-rotated", "", "192.0.2.2")
	require.Equal(t, http.StatusTooManyRequests, w.Code)
	require.Equal(t, "60", w.Header().Get("Retry-After"))
	var audit model.Log
	require.NoError(t, model.DB.Where("type = ?", model.LogTypeManage).Order("id DESC").First(&audit).Error)
	require.Contains(t, audit.Other, `"status":429`)
	require.Contains(t, audit.Other, `"success":false`)
	other := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange, "personal-b", "", "192.0.2.1")
	require.Equal(t, http.StatusOK, other.Code)
}

func TestCostStatisticsTokenRejectsBadRangesAndDeletedUser(t *testing.T) {
	engine := costStatisticsTestRouter(t)
	for _, query := range []string{
		"?period=unknown", "?period=custom&start_timestamp=200&end_timestamp=100",
		"?period=custom&start_timestamp=100&end_timestamp=2678501", "?period=custom&start_timestamp=no&end_timestamp=200",
	} {
		w := costStatisticsRequest(engine, "/api/cost_statistics/token"+query, "personal-a", "", "127.0.0.1")
		require.Equal(t, http.StatusBadRequest, w.Code, query)
	}
	require.NoError(t, model.DB.Delete(&model.User{}, 2).Error)
	w := costStatisticsRequest(engine, "/api/cost_statistics/token"+costStatisticsRange, "personal-b", "", "127.0.0.1")
	require.Equal(t, http.StatusUnauthorized, w.Code)
}
