package model

import (
	"strconv"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetProfitStatisticsCalculatesProfitByRatios(t *testing.T) {
	truncateTables(t)
	common.QuotaPerUnit = 500000

	base := time.Date(2026, 7, 17, 10, 0, 0, 0, time.Local)
	require.NoError(t, DB.Create(&Channel{Id: 18, Name: "Azure", Key: "key"}).Error)
	require.NoError(t, DB.Create(&ChannelProfitRatio{
		ChannelId:     18,
		UpstreamRatio: 0.3,
		Enabled:       true,
	}).Error)
	require.NoError(t, DB.Create(&Log{
		UserId:           7,
		Username:         "alice",
		CreatedAt:        base.Unix(),
		Type:             LogTypeConsume,
		ModelName:        "gpt-5.5",
		Group:            "default",
		ChannelId:        18,
		Quota:            int(100 * common.QuotaPerUnit),
		PromptTokens:     100,
		CompletionTokens: 50,
		Other:            `{"group_ratio":0.5}`,
	}).Error)

	rows, total, summary, err := GetProfitStatistics(ProfitStatisticsQuery{
		LogType:        LogTypeConsume,
		StartTimestamp: base.Add(-time.Hour).Unix(),
		EndTimestamp:   base.Add(time.Hour).Unix(),
	}, 0, 10)
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, rows, 1)

	row := rows[0]
	require.NotNil(t, row.UpstreamRatio)
	require.NotNil(t, row.UpstreamCost)
	require.NotNil(t, row.Profit)
	require.NotNil(t, row.ProfitRate)
	assert.Equal(t, "Azure", row.ChannelName)
	assert.Equal(t, 0.5, row.CustomerRatio)
	assert.Equal(t, 0.3, *row.UpstreamRatio)
	assert.InDelta(t, 100, row.CustomerAmount, 0.000001)
	assert.InDelta(t, 200, row.OriginalAmount, 0.000001)
	assert.InDelta(t, 60, *row.UpstreamCost, 0.000001)
	assert.InDelta(t, 40, *row.Profit, 0.000001)
	assert.InDelta(t, 0.4, *row.ProfitRate, 0.000001)
	assert.Equal(t, ProfitCostStatusConfigured, row.CostStatus)
	assert.InDelta(t, 60, summary.UpstreamCost, 0.000001)
	assert.InDelta(t, 40, summary.Profit, 0.000001)
	assert.InDelta(t, 0.4, summary.ProfitRate, 0.000001)
}

func TestGetProfitStatisticsMarksUnconfiguredCost(t *testing.T) {
	truncateTables(t)
	common.QuotaPerUnit = 500000

	base := time.Date(2026, 7, 17, 10, 0, 0, 0, time.Local)
	require.NoError(t, DB.Create(&Channel{Id: 18, Name: "Azure", Key: "key"}).Error)
	require.NoError(t, DB.Create(&Log{
		UserId:    7,
		Username:  "alice",
		CreatedAt: base.Unix(),
		Type:      LogTypeConsume,
		ModelName: "gpt-5.5",
		Group:     "default",
		ChannelId: 18,
		Quota:     int(100 * common.QuotaPerUnit),
		Other:     `{"group_ratio":0.5}`,
	}).Error)

	rows, total, summary, err := GetProfitStatistics(ProfitStatisticsQuery{
		LogType:        LogTypeConsume,
		StartTimestamp: base.Add(-time.Hour).Unix(),
		EndTimestamp:   base.Add(time.Hour).Unix(),
	}, 0, 10)
	require.NoError(t, err)
	require.Equal(t, 1, total)

	row := rows[0]
	assert.Nil(t, row.UpstreamRatio)
	assert.Nil(t, row.UpstreamCost)
	assert.Nil(t, row.Profit)
	assert.Equal(t, ProfitCostStatusUnconfigured, row.CostStatus)
	assert.Equal(t, 1, summary.UnconfiguredRows)
	assert.InDelta(t, 100, summary.UnconfiguredAmount, 0.000001)
}

func TestGetProfitStatisticsSummaryProfitRateIgnoresUnconfiguredAmount(t *testing.T) {
	truncateTables(t)
	common.QuotaPerUnit = 500000

	base := time.Date(2026, 7, 17, 10, 0, 0, 0, time.Local)
	require.NoError(t, DB.Create(&Channel{Id: 18, Name: "Configured", Key: "key"}).Error)
	require.NoError(t, DB.Create(&Channel{Id: 19, Name: "Unconfigured", Key: "key"}).Error)
	require.NoError(t, DB.Create(&ChannelProfitRatio{
		ChannelId:     18,
		UpstreamRatio: 0.3,
		Enabled:       true,
	}).Error)
	require.NoError(t, DB.Create(&Log{
		UserId:    7,
		Username:  "alice",
		CreatedAt: base.Unix(),
		Type:      LogTypeConsume,
		ModelName: "gpt-5.5",
		Group:     "default",
		ChannelId: 18,
		Quota:     int(100 * common.QuotaPerUnit),
		Other:     `{"group_ratio":0.5}`,
	}).Error)
	require.NoError(t, DB.Create(&Log{
		UserId:    7,
		Username:  "alice",
		CreatedAt: base.Unix(),
		Type:      LogTypeConsume,
		ModelName: "gpt-5.5",
		Group:     "default",
		ChannelId: 19,
		Quota:     int(100 * common.QuotaPerUnit),
		Other:     `{"group_ratio":0.5}`,
	}).Error)

	_, _, summary, err := GetProfitStatistics(ProfitStatisticsQuery{
		LogType:        LogTypeConsume,
		StartTimestamp: base.Add(-time.Hour).Unix(),
		EndTimestamp:   base.Add(time.Hour).Unix(),
	}, 0, 10)
	require.NoError(t, err)

	assert.InDelta(t, 200, summary.CustomerAmount, 0.000001)
	assert.InDelta(t, 100, summary.UnconfiguredAmount, 0.000001)
	assert.InDelta(t, 40, summary.Profit, 0.000001)
	assert.InDelta(t, 0.4, summary.ProfitRate, 0.000001)
}

func TestGetProfitStatisticsSeparatesUsersByDefault(t *testing.T) {
	truncateTables(t)
	common.QuotaPerUnit = 500000

	base := time.Date(2026, 7, 17, 10, 0, 0, 0, time.Local)
	require.NoError(t, DB.Create(&Channel{Id: 18, Name: "Azure", Key: "key"}).Error)
	require.NoError(t, DB.Create(&ChannelProfitRatio{
		ChannelId:     18,
		UpstreamRatio: 0.3,
		Enabled:       true,
	}).Error)
	for _, username := range []string{"alice", "bob"} {
		require.NoError(t, DB.Create(&Log{
			UserId:    7,
			Username:  username,
			CreatedAt: base.Unix(),
			Type:      LogTypeConsume,
			ModelName: "gpt-5.5",
			Group:     "default",
			ChannelId: 18,
			Quota:     int(100 * common.QuotaPerUnit),
			Other:     `{"group_ratio":0.5}`,
		}).Error)
	}

	rows, total, _, err := GetProfitStatistics(ProfitStatisticsQuery{
		LogType:        LogTypeConsume,
		StartTimestamp: base.Add(-time.Hour).Unix(),
		EndTimestamp:   base.Add(time.Hour).Unix(),
	}, 0, 10)
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.Len(t, rows, 2)

	assert.Equal(t, "alice", rows[0].Username)
	assert.Equal(t, 1, rows[0].RequestCount)
	assert.InDelta(t, 100, rows[0].CustomerAmount, 0.000001)
	assert.Equal(t, "bob", rows[1].Username)
	assert.Equal(t, 1, rows[1].RequestCount)
	assert.InDelta(t, 100, rows[1].CustomerAmount, 0.000001)
}

func TestGetProfitStatisticsShowsUsernameWhenFiltered(t *testing.T) {
	truncateTables(t)
	common.QuotaPerUnit = 500000

	base := time.Date(2026, 7, 17, 10, 0, 0, 0, time.Local)
	require.NoError(t, DB.Create(&Channel{Id: 18, Name: "Azure", Key: "key"}).Error)
	require.NoError(t, DB.Create(&ChannelProfitRatio{
		ChannelId:     18,
		UpstreamRatio: 0.3,
		Enabled:       true,
	}).Error)
	for _, username := range []string{"alice", "bob"} {
		require.NoError(t, DB.Create(&Log{
			UserId:    7,
			Username:  username,
			CreatedAt: base.Unix(),
			Type:      LogTypeConsume,
			ModelName: "gpt-5.5",
			Group:     "default",
			ChannelId: 18,
			Quota:     int(100 * common.QuotaPerUnit),
			Other:     `{"group_ratio":0.5}`,
		}).Error)
	}

	rows, total, _, err := GetProfitStatistics(ProfitStatisticsQuery{
		LogType:        LogTypeConsume,
		StartTimestamp: base.Add(-time.Hour).Unix(),
		EndTimestamp:   base.Add(time.Hour).Unix(),
		Username:       "alice",
	}, 0, 10)
	require.NoError(t, err)
	require.Equal(t, 1, total)

	assert.Equal(t, "alice", rows[0].Username)
	assert.Equal(t, 1, rows[0].RequestCount)
	assert.InDelta(t, 100, rows[0].CustomerAmount, 0.000001)
}

func TestGetProfitStatisticsSeparatesChangedCustomerRatios(t *testing.T) {
	truncateTables(t)
	common.QuotaPerUnit = 500000

	base := time.Date(2026, 7, 17, 10, 0, 0, 0, time.Local)
	require.NoError(t, DB.Create(&Channel{Id: 18, Name: "Claude", Key: "key"}).Error)
	require.NoError(t, DB.Create(&ChannelProfitRatio{
		ChannelId:     18,
		UpstreamRatio: 0.4,
		Enabled:       true,
	}).Error)
	for _, item := range []struct {
		ratio string
		quota int
	}{
		{ratio: `{"group_ratio":0.4}`, quota: int(40 * common.QuotaPerUnit)},
		{ratio: `{"group_ratio":4}`, quota: int(80 * common.QuotaPerUnit)},
	} {
		require.NoError(t, DB.Create(&Log{
			UserId:    7,
			Username:  "alice",
			CreatedAt: base.Unix(),
			Type:      LogTypeConsume,
			ModelName: "claude-sonnet-4-6",
			Group:     "Claude Code专属",
			ChannelId: 18,
			Quota:     item.quota,
			Other:     item.ratio,
		}).Error)
	}

	rows, total, summary, err := GetProfitStatistics(ProfitStatisticsQuery{
		LogType:        LogTypeConsume,
		StartTimestamp: base.Add(-time.Hour).Unix(),
		EndTimestamp:   base.Add(time.Hour).Unix(),
		Username:       "alice",
	}, 0, 10)
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.Len(t, rows, 2)

	rowsByRatio := map[float64]*ProfitStatisticsRow{}
	for _, row := range rows {
		rowsByRatio[row.CustomerRatio] = row
	}
	require.Contains(t, rowsByRatio, 0.4)
	require.Contains(t, rowsByRatio, 4.0)

	assert.InDelta(t, 40, rowsByRatio[0.4].CustomerAmount, 0.000001)
	assert.InDelta(t, 100, rowsByRatio[0.4].OriginalAmount, 0.000001)
	require.NotNil(t, rowsByRatio[0.4].Profit)
	assert.InDelta(t, 0, *rowsByRatio[0.4].Profit, 0.000001)

	assert.InDelta(t, 80, rowsByRatio[4.0].CustomerAmount, 0.000001)
	assert.InDelta(t, 20, rowsByRatio[4.0].OriginalAmount, 0.000001)
	require.NotNil(t, rowsByRatio[4.0].Profit)
	assert.InDelta(t, 72, *rowsByRatio[4.0].Profit, 0.000001)

	assert.InDelta(t, 120, summary.CustomerAmount, 0.000001)
	assert.InDelta(t, 72, summary.Profit, 0.000001)
}

func TestProfitRatioSnapshotsAndRefunds(t *testing.T) {
	truncateTables(t)
	oldUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	t.Cleanup(func() { common.QuotaPerUnit = oldUnit })
	require.NoError(t, DB.Create(&ChannelProfitRatio{ChannelId: 18, UpstreamRatio: .2, Enabled: true}).Error)
	require.NoError(t, DB.Create(&ChannelProfitRatio{ChannelId: 18, ModelName: "break-even", UpstreamRatio: .9, Enabled: true}).Error)
	for _, item := range []struct {
		name        string
		kind, quota int
		other       string
	}{
		{"net-zero", LogTypeConsume, 9, `{"group_ratio":0.9}`},
		{"net-zero", LogTypeRefund, 9, `{"group_ratio":0.9}`},
		{"break-even", LogTypeConsume, 1, `{"group_ratio":0.9}`},
		{"free", LogTypeConsume, 0, `{"group_ratio":0}`},
		{"legacy", LogTypeConsume, 100, `{}`},
		{"precise", LogTypeConsume, 90, `{"group_ratio":0.9}`},
		{"precise", LogTypeConsume, 90, `{"group_ratio":0.9000000001}`},
		{"contract", LogTypeConsume, 12, `{"agent_billing":{"cost_ratio":0.25,"cost_quota":6,"original_quota":23,"pending":true}}`},
		{"contract", LogTypeRefund, 2, `{"agent_task_settlement":true,"agent_billing":{"cost_ratio":0.25,"cost_quota":5,"original_quota":19,"reserved_original_quota":23}}`},
		{"contract", LogTypeConsume, 10, `{"agent_billing":{"cost_ratio":0.25,"cost_quota":5}}`},
		{"free-contract", LogTypeConsume, 50, `{"agent_billing":{"cost_ratio":0,"cost_quota":0,"original_quota":100}}`},
	} {
		require.NoError(t, LOG_DB.Create(&Log{CreatedAt: 100, ChannelId: 18, ModelName: item.name, Username: item.name, Type: item.kind, Quota: item.quota, Other: item.other}).Error)
	}
	rows, total, summary, err := GetProfitStatistics(ProfitStatisticsQuery{ExportAll: true}, 0, 0)
	require.NoError(t, err)
	require.Equal(t, 8, total)
	require.Equal(t, 10, summary.RequestCount)
	require.Equal(t, 1, summary.EstimatedRows)
	require.Equal(t, 291/500000.0, summary.CustomerAmount)
	byName := make(map[string][]*ProfitStatisticsRow)
	for _, row := range rows {
		byName[row.Username] = append(byName[row.Username], row)
	}
	require.Len(t, byName["precise"], 2)
	require.ElementsMatch(t, []float64{.9, .9000000001}, []float64{byName["precise"][0].CustomerRatio, byName["precise"][1].CustomerRatio})
	require.Equal(t, .9, byName["net-zero"][0].CustomerRatio)
	require.Zero(t, byName["net-zero"][0].OriginalAmount)
	require.Nil(t, byName["net-zero"][0].ProfitRate)
	require.Zero(t, *byName["break-even"][0].Profit)
	require.Zero(t, *byName["break-even"][0].ProfitRate)
	require.Zero(t, byName["free"][0].CustomerRatio)
	require.Equal(t, 1.0, byName["legacy"][0].CustomerRatio)
	require.Equal(t, ProfitCostStatusEstimated, byName["legacy"][0].CostStatus)
	contract := byName["contract"][0]
	require.Equal(t, .25, contract.CustomerRatio)
	require.Equal(t, 10/500000.0, contract.CustomerAmount)
	require.Equal(t, 39/500000.0, contract.OriginalAmount) // 19 from snapshot + 5 / 0.25 from a legacy charge.
	require.InDelta(t, 7.8/500000.0, *contract.UpstreamCost, 1e-16)
	require.InDelta(t, 2.2/500000.0, *contract.Profit, 1e-16)
	free := byName["free-contract"][0]
	require.Zero(t, free.CustomerRatio)
	require.Zero(t, free.CustomerAmount)
	require.Equal(t, 100/500000.0, free.OriginalAmount)
	require.InDelta(t, -20/500000.0, *free.Profit, 1e-16)
}

func TestGetProfitStatisticsScansAllBatches(t *testing.T) {
	truncateTables(t)
	common.QuotaPerUnit = 500000

	base := time.Date(2026, 7, 22, 0, 0, 0, 0, time.Local)
	require.NoError(t, DB.Create(&Channel{Id: 18, Name: "Azure", Key: "key"}).Error)
	require.NoError(t, DB.Create(&ChannelProfitRatio{
		ChannelId:     18,
		UpstreamRatio: 0.1,
		Enabled:       true,
	}).Error)
	logs := make([]*Log, 0, 2500)
	for i := 0; i < 2500; i++ {
		logs = append(logs, &Log{
			UserId:    7,
			Username:  "transsion",
			CreatedAt: base.Add(time.Duration(i) * time.Second).Unix(),
			Type:      LogTypeConsume,
			ModelName: "gpt-5.6-sol",
			Group:     "OpenAI官方",
			ChannelId: 18,
			Quota:     100,
			Other:     `{"group_ratio":0.5}`,
		})
	}
	require.NoError(t, DB.CreateInBatches(&logs, 200).Error)

	rows, total, summary, err := GetProfitStatistics(ProfitStatisticsQuery{
		LogType:        LogTypeConsume,
		StartTimestamp: base.Unix(),
		EndTimestamp:   base.Add(2499 * time.Second).Unix(),
		Username:       "transsion",
	}, 0, 10)
	require.NoError(t, err)

	require.Equal(t, 1, total)
	require.Len(t, rows, 1)
	assert.Equal(t, 2500, summary.RequestCount)
	assert.InDelta(t, 0.5, rows[0].CustomerRatio, 0.000001)
	assert.InDelta(t, 0.5, summary.CustomerAmount, 0.000001)
	assert.InDelta(t, 1, summary.OriginalAmount, 0.000001)
	assert.InDelta(t, 0.1, summary.UpstreamCost, 0.000001)
	assert.InDelta(t, 0.4, summary.Profit, 0.000001)
}

func TestGetProfitStatisticsExportAllBypassesPagination(t *testing.T) {
	truncateTables(t)
	common.QuotaPerUnit = 500000

	base := time.Date(2026, 7, 23, 0, 0, 0, 0, time.Local)
	require.NoError(t, DB.Create(&Channel{Id: 18, Name: "Azure", Key: "key"}).Error)
	require.NoError(t, DB.Create(&ChannelProfitRatio{ChannelId: 18, UpstreamRatio: 0.1, Enabled: true}).Error)
	logs := make([]*Log, 0, 120)
	for i := 0; i < 120; i++ {
		logs = append(logs, &Log{
			UserId: 7, Username: "user-" + strconv.Itoa(i), CreatedAt: base.Unix(),
			Type: LogTypeConsume, ModelName: "model-" + strconv.Itoa(i), Group: "default",
			ChannelId: 18, Quota: int(common.QuotaPerUnit), Other: `{"group_ratio":1}`,
		})
	}
	require.NoError(t, DB.CreateInBatches(&logs, 50).Error)

	query := ProfitStatisticsQuery{
		LogType: LogTypeConsume, StartTimestamp: base.Add(-time.Minute).Unix(),
		EndTimestamp: base.Add(time.Minute).Unix(),
	}
	rows, total, _, err := GetProfitStatistics(query, 0, 100)
	require.NoError(t, err)
	require.Equal(t, 120, total)
	require.Len(t, rows, 100)

	query.ExportAll = true
	rows, total, _, err = GetProfitStatistics(query, 0, 0)
	require.NoError(t, err)
	require.Equal(t, 120, total)
	require.Len(t, rows, 120)
}

func TestChannelProfitRatioSpecificMatchWins(t *testing.T) {
	ratios := []ChannelProfitRatio{
		{Id: 1, ChannelId: 18, UpstreamRatio: 0.3},
		{Id: 2, ChannelId: 18, ModelName: "gpt-5.5", UpstreamRatio: 0.2},
		{Id: 3, ChannelId: 18, ModelName: "gpt-5.5", Group: "vip", UpstreamRatio: 0.1},
	}

	sortChannelRatiosForTest(ratios)
	ratio, ok := matchChannelProfitRatio(ratios, "gpt-5.5", "vip")
	require.True(t, ok)
	assert.Equal(t, 0.1, ratio.UpstreamRatio)

	ratio, ok = matchChannelProfitRatio(ratios, "gpt-5.5", "default")
	require.True(t, ok)
	assert.Equal(t, 0.2, ratio.UpstreamRatio)

	ratio, ok = matchChannelProfitRatio(ratios, "gpt-4", "default")
	require.True(t, ok)
	assert.Equal(t, 0.3, ratio.UpstreamRatio)
}

func sortChannelRatiosForTest(ratios []ChannelProfitRatio) {
	for i := 0; i < len(ratios)-1; i++ {
		for j := i + 1; j < len(ratios); j++ {
			if channelProfitRatioScore(ratios[j]) > channelProfitRatioScore(ratios[i]) {
				ratios[i], ratios[j] = ratios[j], ratios[i]
			}
		}
	}
}
