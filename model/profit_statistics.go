package model

import (
	"errors"
	"math"
	"sort"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const (
	ProfitCostStatusConfigured   = "configured"
	ProfitCostStatusUnconfigured = "unconfigured"
	ProfitCostStatusEstimated    = "estimated"
)

type ProfitStatisticsQuery struct {
	ReadState      *LogReadState
	LogType        int
	StartTimestamp int64
	EndTimestamp   int64
	Username       string
	ModelName      string
	ChannelId      int
	Group          string
	// ExportAll disables result pagination for the authenticated export path.
	// Summary aggregation and all filters remain unchanged.
	ExportAll bool
}

type ProfitStatisticsSummary struct {
	RequestCount       int     `json:"request_count"`
	PromptTokens       int     `json:"prompt_tokens"`
	CompletionTokens   int     `json:"completion_tokens"`
	TotalTokens        int     `json:"total_tokens"`
	CustomerAmount     float64 `json:"customer_amount"`
	OriginalAmount     float64 `json:"original_amount"`
	UpstreamCost       float64 `json:"upstream_cost"`
	Profit             float64 `json:"profit"`
	ProfitRate         float64 `json:"profit_rate"`
	UnconfiguredRows   int     `json:"unconfigured_rows"`
	UnconfiguredAmount float64 `json:"unconfigured_amount"`
	EstimatedRows      int     `json:"estimated_rows"`
}

type ProfitStatisticsRow struct {
	Date              string   `json:"date"`
	Username          string   `json:"username"`
	Group             string   `json:"group"`
	ChannelId         int      `json:"channel_id"`
	ChannelName       string   `json:"channel_name"`
	ModelName         string   `json:"model_name"`
	RequestCount      int      `json:"request_count"`
	PromptTokens      int      `json:"prompt_tokens"`
	CompletionTokens  int      `json:"completion_tokens"`
	TotalTokens       int      `json:"total_tokens"`
	CustomerRatio     float64  `json:"customer_ratio"`
	UpstreamRatio     *float64 `json:"upstream_ratio"`
	CustomerAmount    float64  `json:"customer_amount"`
	OriginalAmount    float64  `json:"original_amount"`
	UpstreamCost      *float64 `json:"upstream_cost"`
	Profit            *float64 `json:"profit"`
	ProfitRate        *float64 `json:"profit_rate"`
	CostStatus        string   `json:"cost_status"`
	MissingRatioCount int      `json:"missing_ratio_count"`
}

type profitStatisticsKey struct {
	Date          string
	Username      string
	Group         string
	ChannelId     int
	ModelName     string
	CustomerRatio float64
}

type profitStatisticsAccumulator struct {
	row *ProfitStatisticsRow
	// Keep wallet units integral until the row is complete. Only logs without
	// an original price snapshot need to be divided by the recorded rate.
	chargedQuota   int64
	originalQuota  int64
	quotaToConvert int64
}

// Both rates may legitimately be zero. Pointers distinguish those records from
// historical logs without pricing metadata. Ignore unrelated provider fields.
type profitLogOther struct {
	GroupRatio   *float64 `json:"group_ratio"`
	AgentBilling *struct {
		CostRatio     *float64 `json:"cost_ratio"`
		CostQuota     int      `json:"cost_quota"`
		OriginalQuota *int     `json:"original_quota"`
		Pending       bool     `json:"pending"`
	} `json:"agent_billing"`
}

func GetProfitStatistics(query ProfitStatisticsQuery, startIdx int, pageSize int) ([]*ProfitStatisticsRow, int, ProfitStatisticsSummary, error) {
	if query.ReadState == nil {
		query.ReadState = NewLogReadState(nil)
	}
	rowsByKey := make(map[profitStatisticsKey]*profitStatisticsAccumulator)
	summary := ProfitStatisticsSummary{}
	if err := validateLogTextPatterns(query.Username, query.ModelName); err != nil {
		return nil, 0, summary, err
	}

	channelIds, err := profitLogChannelIDs(query)
	if err != nil {
		common.SysError("failed to query profit statistics channel ids: " + err.Error())
		return nil, 0, summary, errors.New("查询渠道利润统计失败")
	}

	ratiosByChannel, err := getEnabledChannelProfitRatios(channelIds)
	if err != nil {
		return nil, 0, summary, err
	}
	channelNames, err := getChannelNameMap(channelIds)
	if err != nil {
		return nil, 0, summary, err
	}

	if err := forEachProfitLog(query, func(log Log) error {
		addProfitStatisticsLog(rowsByKey, channelNames, log)
		return nil
	}); err != nil {
		common.SysError("failed to aggregate profit statistics logs: " + err.Error())
		return nil, 0, summary, errors.New("查询渠道利润统计失败")
	}

	rows := make([]*ProfitStatisticsRow, 0, len(rowsByKey))
	var billedQuota, unconfiguredQuota int64
	for _, acc := range rowsByKey {
		row := acc.row
		// The rate is already part of the grouping key. Inferring it from totals
		// introduces rounding noise and loses the rate on fully refunded rows.
		row.CustomerAmount = float64(acc.chargedQuota) / common.QuotaPerUnit
		original := float64(acc.quotaToConvert)
		if row.CustomerRatio > 0 {
			original /= row.CustomerRatio
		}
		row.OriginalAmount = (float64(acc.originalQuota) + original) / common.QuotaPerUnit
		if ratio, ok := matchChannelProfitRatio(ratiosByChannel[row.ChannelId], row.ModelName, row.Group); ok {
			row.UpstreamRatio = &ratio.UpstreamRatio
			upstreamCost := row.OriginalAmount * ratio.UpstreamRatio
			// Equal rates cancel exactly for charges without an original snapshot.
			// Do not turn a break-even row into a tiny negative (red) profit.
			if row.CustomerRatio > 0 && row.CustomerRatio == ratio.UpstreamRatio {
				upstreamCost = (float64(acc.quotaToConvert) + float64(acc.originalQuota)*ratio.UpstreamRatio) / common.QuotaPerUnit
			}
			profit := row.CustomerAmount - upstreamCost
			row.UpstreamCost = &upstreamCost
			row.Profit = &profit
			if row.CustomerAmount != 0 {
				profitRate := profit / row.CustomerAmount
				row.ProfitRate = &profitRate
			}
			row.CostStatus = ProfitCostStatusConfigured
			if row.MissingRatioCount > 0 {
				row.CostStatus = ProfitCostStatusEstimated
			}
			summary.UpstreamCost += upstreamCost
			summary.Profit += profit
		} else {
			summary.UnconfiguredRows++
			unconfiguredQuota += acc.chargedQuota
		}
		if row.MissingRatioCount > 0 {
			summary.EstimatedRows++
		}
		summary.RequestCount += row.RequestCount
		summary.PromptTokens += row.PromptTokens
		summary.CompletionTokens += row.CompletionTokens
		summary.TotalTokens += row.TotalTokens
		billedQuota += acc.chargedQuota
		summary.OriginalAmount += row.OriginalAmount
		rows = append(rows, row)
	}
	summary.CustomerAmount = float64(billedQuota) / common.QuotaPerUnit
	summary.UnconfiguredAmount = float64(unconfiguredQuota) / common.QuotaPerUnit
	configuredCustomerAmount := float64(billedQuota-unconfiguredQuota) / common.QuotaPerUnit
	if configuredCustomerAmount != 0 {
		summary.ProfitRate = summary.Profit / configuredCustomerAmount
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Date != rows[j].Date {
			return rows[i].Date > rows[j].Date
		}
		if rows[i].Profit != nil && rows[j].Profit != nil && *rows[i].Profit != *rows[j].Profit {
			return *rows[i].Profit > *rows[j].Profit
		}
		if rows[i].CustomerAmount != rows[j].CustomerAmount {
			return rows[i].CustomerAmount > rows[j].CustomerAmount
		}
		if rows[i].ChannelId != rows[j].ChannelId {
			return rows[i].ChannelId < rows[j].ChannelId
		}
		if rows[i].ModelName != rows[j].ModelName {
			return rows[i].ModelName < rows[j].ModelName
		}
		if rows[i].Username != rows[j].Username {
			return rows[i].Username < rows[j].Username
		}
		if rows[i].Group != rows[j].Group {
			return rows[i].Group < rows[j].Group
		}
		return rows[i].CustomerRatio < rows[j].CustomerRatio
	})

	total := len(rows)
	if query.ExportAll {
		return rows, total, summary, nil
	}
	if startIdx >= total {
		return []*ProfitStatisticsRow{}, total, summary, nil
	}
	endIdx := startIdx + pageSize
	if endIdx > total {
		endIdx = total
	}
	return rows[startIdx:endIdx], total, summary, nil
}

func addProfitStatisticsLog(rowsByKey map[profitStatisticsKey]*profitStatisticsAccumulator, channelNames map[int]string, log Log) {
	date := time.Unix(log.CreatedAt, 0).Local().Format("20060102")
	username := log.Username
	var other profitLogOther
	if log.Other != "" && common.UnmarshalJsonStr(log.Other, &other) != nil {
		other = profitLogOther{}
	}
	charged := int64(log.Quota)
	if log.Type == LogTypeRefund {
		charged = -charged
	}
	rate := other.GroupRatio
	var original *int
	if agent := other.AgentBilling; agent != nil {
		if agent.Pending {
			return
		}
		// Final task snapshots contain the full contract amounts even when the
		// customer's last wallet movement was a refund of the unused hold.
		charged = int64(agent.CostQuota)
		rate = agent.CostRatio
		original = agent.OriginalQuota
	}
	missingRatio := rate == nil || *rate < 0 || math.IsNaN(*rate) || math.IsInf(*rate, 0)
	customerRatio := 1.0
	if !missingRatio {
		customerRatio = *rate
	}
	key := profitStatisticsKey{
		Date:          date,
		Username:      username,
		Group:         log.Group,
		ChannelId:     log.ChannelId,
		ModelName:     log.ModelName,
		CustomerRatio: customerRatio,
	}
	acc := rowsByKey[key]
	if acc == nil {
		acc = &profitStatisticsAccumulator{
			row: &ProfitStatisticsRow{
				Date:          date,
				Username:      username,
				Group:         log.Group,
				ChannelId:     log.ChannelId,
				ChannelName:   channelNames[log.ChannelId],
				ModelName:     log.ModelName,
				CustomerRatio: customerRatio,
				CostStatus:    ProfitCostStatusUnconfigured,
			},
		}
		rowsByKey[key] = acc
	}
	if missingRatio {
		acc.row.MissingRatioCount++
	}

	acc.row.RequestCount++
	acc.row.PromptTokens += log.PromptTokens
	acc.row.CompletionTokens += log.CompletionTokens
	acc.row.TotalTokens += log.PromptTokens + log.CompletionTokens
	acc.chargedQuota += charged
	if original != nil {
		acc.originalQuota += int64(*original)
	} else {
		acc.quotaToConvert += charged
	}
}

func ProfitStatisticsHasConfiguredCost(row *ProfitStatisticsRow) bool {
	return row != nil && row.UpstreamCost != nil && row.Profit != nil
}
