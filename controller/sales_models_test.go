package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSalesModelPerformanceSeparatesCompletionCohorts(t *testing.T) {
	start := time.Unix(0, 0).Unix()
	end := start + 3600
	relay := salesRelayPerformance(model.PerfMetricSummary{
		ModelName: "text", RequestCount: 30, SuccessCount: 21, TotalLatencyMs: 48000,
		OutputTokens: 600, GenerationMs: 30000, TtftCount: 10, TtftSumMs: 2400,
	}, start, end)
	require.Equal(t, salesModelPerformance{ModelName: "text", Requests: 30, Samples: 30, RPM: 0.5,
		SuccessRate: new(70.0), LatencyMs: new(1600.0), TPS: new(20.0), TTFTMs: new(240.0)}, relay)
	task := salesTaskPerformance(model.SalesTaskSummary{
		ModelName: "video", Accepted: 3, Finished: 5, Succeeded: 4, DurationSamples: 3, TotalDuration: 60,
	}, start, end)
	require.Equal(t, salesModelPerformance{ModelName: "video", Requests: 3, Samples: 5, RPM: 0.05,
		SuccessRate: new(80.0), LatencyMs: new(20000.0)}, task)
	pending := salesTaskPerformance(model.SalesTaskSummary{ModelName: "video", Accepted: 2}, start, end)
	require.Nil(t, pending.SuccessRate)
	require.Nil(t, pending.LatencyMs)
}

func TestSalesRelayWindowExcludesBucketsStillFlushing(t *testing.T) {
	at := time.Date(2026, 12, 3, 12, 3, 0, 0, time.UTC)
	end := salesRelayWindowEnd(at, 60*60, 5)
	require.Equal(t, at.Truncate(time.Hour).Add(-time.Hour).Unix(), end)
	require.Equal(t, at.Truncate(time.Hour).Unix(), salesRelayWindowEnd(at.Add(2*time.Minute), 60*60, 5))
}

func TestSalesPagesFilterBeforeSlicing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodGet, "/catalog?p=2&page_size=1&q=%20SEED%20&group=video", nil)
	page, ok := salesPageQuery(ctx, 10, 100)
	require.True(t, ok)
	rows := []model.SalesCatalogItem{
		{ModelName: "seed-a", EnableGroups: []string{"video"}},
		{ModelName: "seed-b", EnableGroups: []string{"default"}},
		{ModelName: "seed-c", EnableGroups: []string{"video"}},
		{ModelName: "other", EnableGroups: []string{"video"}},
	}
	matches := salesMatchingModels(rows, salesKeyword(ctx), ctx.Query("group"))
	require.Equal(t, []model.SalesCatalogItem{rows[2]}, salesPageItems(page, matches))
	require.Equal(t, 2, page.Total)
	require.Empty(t, salesMatchingModels(rows, "", "internal"))
	page.Page = 3
	require.Empty(t, salesPageItems(page, matches))

	for _, query := range []string{"?p=-1", "?page_size=101", "?p=999999999999999999999"} {
		recorder := httptest.NewRecorder()
		ctx, _ = gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/catalog"+query, nil)
		_, ok = salesPageQuery(ctx, 10, 100)
		require.False(t, ok)
		require.Equal(t, http.StatusBadRequest, recorder.Code)
	}
}

func TestSalesChartRanksOnlyVisibleSamples(t *testing.T) {
	allowed := map[string]bool{"quiet": true, "busy": true, "missing": true}
	rows := []salesModelPerformance{
		{ModelName: "quiet", Requests: 5, SuccessRate: new(99.0)},
		{ModelName: "busy", Requests: 20, SuccessRate: new(95.0)},
		{ModelName: "missing"},
		{ModelName: "private", Requests: 1000, SuccessRate: new(100.0)},
	}
	bySuccess := rankSalesPerformance(append([]salesModelPerformance{}, rows...), allowed, "success_rate")
	require.Len(t, bySuccess, 2)
	require.Equal(t, "quiet", bySuccess[0].ModelName)
	require.Equal(t, "busy", bySuccess[1].ModelName)
	byRequests := rankSalesPerformance(rows, allowed, "requests")
	require.Len(t, byRequests, 3)
	require.Equal(t, "busy", byRequests[0].ModelName)
}

func TestSalesTrendLeavesUnsampledIntervalsWithoutRates(t *testing.T) {
	rows := []model.PerfMetricSummary{
		{BucketTs: 100, RequestCount: 10, SuccessCount: 10},
		{BucketTs: 120, RequestCount: 30, SuccessCount: 15},
		{BucketTs: 299, RequestCount: 10, SuccessCount: 10},
	}
	series := salesRelayTrend("text", rows, 100, 300, 100)
	require.Len(t, series, 2)
	require.Equal(t, 62.5, *series[0].SuccessRate)
	require.EqualValues(t, 40, series[0].Requests)
	require.EqualValues(t, 200, series[1].TS)
	gap := salesRelayTrend("text", rows[:2], 100, 300, 100)
	require.Nil(t, gap[1].SuccessRate)
	require.Nil(t, gap[1].LatencyMs)
}

func TestSalesPerformanceOnlyUsesPublicGroupSelection(t *testing.T) {
	groups := []model.SalesModelGroup{{Name: "default"}, {Name: "seedance"}}
	all, ok := salesPerformanceGroups(groups, "")
	require.True(t, ok)
	require.Equal(t, []string{"default", "seedance"}, all)
	selected, ok := salesPerformanceGroups(groups, "seedance")
	require.True(t, ok)
	require.Equal(t, []string{"seedance"}, selected)
	for _, name := range []string{"internal", "auto", "SEEDANCE"} {
		selected, ok = salesPerformanceGroups(groups, name)
		require.False(t, ok)
		require.Empty(t, selected)
	}
}

func TestSalesPerformanceChartCapsPageSize(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, path := range []string{"/performance?page_size=21", "/performance?page_size=101"} {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodGet, path, nil)
		GetSalesModelPerformance(ctx)
		require.Equal(t, http.StatusBadRequest, recorder.Code)
	}
}
