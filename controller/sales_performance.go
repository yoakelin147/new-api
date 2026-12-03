package controller

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/perf_metrics_setting"
	"github.com/gin-gonic/gin"
)

type salesModelPerformance struct {
	ModelName   string   `json:"model_name"`
	Requests    int64    `json:"requests"`
	Samples     int64    `json:"samples"`
	RPM         float64  `json:"rpm"`
	TPS         *float64 `json:"tps"`
	SuccessRate *float64 `json:"success_rate"`
	LatencyMs   *float64 `json:"latency_ms"`
	TTFTMs      *float64 `json:"ttft_ms"`
}

type salesTrendPoint struct {
	TS int64 `json:"ts"`
	salesModelPerformance
}

func salesPerformanceScope(c *gin.Context) (model.SalesPerformanceScope, string, bool, bool) {
	hours, ok := parseBoundedQueryInt(c, "hours", 24, 1, 24)
	if !ok {
		return model.SalesPerformanceScope{}, "", false, false
	}
	kind := c.DefaultQuery("kind", "relay")
	if kind != "relay" && kind != "tasks" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Invalid performance type"})
		return model.SalesPerformanceScope{}, "", false, false
	}
	now := time.Now()
	end := now.Unix()
	if kind == "relay" {
		end = salesRelayWindowEnd(now, perf_metrics_setting.GetBucketSeconds(), perf_metrics_setting.GetFlushIntervalMinutes())
	}
	return model.SalesPerformanceScope{Start: end - int64(hours)*3600, End: end}, kind,
		kind == "tasks" || perf_metrics_setting.GetSetting().Enabled, true
}

func salesPerformanceGroups(groups []model.SalesModelGroup, selected string) ([]string, bool) {
	names := make([]string, 0, len(groups))
	for _, group := range groups {
		if selected == "" || group.Name == selected {
			names = append(names, group.Name)
		}
	}
	return names, selected == "" || len(names) != 0
}

func GetSalesModelPerformance(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	scope, kind, available, ok := salesPerformanceScope(c)
	if !ok {
		return
	}
	page, ok := salesPageQuery(c, 8, 20)
	if !ok {
		return
	}
	metric := c.DefaultQuery("metric", "requests")
	switch metric {
	case "requests", "rpm", "success_rate", "latency_ms":
	case "tps", "ttft_ms":
		if kind == "relay" {
			break
		}
		fallthrough
	default:
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Invalid performance metric"})
		return
	}
	items, groups := model.GetSalesCatalogIndex()
	scope.Keyword = salesKeyword(c)
	selected := c.Query("group")
	scope.Groups, ok = salesPerformanceGroups(groups, selected)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "Group not found"})
		return
	}
	matched := salesMatchingModels(items, scope.Keyword, selected)
	visible := make(map[string]bool, len(matched))
	for _, item := range matched {
		visible[item.ModelName] = true
	}
	rows := []salesModelPerformance{}
	if available && len(visible) != 0 {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
		defer cancel()
		if kind == "relay" {
			stats, err := model.GetSalesRelaySummary(ctx, scope)
			if err != nil {
				salesModelQueryError(c, err)
				return
			}
			for _, stat := range stats {
				rows = append(rows, salesRelayPerformance(stat, scope.Start, scope.End))
			}
		} else {
			stats, err := model.GetSalesTaskSummary(ctx, scope)
			if err != nil {
				salesModelQueryError(c, err)
				return
			}
			for _, stat := range stats {
				rows = append(rows, salesTaskPerformance(stat, scope.Start, scope.End))
			}
		}
	}
	rows = rankSalesPerformance(rows, visible, metric)
	var maximum float64
	if len(rows) > 0 {
		maximum, _ = salesMetricValue(rows[0], metric)
	}
	page.Items = salesPageItems(page, rows)
	common.ApiSuccess(c, gin.H{"page": page, "start": scope.Start, "end": scope.End, "available": available, "maximum": maximum, "group_count": len(groups), "model_count": len(items)})
}

func rankSalesPerformance(rows []salesModelPerformance, visible map[string]bool, metric string) []salesModelPerformance {
	rows = slices.DeleteFunc(rows, func(row salesModelPerformance) bool {
		_, present := salesMetricValue(row, metric)
		return !present || !visible[row.ModelName]
	})
	slices.SortFunc(rows, func(a, b salesModelPerformance) int {
		av, _ := salesMetricValue(a, metric)
		bv, _ := salesMetricValue(b, metric)
		if order := cmp.Compare(bv, av); order != 0 {
			return order
		}
		if order := cmp.Compare(b.Requests, a.Requests); order != 0 {
			return order
		}
		return cmp.Compare(a.ModelName, b.ModelName)
	})
	return rows
}

func salesMetricValue(row salesModelPerformance, metric string) (float64, bool) {
	var value *float64
	switch metric {
	case "requests":
		return float64(row.Requests), true
	case "rpm":
		return row.RPM, true
	case "success_rate":
		value = row.SuccessRate
	case "latency_ms":
		value = row.LatencyMs
	case "tps":
		value = row.TPS
	case "ttft_ms":
		value = row.TTFTMs
	}
	if value == nil {
		return 0, false
	}
	return *value, true
}

func GetSalesModelPerformanceDetail(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	scope, kind, available, ok := salesPerformanceScope(c)
	if !ok {
		return
	}
	scope.Model = c.Query("model")
	if scope.Model == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Model is required"})
		return
	}
	items, catalogGroups := model.GetSalesCatalogIndex()
	selected := c.Query("group")
	scope.Groups, ok = salesPerformanceGroups(catalogGroups, selected)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "Group not found"})
		return
	}
	if !slices.ContainsFunc(items, func(item model.SalesCatalogItem) bool {
		return item.ModelName == scope.Model && (selected == "" || slices.Contains(item.EnableGroups, selected))
	}) {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "Model not found"})
		return
	}
	// At most 48 points; synchronous intervals never split an existing metrics bucket.
	step := int64(300)
	if scope.End-scope.Start > 6*3600 {
		step = 1800
	} else if scope.End-scope.Start > 3600 {
		step = 900
	}
	series := []salesTrendPoint{}
	if available {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
		defer cancel()
		if kind == "relay" {
			scope.BucketSeconds = perf_metrics_setting.GetBucketSeconds()
			step = max(step, scope.BucketSeconds)
			rows, err := model.GetSalesRelaySummary(ctx, scope)
			if err != nil {
				salesModelQueryError(c, err)
				return
			}
			if len(rows) > 0 {
				series = salesRelayTrend(scope.Model, rows, scope.Start, scope.End, step)
			}
		} else {
			scope.BucketSeconds = step
			rows, err := model.GetSalesTaskSummary(ctx, scope)
			if err != nil {
				salesModelQueryError(c, err)
				return
			}
			if len(rows) > 0 {
				buckets := make(map[int64]model.SalesTaskSummary, len(rows))
				for _, row := range rows {
					buckets[row.BucketTs] = row
				}
				for ts := scope.Start; ts < scope.End; ts += step {
					row := buckets[ts]
					row.ModelName = scope.Model
					series = append(series, salesTrendPoint{TS: ts, salesModelPerformance: salesTaskPerformance(row, ts, min(ts+step, scope.End))})
				}
			}
		}
	}
	common.ApiSuccess(c, gin.H{"start": scope.Start, "end": scope.End, "available": available, "series": series})
}

func salesRelayTrend(name string, rows []model.PerfMetricSummary, start, end, step int64) []salesTrendPoint {
	buckets := make(map[int64]model.PerfMetricSummary)
	for _, row := range rows {
		ts := start + (row.BucketTs-start)/step*step
		current := buckets[ts]
		current.RequestCount += row.RequestCount
		current.SuccessCount += row.SuccessCount
		current.TotalLatencyMs += row.TotalLatencyMs
		current.TtftSumMs += row.TtftSumMs
		current.TtftCount += row.TtftCount
		current.OutputTokens += row.OutputTokens
		current.GenerationMs += row.GenerationMs
		buckets[ts] = current
	}
	series := make([]salesTrendPoint, 0, (end-start)/step+1)
	for ts := start; ts < end; ts += step {
		row := buckets[ts]
		row.ModelName = name
		series = append(series, salesTrendPoint{TS: ts, salesModelPerformance: salesRelayPerformance(row, ts, min(ts+step, end))})
	}
	return series
}

func salesModelQueryError(c *gin.Context, err error) {
	if c.Request.Context().Err() != nil {
		return
	}
	common.SysError("sales model overview query failed: " + err.Error())
	c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "Unable to load model overview"})
}

func salesRelayWindowEnd(now time.Time, bucketSeconds int64, flushMinutes int) int64 {
	// Use the shared DB so all instances contribute. Exclude buckets still in the flush grace period.
	safe := now.Add(-time.Duration(flushMinutes) * time.Minute).Unix()
	return safe - safe%bucketSeconds
}

func salesRelayPerformance(row model.PerfMetricSummary, start, end int64) salesModelPerformance {
	return salesModelPerformance{
		ModelName: row.ModelName, Requests: row.RequestCount, Samples: row.RequestCount,
		RPM:         float64(row.RequestCount) * 60 / float64(end-start),
		SuccessRate: salesMetricMean(float64(row.SuccessCount)*100, row.RequestCount),
		LatencyMs:   salesMetricMean(float64(row.TotalLatencyMs), row.RequestCount),
		TPS:         salesMetricMean(float64(row.OutputTokens)*1000, row.GenerationMs),
		TTFTMs:      salesMetricMean(float64(row.TtftSumMs), row.TtftCount),
	}
}

func salesTaskPerformance(row model.SalesTaskSummary, start, end int64) salesModelPerformance {
	return salesModelPerformance{
		ModelName: row.ModelName, Requests: row.Accepted, Samples: row.Finished,
		RPM:         float64(row.Accepted) * 60 / float64(end-start),
		SuccessRate: salesMetricMean(float64(row.Succeeded)*100, row.Finished),
		LatencyMs:   salesMetricMean(float64(row.TotalDuration)*1000, row.DurationSamples),
	}
}

func salesMetricMean(sum float64, samples int64) *float64 {
	if samples == 0 {
		return nil
	}
	return new(sum / float64(samples))
}
