package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGeminiSearchGroundingQuota(t *testing.T) {
	old := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	t.Cleanup(func() { common.QuotaPerUnit = old })

	for _, tc := range []struct {
		name, upstream                            string
		queries, prompt, wantQuota, wantSurcharge int
	}{
		{name: "Gemini 3 per query", upstream: "gemini-3-flash-preview", queries: 3, prompt: 100, wantQuota: 42100, wantSurcharge: 42000},
		{name: "mapped Gemini 2.5 per grounded prompt", upstream: "models/gemini-2.5-pro", queries: 3, prompt: 100, wantQuota: 35100, wantSurcharge: 35000},
		{name: "observed searches without token usage", upstream: "gemini-3-flash-preview", queries: 3, wantQuota: 42000, wantSurcharge: 42000},
		{name: "no executed searches", upstream: "gemini-3-flash-preview", prompt: 100, wantQuota: 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			info := &relaycommon.RelayInfo{
				OriginModelName:        "gemini-public-alias",
				GeminiSearchQueryCount: tc.queries,
				ChannelMeta:            &relaycommon.ChannelMeta{UpstreamModelName: tc.upstream},
				PriceData:              types.PriceData{ModelRatio: .5, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 2}},
			}
			summary := calculateTextQuotaSummary(c, info, &dto.Usage{PromptTokens: tc.prompt})
			require.Equal(t, tc.wantQuota, summary.Quota)
			require.Equal(t, tc.wantSurcharge, common.QuotaFromDecimal(summary.ToolCallSurchargeQuota))
			info.TieredBillingSnapshot = &billingexpr.BillingSnapshot{GroupRatio: 2}
			result := &billingexpr.TieredResult{ActualQuotaBeforeGroup: float64(tc.prompt) / 2}
			require.Equal(t, tc.wantQuota, composeTieredTextQuota(info, summary, tc.prompt, result))
		})
	}
}

func TestGeminiSearchGroundingSettlesAndRecordsToolUsage(t *testing.T) {
	old := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	t.Cleanup(func() { common.QuotaPerUnit = old })

	for _, mode := range []string{"text", "tiered", "audio"} {
		t.Run(mode, func(t *testing.T) {
			truncate(t)
			const initialQuota = 2_000_000
			seedUser(t, 407, initialQuota)
			seedChannel(t, 407)
			seedToken(t, 407, 407, "fixture-google-search", initialQuota)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
			info := &relaycommon.RelayInfo{
				UserId: 407, TokenId: 407, TokenKey: "fixture-google-search",
				UserSetting: dto.UserSetting{BillingPreference: "wallet_only"},
				StartTime:   time.Now(), OriginModelName: "gemini-public-search-preview",
				GeminiSearchQueryCount: 2,
				ChannelMeta:            &relaycommon.ChannelMeta{ChannelId: 407, UpstreamModelName: "gemini-3-flash-preview"},
				PriceData:              types.PriceData{ModelRatio: 1, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 1}},
			}
			usage := &dto.Usage{PromptTokens: 100, TotalTokens: 100, PromptTokensDetails: dto.InputTokenDetails{TextTokens: 100}}
			if mode == "tiered" {
				const expr = `tier("base", p * 2)`
				info.TieredBillingSnapshot = &billingexpr.BillingSnapshot{
					BillingMode: "tiered_expr", ExprString: expr, ExprHash: billingexpr.ExprHashString(expr),
					QuotaPerUnit: common.QuotaPerUnit, GroupRatio: 1,
				}
			}
			require.Nil(t, PreConsumeBilling(c, 100, info))
			if mode == "audio" {
				PostAudioConsumeQuota(c, info, usage, "")
			} else {
				PostTextConsumeQuota(c, info, usage, nil)
			}
			const wantQuota = 14100 // 100 token quota + 2 * $14 / 1,000 * 500,000.
			user, err := model.GetUserById(info.UserId, false)
			require.NoError(t, err)
			require.Equal(t, initialQuota-wantQuota, user.Quota)
			token, err := model.GetTokenById(info.TokenId)
			require.NoError(t, err)
			require.Equal(t, initialQuota-wantQuota, token.RemainQuota)
			var record model.Log
			require.NoError(t, model.LOG_DB.Where("user_id = ? AND type = ?", info.UserId, model.LogTypeConsume).Take(&record).Error)
			require.Equal(t, wantQuota, record.Quota)
			var log struct {
				ToolUsage map[string]struct {
					CallCount int     `json:"call_count"`
					Price     float64 `json:"price"`
				} `json:"tool_usage"`
				WebSearchCalls int `json:"web_search_call_count"`
			}
			require.NoError(t, common.UnmarshalJsonStr(record.Other, &log))
			require.Len(t, log.ToolUsage, 1)
			require.Equal(t, 2, log.ToolUsage["google_search"].CallCount)
			require.Equal(t, 14.0, log.ToolUsage["google_search"].Price)
			require.Equal(t, 2, log.WebSearchCalls)
		})
	}
}
