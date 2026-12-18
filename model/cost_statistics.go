package model

import (
	"encoding/base64"
	"errors"
	"math"
	"sort"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/types"
)

type CostStatisticsQuery struct {
	ReadState *LogReadState
	UserId    int
	// UserIds scopes a non-admin query to an explicit set of users. Nil keeps
	// the legacy single-user behavior; an empty non-nil slice matches no logs.
	UserIds             []int
	IsAdmin             bool
	AgentReconciliation bool
	HideTokenAudit      bool
	AgentID             int
	LogType             int
	StartTimestamp      int64
	EndTimestamp        int64
	Username            string
	TokenName           string
	ModelName           string
	ChannelId           int
	Group               string
	Granularity         string
	// ExportAll disables result pagination for the authenticated export path.
	// Summary aggregation is unchanged; only the returned rows are unpaged.
	ExportAll     bool
	FilterOptions *CostFilterOptions
}

type CostStatisticsSummary struct {
	OriginalQuota     float64 `json:"original_quota"`
	OriginalEstimated bool    `json:"original_estimated,omitempty"`
	AgentOwnQuota     *int    `json:"agent_own_quota,omitempty"`
	AgentCostQuota    *int    `json:"agent_cost_quota,omitempty"`
	Quota             int     `json:"quota"`
	RequestCount      int     `json:"request_count"`
	PromptTokens      int     `json:"prompt_tokens"`
	CompletionTokens  int     `json:"completion_tokens"`
	TotalTokens       int     `json:"total_tokens"`
}

type CostStatisticsRow struct {
	OriginalQuota        float64  `json:"original_quota"`
	OriginalEstimated    bool     `json:"original_estimated,omitempty"`
	AgentID              int      `json:"agent_id,omitempty"`
	AgentCostRatio       *float64 `json:"agent_cost_ratio,omitempty"`
	AgentCostQuota       *int     `json:"agent_cost_quota,omitempty"`
	AgentOwn             bool     `json:"agent_own,omitempty"`
	AgentPending         bool     `json:"agent_pending,omitempty"`
	Date                 string   `json:"date"`
	Type                 int      `json:"type"`
	TokenId              int      `json:"token_id"`
	TokenName            string   `json:"token_name"`
	TokenKeyMasked       string   `json:"token_key_masked"`
	ModelName            string   `json:"model_name"`
	Group                string   `json:"group"`
	Username             string   `json:"username"`
	ChannelId            int      `json:"channel_id"`
	ChannelName          string   `json:"channel_name"`
	PromptTokens         int      `json:"prompt_tokens"`
	InputTokens          int      `json:"input_tokens"`
	CompletionTokens     int      `json:"completion_tokens"`
	TotalTokens          int      `json:"total_tokens"`
	RequestCount         int      `json:"request_count"`
	Quota                int      `json:"quota"`
	GroupRatio           float64  `json:"group_ratio"`
	ModelRatio           float64  `json:"model_ratio"`
	CompletionRatio      float64  `json:"completion_ratio"`
	CacheTokens          int      `json:"cache_tokens"`
	CacheRatio           float64  `json:"cache_ratio"`
	CacheWrite5m         int      `json:"cache_write_5m_tokens"`
	CacheWrite5mRate     float64  `json:"cache_write_5m_ratio"`
	CacheWrite1h         int      `json:"cache_write_1h_tokens"`
	CacheWrite1hRate     float64  `json:"cache_write_1h_ratio"`
	InputUnitPrice       float64  `json:"input_unit_price"`
	OutputUnitPrice      float64  `json:"output_unit_price"`
	CacheReadPrice       float64  `json:"cache_read_unit_price"`
	CacheWritePrice      float64  `json:"cache_write_unit_price"`
	CacheWrite1hPrice    float64  `json:"cache_write_1h_unit_price"`
	ModelPrice           float64  `json:"model_price"`
	BillingMode          string   `json:"billing_mode"`
	MatchedTier          string   `json:"matched_tier"`
	UseTimeSeconds       int      `json:"use_time_seconds"`
	BillingPhase         string   `json:"billing_phase"`
	VideoResolution      string   `json:"video_resolution"`
	VideoHasReference    *bool    `json:"video_has_reference"`
	VideoEstimatedTokens int      `json:"video_estimated_tokens"`
	VideoTokens          int      `json:"video_tokens"`
	VideoSettlementCount int      `json:"video_settlement_count"`
}

type costStatisticsKey struct {
	AgentID           int
	AgentCostRatio    float64
	AgentOwn          bool
	AgentPending      bool
	Date              string
	Type              int
	TokenId           int
	TokenName         string
	TokenKeyMasked    string
	ModelName         string
	Group             string
	Username          string
	ChannelId         int
	ChannelName       string
	Pricing           costStatisticsPricing
	BillingPhase      string
	IsVideo           bool
	VideoResolution   string
	VideoHasReference bool
}

type costStatisticsPricing struct {
	GroupRatio          float64
	ModelRatio          float64
	CompletionRatio     float64
	CacheRatio          float64
	CacheWriteRate      float64
	CacheWrite1hRate    float64
	ModelPrice          float64
	BillingMode         string
	MatchedTier         string
	DynamicExprIdentity string
	InputUnitPrice      float64
	OutputUnitPrice     float64
	CacheReadPrice      float64
	CacheWritePrice     float64
	CacheWrite1hPrice   float64
}

type costStatisticsLogOther struct {
	AgentBilling          *types.AgentLogBilling      `json:"agent_billing"`
	AgentTaskSettlement   bool                        `json:"agent_task_settlement"`
	BillingPhase          string                      `json:"billing_phase"`
	VideoTokenBilling     *costStatisticsVideoBilling `json:"video_token_billing"`
	TokenAudit            *costStatisticsTokenAudit   `json:"token_audit"`
	ModelRatio            float64                     `json:"model_ratio"`
	GroupRatio            float64                     `json:"group_ratio"`
	CompletionRatio       float64                     `json:"completion_ratio"`
	CacheTokens           int                         `json:"cache_tokens"`
	CacheRatio            float64                     `json:"cache_ratio"`
	CacheCreationTokens   int                         `json:"cache_creation_tokens"`
	CacheCreationRatio    float64                     `json:"cache_creation_ratio"`
	CacheCreationTokens5m int                         `json:"cache_creation_tokens_5m"`
	CacheCreationRatio5m  float64                     `json:"cache_creation_ratio_5m"`
	CacheCreationTokens1h int                         `json:"cache_creation_tokens_1h"`
	CacheCreationRatio1h  float64                     `json:"cache_creation_ratio_1h"`
	ModelPrice            float64                     `json:"model_price"`
	BillingMode           string                      `json:"billing_mode"`
	MatchedTier           string                      `json:"matched_tier"`
	ExprB64               string                      `json:"expr_b64"`
	UnitPricesResolved    bool                        `json:"unit_prices_resolved"`
	InputUnitPrice        float64                     `json:"input_unit_price"`
	OutputUnitPrice       float64                     `json:"output_unit_price"`
	CacheReadUnitPrice    float64                     `json:"cache_read_unit_price"`
	CacheWriteUnitPrice   float64                     `json:"cache_write_unit_price"`
	CacheWrite1hUnitPrice float64                     `json:"cache_write_1h_unit_price"`
	UsageSemantic         string                      `json:"usage_semantic"`
	Claude                bool                        `json:"claude"`
}

// Read log billing fields only: task snapshots use different types for video durations.
type costStatisticsVideoBilling struct {
	Resolution      string  `json:"resolution"`
	HasVideo        bool    `json:"has_video"`
	EstimatedTokens int     `json:"estimated_tokens"`
	Tokens          int     `json:"tokens"`
	UnitPrice       float64 `json:"unit_price"`
	Settled         bool    `json:"settled"`
}

type costStatisticsTokenAudit struct {
	MaskedKey string `json:"masked_key"`
}

func GetCostStatistics(query CostStatisticsQuery, startIdx int, pageSize int) ([]*CostStatisticsRow, int, CostStatisticsSummary, error) {
	granularity, err := NormalizeCostStatisticsGranularity(query.Granularity)
	if err != nil {
		return nil, 0, CostStatisticsSummary{}, err
	}
	if query.ReadState == nil {
		query.ReadState = NewLogReadState(nil)
	}
	rowsByKey := make(map[costStatisticsKey]*CostStatisticsRow)
	channelIds := make(map[int]struct{})
	summary := CostStatisticsSummary{}
	if query.UserIds != nil && len(query.UserIds) == 0 {
		return []*CostStatisticsRow{}, 0, summary, nil
	}
	if query.IsAdmin {
		if err := validateLogTextPatterns(query.Username); err != nil {
			return nil, 0, summary, err
		}
	}
	if err := validateLogTextPatterns(query.ModelName); err != nil {
		return nil, 0, summary, err
	}

	err = forEachCostLog(query, func(log Log) error {
		date := time.Unix(log.CreatedAt, 0).Local().Format("20060102")
		if granularity == "month" {
			date = date[:6]
		}
		other := parseCostStatisticsLogOther(log.Other)
		pricing := resolveCostStatisticsPricing(other)
		agent := other.AgentBilling
		if query.AgentID > 0 && (log.UserId != query.AgentID && (agent == nil || agent.AgentID != query.AgentID)) {
			return nil
		}
		// Contract reports group completed customer tasks by settlement date. The customer bill still shows actual wallet movements.
		contract := query.AgentID > 0 && agent != nil
		if contract && agent.Pending && agent.OriginalQuota != nil {
			return nil
		}
		quota := costStatisticsSignedQuota(log)
		logType := log.Type
		if contract && other.AgentTaskSettlement && agent.ReservedOriginal != nil && other.BillingPhase != "refund" {
			logType = LogTypeConsume
		}
		if query.LogType != LogTypeUnknown && query.LogType != logType {
			return nil
		}
		original := float64(quota)
		if pricing.GroupRatio > 0 {
			original /= pricing.GroupRatio
		}
		estimated := true
		request := !other.AgentTaskSettlement && (other.VideoTokenBilling == nil || other.BillingPhase == "precharge")
		if agent != nil && agent.OriginalQuota != nil {
			estimated = agent.OriginalEstimated
			original = float64(*agent.OriginalQuota)
			if other.AgentTaskSettlement {
				if contract && agent.ReservedOriginal != nil {
					quota = agent.CustomerQuota
					request = true
				} else if agent.ReservedOriginal != nil {
					original -= float64(*agent.ReservedOriginal)
				} else {
					// Historical precharge lacks a snapshot; match its displayed estimate.
					reserved := agent.CustomerQuota - quota
					if agent.CustomerRatio > 0 {
						original -= float64(reserved) / agent.CustomerRatio
					}
					estimated = estimated || reserved != 0
				}
			}
		}
		if math.IsInf(original, 0) || math.IsNaN(original) {
			original = float64(quota)
			estimated = true
		}
		channelId := 0
		if query.IsAdmin {
			channelId = log.ChannelId
		}
		maskedToken := tokenAuditMaskedKey(other)
		if query.HideTokenAudit {
			maskedToken = ""
		}
		key := costStatisticsKey{
			Date:           date,
			Type:           logType,
			TokenId:        log.TokenId,
			TokenName:      log.TokenName,
			TokenKeyMasked: maskedToken,
			ModelName:      log.ModelName,
			Group:          log.Group,
			Username:       log.Username,
			ChannelId:      channelId,
			Pricing:        pricing,
		}
		if query.AgentID > 0 && log.UserId == query.AgentID {
			key.AgentOwn = true
		}
		if (query.IsAdmin || query.AgentReconciliation) && agent != nil {
			key.AgentID = agent.AgentID
			key.AgentCostRatio = agent.CostRatio
			key.AgentPending = agent.Pending
		}
		if video := other.VideoTokenBilling; video != nil {
			key.BillingPhase = other.BillingPhase
			key.IsVideo = true
			key.VideoResolution = video.Resolution
			key.VideoHasReference = video.HasVideo
		}
		row := rowsByKey[key]
		if row == nil {
			row = &CostStatisticsRow{
				Date:              date,
				Type:              logType,
				TokenId:           log.TokenId,
				TokenName:         log.TokenName,
				TokenKeyMasked:    maskedToken,
				ModelName:         log.ModelName,
				Group:             log.Group,
				Username:          log.Username,
				ChannelId:         channelId,
				GroupRatio:        pricing.GroupRatio,
				ModelRatio:        pricing.ModelRatio,
				CompletionRatio:   pricing.CompletionRatio,
				CacheRatio:        pricing.CacheRatio,
				CacheWrite5mRate:  pricing.CacheWriteRate,
				CacheWrite1hRate:  pricing.CacheWrite1hRate,
				InputUnitPrice:    pricing.InputUnitPrice,
				OutputUnitPrice:   pricing.OutputUnitPrice,
				CacheReadPrice:    pricing.CacheReadPrice,
				CacheWritePrice:   pricing.CacheWritePrice,
				CacheWrite1hPrice: pricing.CacheWrite1hPrice,
				ModelPrice:        pricing.ModelPrice,
				BillingMode:       pricing.BillingMode,
				MatchedTier:       pricing.MatchedTier,
			}
			rowsByKey[key] = row
			row.AgentOwn = key.AgentOwn
			if key.AgentID > 0 {
				row.AgentID = key.AgentID
				row.AgentCostRatio = common.GetPointer(key.AgentCostRatio)
				row.AgentPending = key.AgentPending
			}
			if key.IsVideo {
				row.BillingPhase = key.BillingPhase
				row.VideoResolution = key.VideoResolution
				row.VideoHasReference = common.GetPointer(key.VideoHasReference)
			}
		}
		row.OriginalQuota += original
		row.OriginalEstimated = row.OriginalEstimated || estimated
		summary.OriginalQuota += original
		summary.OriginalEstimated = summary.OriginalEstimated || estimated
		if key.AgentOwn {
			if summary.AgentOwnQuota == nil {
				summary.AgentOwnQuota = common.GetPointer(0)
			}
			*summary.AgentOwnQuota += quota
		}
		if (query.IsAdmin || query.AgentReconciliation) && agent != nil && !agent.Pending {
			if row.AgentCostQuota == nil {
				row.AgentCostQuota = common.GetPointer(0)
			}
			if summary.AgentCostQuota == nil {
				summary.AgentCostQuota = common.GetPointer(0)
			}
			*row.AgentCostQuota += agent.CostQuota
			*summary.AgentCostQuota += agent.CostQuota
		}
		row.PromptTokens += log.PromptTokens
		row.InputTokens += costStatisticsInputTokens(log.PromptTokens, other)
		row.CompletionTokens += log.CompletionTokens
		row.TotalTokens += log.PromptTokens + log.CompletionTokens
		if video := other.VideoTokenBilling; video != nil {
			// Each task contributes its estimate at submission and actual usage at settlement once.
			if other.BillingPhase == "precharge" {
				row.VideoEstimatedTokens += video.EstimatedTokens
			}
			if other.BillingPhase == "settlement" && video.Settled {
				row.VideoTokens += video.Tokens
				row.VideoSettlementCount++
			}
		}
		if request {
			row.RequestCount++
		}
		row.Quota += quota
		row.UseTimeSeconds += log.UseTime
		row.CacheTokens += other.CacheTokens
		row.CacheWrite5m += costStatisticsCacheWrite5mTokens(other)
		row.CacheWrite1h += other.CacheCreationTokens1h
		summary.PromptTokens += log.PromptTokens
		summary.CompletionTokens += log.CompletionTokens
		summary.TotalTokens += log.PromptTokens + log.CompletionTokens
		if request {
			summary.RequestCount++
		}
		summary.Quota += quota
		if query.IsAdmin && log.ChannelId != 0 {
			channelIds[log.ChannelId] = struct{}{}
		}
		return nil
	})
	if err != nil {
		common.SysError("failed to query cost statistics: " + err.Error())
		return nil, 0, summary, errors.New("查询费用统计失败")
	}

	channelNames := map[int]string{}
	if query.IsAdmin {
		var err error
		channelNames, err = getChannelNameMap(channelIds)
		if err != nil {
			return nil, 0, summary, err
		}
	}

	rows := make([]*CostStatisticsRow, 0, len(rowsByKey))
	for _, row := range rowsByKey {
		if query.IsAdmin {
			row.ChannelName = channelNames[row.ChannelId]
		}
		if count := row.RequestCount + row.VideoSettlementCount; count > 0 {
			row.UseTimeSeconds = row.UseTimeSeconds / count
		}
		rows = append(rows, row)
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Date != rows[j].Date {
			return rows[i].Date > rows[j].Date
		}
		if rows[i].Quota != rows[j].Quota {
			return rows[i].Quota > rows[j].Quota
		}
		if rows[i].TokenName != rows[j].TokenName {
			return rows[i].TokenName < rows[j].TokenName
		}
		if rows[i].ModelName != rows[j].ModelName {
			return rows[i].ModelName < rows[j].ModelName
		}
		left, right := rows[i], rows[j]
		if left.ChannelId != right.ChannelId {
			return left.ChannelId < right.ChannelId
		}
		if left.Username != right.Username || left.TokenId != right.TokenId {
			if left.Username != right.Username {
				return left.Username < right.Username
			}
			return left.TokenId < right.TokenId
		}
		if left.AgentID != right.AgentID {
			return left.AgentID < right.AgentID
		}
		if left.GroupRatio != right.GroupRatio {
			return left.GroupRatio < right.GroupRatio
		}
		if left.AgentCostRatio != nil && right.AgentCostRatio != nil && *left.AgentCostRatio != *right.AgentCostRatio {
			return *left.AgentCostRatio < *right.AgentCostRatio
		}
		if left.AgentPending != right.AgentPending {
			return !left.AgentPending
		}
		return left.BillingPhase < right.BillingPhase
	})

	total := len(rows)
	if query.FilterOptions != nil && !query.ExportAll {
		query.FilterOptions.collect(rows)
	}
	if query.ExportAll {
		return rows, total, summary, nil
	}
	if startIdx >= total {
		return []*CostStatisticsRow{}, total, summary, nil
	}
	endIdx := startIdx + pageSize
	if endIdx > total {
		endIdx = total
	}
	return rows[startIdx:endIdx], total, summary, nil
}

// Granularity changes only the time bucket; historical names and prices remain
// part of costStatisticsKey for both ClickHouse and SQL reads.
func NormalizeCostStatisticsGranularity(raw string) (string, error) {
	switch raw {
	case "", "day":
		return "day", nil
	case "month":
		return "month", nil
	default:
		return "", errors.New("granularity must be day or month")
	}
}

func tokenAuditMaskedKey(other costStatisticsLogOther) string {
	if other.TokenAudit == nil {
		return ""
	}
	return other.TokenAudit.MaskedKey
}

func costStatisticsSignedQuota(log Log) int {
	if log.Type == LogTypeRefund {
		return -log.Quota
	}
	return log.Quota
}

func parseCostStatisticsLogOther(other string) costStatisticsLogOther {
	if other == "" {
		return costStatisticsLogOther{}
	}
	var data costStatisticsLogOther
	if err := common.UnmarshalJsonStr(other, &data); err != nil {
		return costStatisticsLogOther{}
	}
	return data
}

func costStatisticsInputTokens(promptTokens int, other costStatisticsLogOther) int {
	if other.UsageSemantic == "anthropic" || other.Claude {
		return promptTokens
	}
	inputTokens := promptTokens - other.CacheTokens - other.CacheCreationTokens - other.CacheCreationTokens5m - other.CacheCreationTokens1h
	if inputTokens < 0 {
		return 0
	}
	return inputTokens
}

func costStatisticsCacheWrite5mTokens(other costStatisticsLogOther) int {
	if other.CacheCreationTokens5m > 0 {
		return other.CacheCreationTokens5m
	}
	return other.CacheCreationTokens
}

func resolveCostStatisticsPricing(other costStatisticsLogOther) costStatisticsPricing {
	cacheWriteRate := other.CacheCreationRatio5m
	if cacheWriteRate == 0 {
		cacheWriteRate = other.CacheCreationRatio
	}
	cacheWrite1hRate := other.CacheCreationRatio1h
	if cacheWrite1hRate == 0 && (other.UsageSemantic == "anthropic" || other.Claude) && cacheWriteRate != 0 {
		cacheWrite1hRate = cacheWriteRate * 1.6
	}
	inputPrice, outputPrice, cacheReadPrice, cacheWritePrice, cacheWrite1hPrice := costStatisticsUnitPrices(other, cacheWriteRate, cacheWrite1hRate)
	dynamicExprIdentity := ""
	if other.BillingMode == "tiered_expr" {
		dynamicExprIdentity = other.ExprB64
	}
	return costStatisticsPricing{
		GroupRatio:          other.GroupRatio,
		ModelRatio:          other.ModelRatio,
		CompletionRatio:     other.CompletionRatio,
		CacheRatio:          other.CacheRatio,
		CacheWriteRate:      cacheWriteRate,
		CacheWrite1hRate:    cacheWrite1hRate,
		ModelPrice:          other.ModelPrice,
		BillingMode:         costStatisticsBillingMode(other),
		MatchedTier:         other.MatchedTier,
		DynamicExprIdentity: dynamicExprIdentity,
		InputUnitPrice:      inputPrice,
		OutputUnitPrice:     outputPrice,
		CacheReadPrice:      cacheReadPrice,
		CacheWritePrice:     cacheWritePrice,
		CacheWrite1hPrice:   cacheWrite1hPrice,
	}
}

func costStatisticsUnitPrices(other costStatisticsLogOther, cacheWriteRate float64, cacheWrite1hRate float64) (float64, float64, float64, float64, float64) {
	if other.BillingMode == "video_token" && other.VideoTokenBilling != nil {
		return 0, other.VideoTokenBilling.UnitPrice, 0, 0, 0
	}
	if other.BillingMode == "tiered_expr" {
		if other.UnitPricesResolved {
			return other.InputUnitPrice, other.OutputUnitPrice, other.CacheReadUnitPrice, other.CacheWriteUnitPrice, other.CacheWrite1hUnitPrice
		}
		exprBytes, err := base64.StdEncoding.DecodeString(other.ExprB64)
		if err != nil {
			return 0, 0, 0, 0, 0
		}
		prices, ok := billingexpr.ExtractTierUnitPrices(string(exprBytes), other.MatchedTier)
		if !ok {
			return 0, 0, 0, 0, 0
		}
		return prices.Input, prices.Output, prices.CacheRead, prices.CacheWrite, prices.CacheWrite1h
	}
	if other.ModelPrice > 0 {
		return 0, 0, 0, 0, 0
	}
	inputPrice := other.ModelRatio * 2
	return inputPrice,
		inputPrice * other.CompletionRatio,
		inputPrice * other.CacheRatio,
		inputPrice * cacheWriteRate,
		inputPrice * cacheWrite1hRate
}

func costStatisticsBillingMode(other costStatisticsLogOther) string {
	switch other.BillingMode {
	case "video_token":
		return "视频Token计费"
	case "tiered_expr":
		return "动态计费"
	}
	if other.ModelPrice > 0 {
		return "按次计费"
	}
	return "按量倍率"
}

func getChannelNameMap(channelIds map[int]struct{}) (map[int]string, error) {
	names := make(map[int]string, len(channelIds))
	if len(channelIds) == 0 {
		return names, nil
	}
	ids := make([]int, 0, len(channelIds))
	for id := range channelIds {
		ids = append(ids, id)
	}
	var channels []struct {
		Id   int
		Name string
	}
	if err := DB.Table("channels").Select("id, name").Where("id IN ?", ids).Find(&channels).Error; err != nil {
		common.SysError("failed to query cost statistics channel names: " + err.Error())
		return nil, errors.New("查询渠道名称失败")
	}
	for _, channel := range channels {
		names[channel.Id] = channel.Name
	}
	return names, nil
}
