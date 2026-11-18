package model

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestVideoPricingMigrationPreservesExistingExpressions(t *testing.T) {
	truncateTables(t)
	require.NoError(t, DB.AutoMigrate(&Option{}))
	common.OptionMapRWMutex.Lock()
	old := common.OptionMap
	common.OptionMap = map[string]string{
		"VideoTokenPricing":            `{"future":{"usage_field":"auto","prices":[{"resolution":"720p","no_video":37,"has_video":22}]},"existing":{"prices":[{"resolution":"720p","no_video":99,"has_video":88}]}}`,
		"billing_setting.billing_mode": `{"existing":"tiered_expr"}`, "billing_setting.billing_expr": `{"existing":"tier(\"base\",c*10)"}`}
	common.OptionMapRWMutex.Unlock()
	for key, value := range common.OptionMap {
		require.NoError(t, DB.Save(&Option{Key: key, Value: value}).Error)
	}
	t.Cleanup(func() {
		modes, exprs := old["billing_setting.billing_mode"], old["billing_setting.billing_expr"]
		if modes == "" {
			modes = "{}"
		}
		if exprs == "" {
			exprs = "{}"
		}
		_ = updateOptionMap("billing_setting.billing_mode", modes)
		_ = updateOptionMap("billing_setting.billing_expr", exprs)
		common.OptionMapRWMutex.Lock()
		common.OptionMap = old
		common.OptionMapRWMutex.Unlock()
	})
	require.NoError(t, migrateVideoPricingOptions())
	var saved Option
	require.NoError(t, DB.First(&saved, "key = ?", "billing_setting.billing_expr").Error)
	var expressions map[string]string
	require.NoError(t, common.UnmarshalJsonStr(saved.Value, &expressions))
	require.Equal(t, `tier("base",c*10)`, expressions["existing"])
	value, _, err := billingexpr.RunExprWithRequest(expressions["future"], billingexpr.TokenParams{C: 100}, billingexpr.RequestInput{Video: &billingexpr.VideoInput{Resolution: "720p", HasReference: true}})
	require.NoError(t, err)
	require.Equal(t, 2200.0, value)
	saved = Option{}
	require.NoError(t, DB.First(&saved, "key = ?", "VideoTokenPricing").Error)
	require.Equal(t, "{}", saved.Value)
	require.NoError(t, migrateVideoPricingOptions())
}
