package claude

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestDeepSeekClaudeToolUsageReplacesContentCount(t *testing.T) {
	info := &relaycommon.RelayInfo{DeepSeekToolCalls: map[string]int{}, DeepSeekToolUsage: func([]byte) map[string]int { return nil }}
	var response dto.ClaudeResponse
	require.NoError(t, common.Unmarshal([]byte(`{"type":"content_block_start","content_block":{"type":"web_search_tool_result","content":[{"title":"result"}]}}`), &response))
	observeDeepSeekClaudeTools(info, &response)
	require.Equal(t, 1, info.DeepSeekToolCalls["deepseek_search"])
	require.NoError(t, common.Unmarshal([]byte(`{"type":"message_delta","usage":{"server_tool_use":{"web_search_requests":1,"web_fetch_requests":2}}}`), &response))
	observeDeepSeekClaudeTools(info, &response)
	require.Equal(t, map[string]int{"deepseek_search": 1, "deepseek_fetch": 2}, info.DeepSeekToolCalls)
	other := &relaycommon.RelayInfo{}
	observeDeepSeekClaudeTools(other, &response)
	require.Nil(t, other.DeepSeekToolCalls)
}
