package billing_setting

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestDeepSeekBuiltinPrices(t *testing.T) {
	for _, model := range []string{constant.DeepSeekSearchModel, constant.DeepSeekFetchModel} {
		price, ok := ratio_setting.GetModelPrice(model, false)
		require.True(t, ok)
		require.Equal(t, 375.0, price*500000)
	}
	location, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	for _, tc := range []struct {
		hour int
		cost float64
	}{{8, .753}, {9, 1.506}, {12, .753}, {14, 1.506}, {18, .753}} {
		cost, _, err := billingexpr.RunExprWithRequest(deepSeekFlashExpr, billingexpr.TokenParams{P: 1, C: 1, CR: 1}, billingexpr.RequestInput{EvaluatedAt: time.Date(2026, 10, 19, tc.hour, 0, 0, 0, location)})
		require.NoError(t, err)
		require.InDelta(t, tc.cost, cost, .000001)
	}
}

func TestDeepSeekOperatorPricesWin(t *testing.T) {
	old := ratio_setting.GetModelPriceCopy()
	t.Cleanup(func() { bytes, _ := common.Marshal(old); _ = ratio_setting.UpdateModelPriceByJSONString(string(bytes)) })
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"deepseek-flash":0.01}`))
	require.Equal(t, BillingModeRatio, GetBillingMode("deepseek-flash-low@effort:max"))
	_, ok := GetBillingExpr("deepseek-flash")
	require.False(t, ok)
}
