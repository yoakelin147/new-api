package claude

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestClaudeModernReasoningParameters(t *testing.T) {
	for _, model := range []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5", "claude-fable-5-2", "claude-mythos-5-2", "claude-opus-4-8", "claude-sonnet-4-6"} {
		t.Run(model, func(t *testing.T) {
			request, err := RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{Model: model, ReasoningEffort: "high", Messages: []dto.Message{{Role: "user", Content: "hello"}}, MaxCompletionTokens: common.GetPointer(uint(100))})
			require.NoError(t, err)
			require.Equal(t, &dto.Thinking{Type: "adaptive", Display: "summarized"}, request.Thinking)
			require.JSONEq(t, `{"effort":"high"}`, string(request.OutputConfig))
		})
	}
	old, err := RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{Model: "claude-sonnet-4-20250514", ReasoningEffort: "high"})
	require.NoError(t, err)
	require.Equal(t, "enabled", old.Thinking.Type)
	require.Equal(t, 4096, *old.Thinking.BudgetTokens)
}

func TestClaude55ModelSpecificControls(t *testing.T) {
	sonnet, err := RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{Model: "claude-sonnet-5-5", ReasoningEffort: "none", Messages: []dto.Message{{Role: "user", Content: "hello"}}})
	require.NoError(t, err)
	require.Equal(t, "between_tools", sonnet.Thinking.Type)
	require.Nil(t, sonnet.Thinking.BudgetTokens)
	sonnet, err = RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{Model: "claude-sonnet-5-5-none", Messages: []dto.Message{{Role: "user", Content: "hello"}}})
	require.NoError(t, err)
	require.Equal(t, "claude-sonnet-5-5", sonnet.Model)
	require.Equal(t, "between_tools", sonnet.Thinking.Type)
	_, err = RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{Model: "claude-sonnet-5-5", ReasoningEffort: "none", ToolChoice: "required"})
	require.ErrorContains(t, err, "forced tool choice")
	haiku, err := RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{Model: "claude-haiku-5-5", ReasoningEffort: "max", ToolChoice: "required"})
	require.NoError(t, err)
	require.Equal(t, "adaptive", haiku.Thinking.Type)
	require.JSONEq(t, `{"effort":"max"}`, string(haiku.OutputConfig))
	sonnet, err = RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{Model: "claude-sonnet-5-5", ReasoningEffort: "xhigh"})
	require.NoError(t, err)
	require.JSONEq(t, `{"effort":"xhigh"}`, string(sonnet.OutputConfig))
	_, err = RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{Model: "claude-opus-5-5", Messages: []dto.Message{{Role: "user", Content: "hello"}, {Role: "assistant", Content: "prefill"}}})
	require.ErrorContains(t, err, "prefill")
}

func TestClaudeAlwaysThinkingAndForcedTools(t *testing.T) {
	request, err := RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{Model: "claude-opus-5-5", Temperature: common.GetPointer(0.0), TopP: common.GetPointer(0.0)})
	require.NoError(t, err)
	require.Equal(t, "adaptive", request.Thinking.Type)
	require.Nil(t, request.Temperature)
	require.Nil(t, request.TopP)
	for _, source := range []dto.GeneralOpenAIRequest{
		{Model: "claude-opus-5-5", ReasoningEffort: "none"},
		{Model: "claude-opus-5-5", EnableThinking: []byte(`false`)},
		{Model: "claude-opus-5-5", ToolChoice: "required"},
		{Model: "claude-sonnet-4-6", ReasoningEffort: "max"},
	} {
		_, err := RequestOpenAI2ClaudeMessage(nil, source)
		require.Error(t, err)
	}
}

func TestClaudeStructuredFormatAndStrictTool(t *testing.T) {
	request, err := RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{Model: "claude-opus-5-5", ReasoningEffort: "high", ParallelTooCalls: common.GetPointer(true),
		Tools:          []dto.ToolCallRequest{{Type: "function", Function: dto.FunctionRequest{Name: "lookup", Strict: common.GetPointer(false), Parameters: map[string]any{"type": "object", "properties": map[string]any{}}}}},
		ResponseFormat: &dto.ResponseFormat{Type: "json_schema", JsonSchema: []byte(`{"name":"answer","schema":{"type":"object","properties":{"answer":{"type":"string"}},"required":["answer"],"additionalProperties":false}}`)}})
	require.NoError(t, err)
	require.JSONEq(t, `{"effort":"high","format":{"type":"json_schema","schema":{"type":"object","properties":{"answer":{"type":"string"}},"required":["answer"],"additionalProperties":false}}}`, string(request.OutputConfig))
	data, err := common.Marshal(request)
	require.NoError(t, err)
	require.Contains(t, string(data), `"strict":false`)
	require.Contains(t, string(data), `"disable_parallel_tool_use":false`)
}
