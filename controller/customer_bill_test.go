package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/require"
)

func TestCustomerBillMatchesExportAmountsAndColumns(t *testing.T) {
	old := *operation_setting.GetGeneralSetting()
	oldQuota, oldRate := common.QuotaPerUnit, operation_setting.USDExchangeRate
	t.Cleanup(func() {
		*operation_setting.GetGeneralSetting() = old
		common.QuotaPerUnit = oldQuota
		operation_setting.USDExchangeRate = oldRate
	})
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = "USD"
	data := &costStatisticsData{Page: 1, PageSize: 20, Total: 1, Period: "today", Items: []*model.CostStatisticsRow{{Date: "20261021", Type: model.LogTypeConsume, ModelName: "gpt-test", TokenName: "test", TokenKeyMasked: "sk-***", Group: "default", Username: "customer", RequestCount: 2, Quota: 12500, OriginalQuota: 24999, GroupRatio: .5, InputUnitPrice: 1.32, OutputUnitPrice: 3.96, CacheReadPrice: .044, CacheWritePrice: 2, CacheWrite1hPrice: 3, ModelPrice: .001, BillingMode: "tiered_expr", MatchedTier: "peak", PromptTokens: 100, InputTokens: 80, CompletionTokens: 20, CacheTokens: 10, CacheWrite5m: 5, CacheWrite1h: 5}}, Summary: model.CostStatisticsSummary{Quota: 12500, OriginalQuota: 24999, RequestCount: 2}}
	bill := buildCustomerBill(data)
	require.Equal(t, CustomerBillRow{Date: "2026-10-21", Type: "consume", Model: "gpt-test", TokenName: "test", APIKeyMasked: "sk-***", Group: "default", Username: "customer", RequestCount: 2, BillingMode: "tiered_expr", MatchedTier: "peak", PromptTokens: 100, InputTokens: 80, InputUnitPrice: common.GetPointer(1.32), CompletionTokens: 20, OutputUnitPrice: common.GetPointer(3.96), CacheReadTokens: 10, CacheReadUnitPrice: common.GetPointer(.044), CacheWriteTokens: 5, CacheWriteUnitPrice: common.GetPointer(2.0), CacheWrite1hTokens: 5, CacheWrite1hUnitPrice: common.GetPointer(3.0), FixedUnitPrice: common.GetPointer(.001), GroupRatio: common.GetPointer(.5), Cost: .025, OriginalCost: .049998}, bill.Items[0])
	for _, tc := range []struct {
		currency, symbol string
		rate, cost       float64
	}{{"USD", "$", 1, .025}, {"CNY", "¥", 7.3, .1825}, {"CUSTOM", "€", .9, .0225}, {"TOKENS", "$", 1, .025}} {
		operation_setting.GetGeneralSetting().QuotaDisplayType = tc.currency
		operation_setting.GetGeneralSetting().CustomCurrencySymbol = tc.symbol
		operation_setting.GetGeneralSetting().CustomCurrencyExchangeRate = tc.rate
		operation_setting.USDExchangeRate = tc.rate
		bill = buildCustomerBill(data)
		require.Equal(t, tc.symbol, bill.CurrencySymbol)
		require.Equal(t, tc.cost, bill.Items[0].Cost)
		require.Equal(t, tc.cost, bill.Summary.Cost)
		require.InDelta(t, 0.049998*tc.rate, bill.Summary.OriginalCost, 1e-12)
		require.Equal(t, "USD", bill.UnitPriceCurrency)
		require.Equal(t, common.GetPointer(1.32), bill.Items[0].InputUnitPrice)
	}
	operation_setting.GetGeneralSetting().QuotaDisplayType = "USD"
	data.Items[0].Type = model.LogTypeRefund
	data.Items[0].Quota = -12500
	data.Items[0].OriginalQuota = -12500
	data.Items[0].GroupRatio = 0
	data.Items[0].InputUnitPrice = 0
	bill = buildCustomerBill(data)
	require.Equal(t, "refund", bill.Items[0].Type)
	require.Equal(t, -.025, bill.Items[0].Cost)
	require.Equal(t, -.025, bill.Items[0].OriginalCost)
	require.Nil(t, bill.Items[0].InputUnitPrice)
	require.Nil(t, bill.Items[0].GroupRatio)
	data.Granularity = "month"
	data.Items[0].Date = "202610"
	bill = buildCustomerBill(data)
	require.Equal(t, "month", bill.Granularity)
	require.Equal(t, "2026-10", bill.Items[0].Date)
}

func TestCustomerBillKeepsVideoSettlementFields(t *testing.T) {
	row := &model.CostStatisticsRow{Date: "202611", Type: model.LogTypeRefund,
		BillingPhase: "settlement", VideoResolution: "480p", VideoHasReference: common.GetPointer(false),
		VideoTokens: 50638, CompletionTokens: 50638, VideoSettlementCount: 1, OutputUnitPrice: 23}
	bill := buildCustomerBill(&costStatisticsData{Items: []*model.CostStatisticsRow{row}})
	require.Equal(t, CustomerBillRow{Date: "2026-11", Type: "refund", BillingMode: "ratio",
		BillingPhase: "settlement", VideoResolution: "480p", VideoHasReference: common.GetPointer(false),
		VideoTokens: 50638, CompletionTokens: 50638, VideoSettlementCount: 1, OutputUnitPrice: common.GetPointer(23.0)}, bill.Items[0])
}
