package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestCostStatisticsVideoPhasesDoNotDoubleCountTasks(t *testing.T) {
	truncateTables(t)
	base := Log{UserId: 7, Username: "customer", TokenId: 71, TokenName: "video-key", ModelName: "seedance", Group: "default", CreatedAt: time.Now().Unix(), Type: LogTypeConsume}
	for _, sample := range []struct {
		quota, tokens, seconds int
		other                  string
	}{
		{100, 0, 1, `{"group_ratio":0.5,"billing_mode":"tiered_expr","matched_tier":"480p","billing_phase":"precharge","unit_prices_resolved":true,"output_unit_price":23,"video_token_billing":{"resolution":"480p","estimated_tokens":48038,"unit_price":23}}`},
		{100, 0, 1, `{"group_ratio":0.5,"billing_mode":"tiered_expr","matched_tier":"480p","billing_phase":"precharge","unit_prices_resolved":true,"output_unit_price":23,"video_token_billing":{"resolution":"480p","estimated_tokens":48038,"unit_price":23}}`},
		{20, 50638, 100, `{"group_ratio":0.5,"billing_mode":"tiered_expr","matched_tier":"480p","billing_phase":"settlement","unit_prices_resolved":true,"output_unit_price":23,"video_token_billing":{"resolution":"480p","estimated_tokens":48038,"tokens":50638,"unit_price":23,"output_seconds":5.25,"settled":true}}`},
		{30, 60000, 200, `{"group_ratio":0.5,"billing_mode":"tiered_expr","matched_tier":"480p","billing_phase":"settlement","unit_prices_resolved":true,"output_unit_price":23,"video_token_billing":{"resolution":"480p","estimated_tokens":48038,"tokens":60000,"unit_price":23,"settled":true}}`},
	} {
		log := base
		log.Quota, log.CompletionTokens, log.UseTime, log.Other = sample.quota, sample.tokens, sample.seconds, sample.other
		require.NoError(t, LOG_DB.Create(&log).Error)
	}
	for _, granularity := range []string{"day", "month"} {
		rows, total, summary, err := GetCostStatistics(CostStatisticsQuery{UserId: 7, Granularity: granularity, ExportAll: true}, 0, 1)
		require.NoError(t, err)
		require.Equal(t, 2, total)
		require.Equal(t, CostStatisticsSummary{OriginalQuota: 500, OriginalEstimated: true, Quota: 250, RequestCount: 2, CompletionTokens: 110638, TotalTokens: 110638}, summary)
		for _, row := range rows {
			encoded, err := common.Marshal(row)
			require.NoError(t, err)
			var fields map[string]any
			require.NoError(t, common.Unmarshal(encoded, &fields))
			require.Equal(t, "480p", fields["video_resolution"])
			require.Equal(t, false, fields["video_has_reference"])
			if row.RequestCount == 2 {
				require.Equal(t, "precharge", fields["billing_phase"])
				require.Equal(t, float64(96076), fields["video_estimated_tokens"])
				require.Equal(t, float64(0), fields["video_tokens"])
			} else {
				require.Equal(t, "settlement", fields["billing_phase"])
				require.Equal(t, float64(2), fields["video_settlement_count"])
				require.Equal(t, float64(110638), fields["video_tokens"])
				require.Equal(t, float64(0), fields["video_estimated_tokens"])
				require.Equal(t, 150, row.UseTimeSeconds)
			}
		}
	}
}

func TestCostStatisticsSeparatesVideoSpecificationsAndRefunds(t *testing.T) {
	truncateTables(t)
	base := Log{UserId: 7, TokenId: 71, TokenName: "original-key", ModelName: "video", Group: "default", CreatedAt: time.Now().Unix(), Type: LogTypeRefund, Quota: 10, CompletionTokens: 100}
	for _, spec := range []string{
		`{"resolution":"480p","has_video":false,"tokens":100,"unit_price":23,"settled":true}`,
		`{"resolution":"480p","has_video":true,"tokens":100,"unit_price":14,"settled":true}`,
		`{"resolution":"720p","has_video":false,"tokens":100,"unit_price":23,"settled":true}`,
	} {
		log := base
		log.Other = `{"group_ratio":1,"billing_mode":"video_token","billing_phase":"settlement","video_token_billing":` + spec + `}`
		require.NoError(t, LOG_DB.Create(&log).Error)
	}
	rows, total, summary, err := GetCostStatistics(CostStatisticsQuery{UserId: 7, Granularity: "month"}, 0, 100)
	require.NoError(t, err)
	require.Equal(t, 3, total)
	require.Equal(t, CostStatisticsSummary{OriginalQuota: -30, OriginalEstimated: true, Quota: -30, CompletionTokens: 300, TotalTokens: 300}, summary)
	for _, row := range rows {
		require.Zero(t, row.RequestCount)
		require.Equal(t, -10, row.Quota)
	}
}
