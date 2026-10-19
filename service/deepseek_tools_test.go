package service

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

func TestDeepSeekToolSurchargeUsesChannel(t *testing.T) {
	old := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	t.Cleanup(func() { common.QuotaPerUnit = old })
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("claude_web_search_requests", 99)
	info := &relaycommon.RelayInfo{
		OriginModelName:    "claude-mapped-to-deepseek",
		DeepSeekToolUsage:  func([]byte) map[string]int { return nil },
		DeepSeekToolCalls:  map[string]int{"deepseek_search": 1, "deepseek_fetch": 1},
		ResponsesUsageInfo: &relaycommon.ResponsesUsageInfo{BuiltInTools: map[string]*relaycommon.BuildInToolInfo{dto.BuildInToolWebSearchPreview: {CallCount: 99}}},
		PriceData:          types.PriceData{GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 2}},
	}
	summary := calculateTextQuotaSummary(c, info, &dto.Usage{})
	require.Equal(t, "1500", summary.ToolCallSurchargeQuota.String())
	require.Equal(t, map[string]float64{"deepseek_search": .75, "deepseek_fetch": .75}, summary.DeepSeekToolPrices)
	require.Equal(t, 0, summary.ClaudeWebSearchCallCount)
}
