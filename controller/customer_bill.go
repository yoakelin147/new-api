package controller

import (
	"math"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/shopspring/decimal"
)

// CustomerBillRow follows the columns exported by the cost-statistics page.
// Cost uses the recorded charge; unit prices must never recalculate the bill.
type CustomerBillRow struct {
	Date                  string   `json:"date"`
	Type                  string   `json:"type"`
	Model                 string   `json:"model"`
	TokenName             string   `json:"token_name"`
	APIKeyMasked          string   `json:"api_key_masked"`
	Group                 string   `json:"group"`
	Username              string   `json:"username"`
	RequestCount          int      `json:"request_count"`
	BillingMode           string   `json:"billing_mode"`
	MatchedTier           string   `json:"matched_tier"`
	PromptTokens          int      `json:"prompt_tokens"`
	InputTokens           int      `json:"input_tokens"`
	InputUnitPrice        *float64 `json:"input_unit_price"`
	CompletionTokens      int      `json:"completion_tokens"`
	OutputUnitPrice       *float64 `json:"output_unit_price"`
	CacheReadTokens       int      `json:"cache_read_tokens"`
	CacheReadUnitPrice    *float64 `json:"cache_read_unit_price"`
	CacheWriteTokens      int      `json:"cache_write_tokens"`
	CacheWriteUnitPrice   *float64 `json:"cache_write_unit_price"`
	CacheWrite1hTokens    int      `json:"cache_write_1h_tokens"`
	CacheWrite1hUnitPrice *float64 `json:"cache_write_1h_unit_price"`
	FixedUnitPrice        *float64 `json:"fixed_unit_price"`
	GroupRatio            *float64 `json:"group_ratio"`
	Cost                  float64  `json:"cost"`
	OriginalCost          float64  `json:"original_cost"`
	OriginalEstimated     bool     `json:"original_estimated,omitempty"`
	BillingPhase          string   `json:"billing_phase"`
	VideoResolution       string   `json:"video_resolution"`
	VideoHasReference     *bool    `json:"video_has_reference"`
	VideoEstimatedTokens  int      `json:"video_estimated_tokens"`
	VideoTokens           int      `json:"video_tokens"`
	VideoSettlementCount  int      `json:"video_settlement_count"`
}

type customerBillSummary struct {
	OriginalCost      float64 `json:"original_cost"`
	OriginalEstimated bool    `json:"original_estimated,omitempty"`
	Cost              float64 `json:"cost"`
	RequestCount      int     `json:"request_count"`
	PromptTokens      int     `json:"prompt_tokens"`
	CompletionTokens  int     `json:"completion_tokens"`
	TotalTokens       int     `json:"total_tokens"`
}

type customerBillData struct {
	Page              int                 `json:"page"`
	PageSize          int                 `json:"page_size"`
	Total             int                 `json:"total"`
	Items             []CustomerBillRow   `json:"items"`
	Summary           customerBillSummary `json:"summary"`
	Period            string              `json:"period"`
	Granularity       string              `json:"granularity"`
	StartTimestamp    int64               `json:"start_timestamp"`
	EndTimestamp      int64               `json:"end_timestamp"`
	Currency          string              `json:"currency"`
	CurrencySymbol    string              `json:"currency_symbol"`
	UnitPriceCurrency string              `json:"unit_price_currency"`
}

func buildCustomerBill(data *costStatisticsData) customerBillData {
	currency := operation_setting.GetQuotaDisplayType()
	symbol := operation_setting.GetCurrencySymbol()
	rate := operation_setting.GetUsdToCurrencyRate(operation_setting.USDExchangeRate)
	if currency == operation_setting.QuotaDisplayTypeTokens || currency == "" {
		currency, symbol, rate = "USD", "$", 1
	}
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		rate = 1
	}
	quotaPerUnit := common.QuotaPerUnit
	if quotaPerUnit <= 0 || math.IsNaN(quotaPerUnit) || math.IsInf(quotaPerUnit, 0) {
		quotaPerUnit = 500000
	}
	conversion := decimal.NewFromFloat(rate).Div(decimal.NewFromFloat(quotaPerUnit))
	items := make([]CustomerBillRow, 0, len(data.Items))
	for _, row := range data.Items {
		cost := decimal.NewFromInt(int64(row.Quota)).Mul(conversion)
		original := decimal.NewFromFloat(row.OriginalQuota).Mul(conversion)
		date := row.Date
		if len(date) == 8 {
			date = strings.Join([]string{date[:4], date[4:6], date[6:]}, "-")
		} else if len(date) == 6 {
			date = date[:4] + "-" + date[4:]
		}
		kind := "consume"
		if row.Type == model.LogTypeRefund {
			kind = "refund"
		}
		mode := row.BillingMode
		if mode == "" {
			mode = "ratio"
			if row.ModelPrice > 0 {
				mode = "per_call"
			}
		}
		items = append(items, CustomerBillRow{
			Date: date, Type: kind, Model: row.ModelName, TokenName: row.TokenName, APIKeyMasked: row.TokenKeyMasked,
			Group: row.Group, Username: row.Username, RequestCount: row.RequestCount, BillingMode: mode, MatchedTier: row.MatchedTier,
			PromptTokens: row.PromptTokens, InputTokens: row.InputTokens, InputUnitPrice: billOptionalPrice(row.InputUnitPrice),
			CompletionTokens: row.CompletionTokens, OutputUnitPrice: billOptionalPrice(row.OutputUnitPrice),
			CacheReadTokens: row.CacheTokens, CacheReadUnitPrice: billOptionalPrice(row.CacheReadPrice),
			CacheWriteTokens: row.CacheWrite5m, CacheWriteUnitPrice: billOptionalPrice(row.CacheWritePrice),
			CacheWrite1hTokens: row.CacheWrite1h, CacheWrite1hUnitPrice: billOptionalPrice(row.CacheWrite1hPrice),
			FixedUnitPrice: billOptionalPrice(row.ModelPrice), GroupRatio: billOptionalPrice(row.GroupRatio),
			Cost: cost.Round(12).InexactFloat64(), OriginalCost: original.Round(12).InexactFloat64(), OriginalEstimated: row.OriginalEstimated,
			BillingPhase: row.BillingPhase, VideoResolution: row.VideoResolution, VideoHasReference: row.VideoHasReference,
			VideoEstimatedTokens: row.VideoEstimatedTokens, VideoTokens: row.VideoTokens, VideoSettlementCount: row.VideoSettlementCount,
		})
	}
	return customerBillData{
		Page: data.Page, PageSize: data.PageSize, Total: data.Total, Items: items, Period: data.Period, Granularity: data.Granularity, StartTimestamp: data.StartTimestamp, EndTimestamp: data.EndTimestamp,
		Currency: currency, CurrencySymbol: symbol, UnitPriceCurrency: "USD",
		Summary: customerBillSummary{OriginalCost: decimal.NewFromFloat(data.Summary.OriginalQuota).Mul(conversion).Round(12).InexactFloat64(), OriginalEstimated: data.Summary.OriginalEstimated, Cost: decimal.NewFromInt(int64(data.Summary.Quota)).Mul(conversion).Round(12).InexactFloat64(), RequestCount: data.Summary.RequestCount, PromptTokens: data.Summary.PromptTokens, CompletionTokens: data.Summary.CompletionTokens, TotalTokens: data.Summary.TotalTokens},
	}
}

func billOptionalPrice(value float64) *float64 {
	if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	return &value
}
