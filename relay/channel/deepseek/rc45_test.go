package deepseek

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestRC45ThinkingAcrossFormats(t *testing.T) {
	for _, tc := range []struct{ name, thinking, effort, run string }{
		{"deepseek-flash-low", "enabled", "low", "low"},
		{"deepseek-flash-none@effort:max", "enabled", "max", "max"},
		{"deepseek-v4-pro@thinking:off", "disabled", "", "none"},
		{"deepseek-flash@thinking:on", "enabled", "", "high"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := &relaycommon.RelayInfo{OriginModelName: tc.name}
			chat := &dto.GeneralOpenAIRequest{Model: tc.name, Reasoning: []byte(`{"max_tokens":8192}`)}
			require.NoError(t, applyDeepSeekV4OpenAIThinkingSuffix(info, chat))
			var thinking map[string]string
			require.NoError(t, common.Unmarshal(chat.THINKING, &thinking))
			require.Equal(t, tc.thinking, thinking["type"])
			require.Equal(t, tc.effort, chat.ReasoningEffort)
			require.Nil(t, chat.Reasoning)
			claude := &dto.ClaudeRequest{Model: tc.name, OutputConfig: []byte(`{"format":{"type":"json"},"effort":"low"}`)}
			require.NoError(t, applyDeepSeekV4ClaudeThinkingSuffix(info, claude))
			require.Equal(t, &dto.Thinking{Type: tc.thinking}, claude.Thinking)
			var output map[string]any
			require.NoError(t, common.Unmarshal(claude.OutputConfig, &output))
			require.Contains(t, output, "format")
			responses := &dto.OpenAIResponsesRequest{Model: tc.name}
			require.NoError(t, applyDeepSeekV4ResponsesThinkingSuffix(info, responses))
			want := tc.effort
			if tc.thinking == "disabled" {
				want = "none"
			}
			require.Equal(t, want, responses.Reasoning.Effort)
			require.Equal(t, tc.run, info.ReasoningEffort)
		})
	}
}

func TestRC45ResponsesSearchFetchCounts(t *testing.T) {
	info := &relaycommon.RelayInfo{}
	(&Adaptor{}).Init(info)
	frame := []byte(`{"type":"response.output_item.done","item":{"id":"ws1","type":"web_search_call","status":"completed","action":{"type":"search"}}}`)
	info.ObserveDeepSeekResponsesTools(frame)
	info.ObserveDeepSeekResponsesTools(frame)
	require.Equal(t, 1, info.DeepSeekToolCalls[SearchToolPriceKey])
	info.ObserveDeepSeekResponsesTools([]byte(`{"response":{"output":[{"type":"web_search_call","status":"completed","action":{"type":"search"}},{"type":"web_search_call","status":"completed","action":{"type":"open_page"}},{"type":"web_search_call","status":"failed"}]}}`))
	require.Equal(t, map[string]int{SearchToolPriceKey: 1, FetchToolPriceKey: 1}, info.DeepSeekToolCalls)
	info.ObserveDeepSeekResponsesTools([]byte(`{"response":{"output":[]}}`))
	require.Equal(t, map[string]int{SearchToolPriceKey: 1, FetchToolPriceKey: 1}, info.DeepSeekToolCalls)
}
