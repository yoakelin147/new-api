package relay

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type toolsTestBilling struct {
	settled  int
	refunded bool
}

func (s *toolsTestBilling) Settle(quota int) error   { s.settled = quota; return nil }
func (s *toolsTestBilling) Refund(*gin.Context)      { s.refunded = true }
func (s *toolsTestBilling) NeedsRefund() bool        { return !s.refunded && s.settled == 0 }
func (s *toolsTestBilling) GetPreConsumedQuota() int { return 375 }
func (s *toolsTestBilling) Reserve(int) error        { return nil }

// Runs the production HTTP adaptor, response classification, settlement and
// SQL log path; only the wallet session is replaced by a lifecycle recorder.
func TestDeepSeekToolsHTTPBilling(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Token{}, &model.Channel{}, &model.Log{}))
	oldDB, oldLogs := model.DB, model.LOG_DB
	oldLog, oldBatch, oldRedis, oldExport := common.LogConsumeEnabled, common.BatchUpdateEnabled, common.RedisEnabled, common.DataExportEnabled
	oldQuota := common.QuotaPerUnit
	model.DB, model.LOG_DB = db, db
	common.LogConsumeEnabled, common.BatchUpdateEnabled, common.RedisEnabled, common.DataExportEnabled = true, false, false, false
	common.QuotaPerUnit = 500000
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogs
		common.LogConsumeEnabled, common.BatchUpdateEnabled, common.RedisEnabled, common.DataExportEnabled = oldLog, oldBatch, oldRedis, oldExport
		common.QuotaPerUnit = oldQuota
	})
	require.NoError(t, db.Create(&model.User{Id: 701, Username: "test-tools", Quota: 1000000}).Error)
	require.NoError(t, db.Create(&model.Channel{Id: 701, Name: "test-tools", Key: "test-only"}).Error)
	for index, tc := range []struct {
		mode     int
		status   int
		response string
		billable bool
	}{
		{relayconstant.RelayModeToolsSearch, 200, `{"results":[{"title":"result"}]}`, true},
		{relayconstant.RelayModeToolsSearch, 200, `{"results":[]}`, false},
		{relayconstant.RelayModeToolsFetch, 200, `{"title":"page","content":"# page"}`, true},
		{relayconstant.RelayModeToolsFetch, 200, `{"title":"page","content":""}`, false},
		{relayconstant.RelayModeToolsSearch, 400, `{"error":{"message":"invalid query","type":"invalid_request_error"}}`, false},
		{relayconstant.RelayModeToolsSearch, 500, `{"error":{"message":"upstream unavailable","type":"server_error"}}`, false},
	} {
		t.Run(fmt.Sprint(index), func(t *testing.T) {
			path := "/v1/tools/search"
			if tc.mode == relayconstant.RelayModeToolsFetch {
				path = "/v1/tools/fetch"
			}
			body := `{"query":"test","url":"https://example.com","model":"deepseek-flash","need_content":false,"extra":0}`
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, path, r.URL.Path)
				require.Equal(t, "Bearer test-only", r.Header.Get("Authorization"))
				var received strings.Builder
				_, err := io.Copy(&received, r.Body)
				require.NoError(t, err)
				require.Equal(t, body, received.String())
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.response))
			}))
			defer upstream.Close()
			writer := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(writer)
			c.Request = httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
			c.Set("token_name", "test-token")
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeDeepSeek)
			common.SetContextKey(c, constant.ContextKeyChannelId, 701)
			common.SetContextKey(c, constant.ContextKeyChannelKey, "test-only")
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
			name := constant.DeepSeekSearchModel
			if tc.mode == relayconstant.RelayModeToolsFetch {
				name = constant.DeepSeekFetchModel
			}
			common.SetContextKey(c, constant.ContextKeyOriginalModel, name)
			billing := &toolsTestBilling{}
			info := &relaycommon.RelayInfo{Request: &dto.DeepSeekToolsRequest{RawBody: []byte(body)}, OriginModelName: name, RelayMode: tc.mode, RelayFormat: types.RelayFormatDeepSeekTools, UserId: 701, UserQuota: 1000000, UsingGroup: "default", Billing: billing, StartTime: time.Now()}
			_, err := helper.ModelPriceHelper(c, info, 0, &types.TokenCountMeta{})
			require.NoError(t, err)
			var logsBefore int64
			require.NoError(t, db.Model(&model.Log{}).Count(&logsBefore).Error)
			apiErr := DeepSeekToolsHelper(c, info)
			if tc.status >= 400 {
				require.NotNil(t, apiErr)
				require.Equal(t, tc.status, apiErr.StatusCode)
				info.Billing.Refund(c)
			} else {
				require.Nil(t, apiErr)
				require.Equal(t, tc.response, writer.Body.String())
			}
			if tc.billable {
				require.Equal(t, 375, billing.settled)
				require.False(t, billing.refunded)
				var log model.Log
				require.NoError(t, db.Order("id DESC").First(&log).Error)
				require.Equal(t, name, log.ModelName)
				require.Equal(t, 375, log.Quota)
				require.Equal(t, 0, log.PromptTokens+log.CompletionTokens)
			} else {
				require.True(t, billing.refunded)
				var count int64
				require.NoError(t, db.Model(&model.Log{}).Count(&count).Error)
				require.Equal(t, logsBefore, count)
			}
		})
	}
}
