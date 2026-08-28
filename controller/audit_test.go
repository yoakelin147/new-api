package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/stretchr/testify/require"
)

func TestAuditContentFormatsQuotaAsConfiguredAmount(t *testing.T) {
	previousQuotaPerUnit := common.QuotaPerUnit
	generalSetting := operation_setting.GetGeneralSetting()
	previousDisplayType := generalSetting.QuotaDisplayType
	common.QuotaPerUnit = 500_000
	generalSetting.QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
	t.Cleanup(func() {
		common.QuotaPerUnit = previousQuotaPerUnit
		generalSetting.QuotaDisplayType = previousDisplayType
	})

	tests := []struct {
		name    string
		action  string
		params  map[string]interface{}
		content string
	}{
		{
			name:   "agent allocation",
			action: "agent.customer.quota_allocate",
			params: map[string]interface{}{
				"id": 26, "username": "dads", "amount_quota": 100_000_000,
			},
			content: "Added ＄200.000000 to agent customer dads (ID: 26)",
		},
		{
			name:   "user balance override",
			action: "user.quota_override",
			params: map[string]interface{}{
				"from_quota": 500_000, "to_quota": 1_000_000,
			},
			content: "Changed user balance from ＄1.000000 to ＄2.000000",
		},
		{
			name:   "agent customer balance override",
			action: "agent.customer.quota_override",
			params: map[string]interface{}{
				"id": 26, "username": "dads", "from_quota": 500_000, "to_quota": 1_000_000,
			},
			content: "Changed agent customer dads balance from ＄1.000000 to ＄2.000000 (ID: 26)",
		},
		{
			name:   "redemption amount",
			action: "redemption.create",
			params: map[string]interface{}{
				"name": "support", "count": 2, "amount_quota": 2_500_000,
			},
			content: "Created 2 redemption codes named support (＄5.000000 each)",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.content, auditContentEN(test.action, test.params))
		})
	}
}
