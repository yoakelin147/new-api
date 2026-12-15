package model

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func monthlyCostLogFixture() []Log {
	day := func(month, day int) int64 {
		return time.Date(2026, time.Month(month), day, 9, 0, 0, 0, time.Local).Unix()
	}
	base := Log{UserId: 7, Username: "customer", TokenId: 71, TokenName: "old-key", ModelName: "gpt-test", Group: "default", Type: LogTypeConsume, PromptTokens: 10, CompletionTokens: 5, Other: `{"group_ratio":0.5,"model_ratio":1,"completion_ratio":2,"token_audit":{"masked_key":"sk-old***"}}`}
	logs := make([]Log, 0, 8)
	for _, tc := range []struct {
		month, day, quota int
		name, other       string
		kind              int
	}{
		{10, 1, 100, "old-key", base.Other, LogTypeConsume},
		{10, 2, 200, "old-key", base.Other, LogTypeConsume},
		{10, 3, 50, "renamed-key", base.Other, LogTypeConsume},
		{10, 4, 80, "renamed-key", `{"group_ratio":1,"model_ratio":1,"completion_ratio":2,"token_audit":{"masked_key":"sk-old***"}}`, LogTypeConsume},
		{10, 5, 120, "renamed-key", `{"group_ratio":1,"model_ratio":2,"completion_ratio":2,"token_audit":{"masked_key":"sk-old***"}}`, LogTypeConsume},
		{11, 1, 160, "renamed-key", `{"group_ratio":1,"model_ratio":2,"completion_ratio":2,"token_audit":{"masked_key":"sk-old***"}}`, LogTypeConsume},
		{10, 6, 20, "renamed-key", `{"group_ratio":1,"model_ratio":2,"completion_ratio":2,"token_audit":{"masked_key":"sk-old***"}}`, LogTypeRefund},
	} {
		log := base
		log.CreatedAt, log.Quota, log.TokenName, log.Other, log.Type = day(tc.month, tc.day), tc.quota, tc.name, tc.other, tc.kind
		logs = append(logs, log)
	}
	other := base
	other.UserId = 8
	other.CreatedAt = day(10, 1)
	other.Quota = 999
	return append(logs, other)
}

func verifyMonthlyCostRows(t *testing.T, rows []*CostStatisticsRow, total int, summary CostStatisticsSummary) {
	t.Helper()
	require.Equal(t, 6, total)
	require.Len(t, rows, 6)
	require.Equal(t, CostStatisticsSummary{OriginalQuota: 1040, OriginalEstimated: true, Quota: 690, RequestCount: 7, PromptTokens: 70, CompletionTokens: 35, TotalTokens: 105}, summary)
	var old, renamedHalf, renamedFull, changedPrice, refund, nextMonth *CostStatisticsRow
	for _, row := range rows {
		require.Equal(t, "customer", row.Username)
		switch {
		case row.Date == "202611":
			nextMonth = row
		case row.Type == LogTypeRefund:
			refund = row
		case row.TokenName == "old-key":
			old = row
		case row.GroupRatio == .5:
			renamedHalf = row
		case row.ModelRatio == 2:
			changedPrice = row
		default:
			renamedFull = row
		}
	}
	for _, row := range []*CostStatisticsRow{old, renamedHalf, renamedFull, changedPrice, refund, nextMonth} {
		require.NotNil(t, row)
	}
	require.Equal(t, []int{300, 50, 80, 120, -20, 160}, []int{old.Quota, renamedHalf.Quota, renamedFull.Quota, changedPrice.Quota, refund.Quota, nextMonth.Quota})
	require.Equal(t, 2, old.RequestCount)
	require.Equal(t, 71, old.TokenId)
	require.Equal(t, 71, renamedHalf.TokenId)
}

func TestCostStatisticsMonthlyPreservesNamesPricesAndScope(t *testing.T) {
	truncateTables(t)
	logs := monthlyCostLogFixture()
	require.NoError(t, DB.Create(&logs).Error)
	// The current key name is newer than either historic snapshot in the logs.
	require.NoError(t, DB.Create(&Token{Id: 71, UserId: 7, Key: "fixture", Name: "latest-key-name"}).Error)
	query := CostStatisticsQuery{UserId: 7, StartTimestamp: time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local).Unix(), EndTimestamp: time.Date(2026, 11, 2, 0, 0, 0, 0, time.Local).Unix(), Granularity: "month", ExportAll: true}
	rows, total, summary, err := GetCostStatistics(query, 0, 0)
	require.NoError(t, err)
	verifyMonthlyCostRows(t, rows, total, summary)
	query.ExportAll = false
	page, total, pageSummary, err := GetCostStatistics(query, 0, 1)
	require.NoError(t, err)
	require.Len(t, page, 1)
	require.Equal(t, 6, total)
	require.Equal(t, summary, pageSummary)
	query.ExportAll = true
	query.Granularity = ""
	defaultRows, total, daySummary, err := GetCostStatistics(query, 0, 0)
	require.NoError(t, err)
	require.Equal(t, 7, total)
	require.Equal(t, summary, daySummary)
	query.Granularity = "day"
	explicitDay, _, _, err := GetCostStatistics(query, 0, 0)
	require.NoError(t, err)
	require.Equal(t, defaultRows, explicitDay)
	query.Granularity = "year"
	_, _, _, err = GetCostStatistics(query, 0, 0)
	require.EqualError(t, err, "granularity must be day or month")
}

func TestCostStatisticsMonthlyClickHouseAndOriginalSQLParity(t *testing.T) {
	store, _ := clickHouseTestDatabase(t)
	logs := monthlyCostLogFixture()
	fallback := failoverSQLTestDB(t)
	require.NoError(t, fallback.Create(&logs).Error)
	for i := range logs {
		require.NoError(t, store.Create(context.Background(), &logs[i]))
	}
	oldStore, oldLogDB := clickHouseLogs, LOG_DB
	t.Cleanup(func() { clickHouseLogs, LOG_DB = oldStore, oldLogDB })
	query := CostStatisticsQuery{UserId: 7, StartTimestamp: time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local).Unix(), EndTimestamp: time.Date(2026, 11, 2, 0, 0, 0, 0, time.Local).Unix(), Granularity: "month", ExportAll: true}
	clickHouseLogs = nil
	LOG_DB = fallback
	sqlRows, total, sqlSummary, err := GetCostStatistics(query, 0, 0)
	require.NoError(t, err)
	verifyMonthlyCostRows(t, sqlRows, total, sqlSummary)
	clickHouseLogs = store
	query.ReadState = NewLogReadState(context.Background())
	chRows, total, chSummary, err := GetCostStatistics(query, 0, 0)
	require.NoError(t, err)
	verifyMonthlyCostRows(t, chRows, total, chSummary)
	require.Equal(t, sqlRows, chRows)
	require.Equal(t, sqlSummary, chSummary)
	require.Equal(t, "clickhouse", query.ReadState.Source())
	store.fallback = fallback
	store.readDegraded.Store(true)
	query.ReadState = NewLogReadState(context.Background())
	originalRows, _, originalSummary, err := GetCostStatistics(query, 0, 0)
	require.NoError(t, err)
	require.Equal(t, sqlRows, originalRows)
	require.Equal(t, sqlSummary, originalSummary)
	require.Equal(t, "original", query.ReadState.Source())
}
