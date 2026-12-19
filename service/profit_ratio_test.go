package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// Mixed small charges reproduce a 0.9000000000000002 multiplier when the report
// recomputes the multiplier from two floating-point sums. Prices are synthetic.
func TestProfitRatioMatchesSettledWalletAndToken(t *testing.T) {
	truncate(t)
	previousUnit, previousExport := common.QuotaPerUnit, common.DataExportEnabled
	common.QuotaPerUnit, common.DataExportEnabled = 500000, false
	t.Cleanup(func() { common.QuotaPerUnit, common.DataExportEnabled = previousUnit, previousExport })
	require.NoError(t, model.DB.AutoMigrate(&model.ChannelProfitRatio{}))
	const initial = 2_000_000
	const id = 442
	seedUser(t, id, initial)
	seedChannel(t, id)
	seedToken(t, id, id, "fixture-profit", initial)
	for i := range 63 {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		ctx.Set("username", "test_user")
		info := &relaycommon.RelayInfo{
			UserId: id, TokenId: id, TokenKey: "fixture-profit",
			UsingGroup: "deepseek", OriginModelName: "deepseek-v4.1-flash",
			StartTime: time.Now(), FirstResponseTime: time.Now(),
			UserSetting: dto.UserSetting{BillingPreference: "wallet_only"},
			ChannelMeta: &relaycommon.ChannelMeta{ChannelId: id},
			PriceData:   types.PriceData{ModelRatio: .083, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: .9}},
		}
		prompt := 13
		if i >= 38 {
			prompt = 1952
		}
		require.Nil(t, PreConsumeBilling(ctx, 10, info))
		PostTextConsumeQuota(ctx, info, &dto.Usage{PromptTokens: prompt, TotalTokens: prompt}, nil)
	}
	// Per request the quota rounds to 1 or 146, including precharge adjustments.
	const charged = 38*1 + 25*146
	checkBalances := func() {
		t.Helper()
		require.Equal(t, initial-charged, getUserQuota(t, id))
		require.Equal(t, initial-charged, getTokenRemainQuota(t, id))
		require.Equal(t, charged, getTokenUsedQuota(t, id))
	}
	checkBalances()
	// Make the daily bucket deterministic even if the test runs across midnight.
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).Where("user_id = ?", id).Update("created_at", 100).Error)
	fees, _, totals, err := model.GetCostStatistics(model.CostStatisticsQuery{UserId: id, ExportAll: true}, 0, 0)
	require.NoError(t, err)
	require.Len(t, fees, 1)
	require.Equal(t, charged, totals.Quota)
	require.Equal(t, .9, fees[0].GroupRatio)
	for _, export := range []bool{false, true} {
		rows, total, summary, err := model.GetProfitStatistics(model.ProfitStatisticsQuery{ChannelId: id, LogType: model.LogTypeConsume, ExportAll: export}, 0, 20)
		require.NoError(t, err)
		require.Equal(t, 1, total)
		require.Len(t, rows, 1)
		require.Equal(t, 63, summary.RequestCount)
		require.Equal(t, 49294, summary.TotalTokens)
		require.Equal(t, model.ProfitCostStatusUnconfigured, rows[0].CostStatus)
		require.Nil(t, rows[0].UpstreamRatio)
		t.Logf("wallet and token charged %d, original %g, paid %g, fee ratio %g, profit ratio %g", charged, summary.OriginalAmount, summary.CustomerAmount, fees[0].GroupRatio, rows[0].CustomerRatio)
		require.Equal(t, .9, rows[0].CustomerRatio)
		require.Equal(t, charged/500000.0, summary.CustomerAmount)
		require.InDelta(t, totals.OriginalQuota/common.QuotaPerUnit, summary.OriginalAmount, 1e-15)
	}
	checkBalances()
}
