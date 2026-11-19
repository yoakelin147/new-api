package relayconvert

import (
	"encoding/json"
	"github.com/QuantumNous/new-api/dto"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestClaudeReasoningEnvelopeRoundTrip(t *testing.T) {
	blocks := []json.RawMessage{[]byte(`{"type":"thinking","thinking":"plan","signature":"signed"}`), []byte(`{"type":"tool_use","id":"call1","name":"lookup","input":{}}`)}
	encoded, err := EncodeClaudeAssistantContent("claude-opus-5-5", blocks)
	require.NoError(t, err)
	raw, err := DecodeClaudeAssistantContent(encoded, "claude-opus-5-5")
	require.NoError(t, err)
	require.JSONEq(t, `[{"type":"thinking","thinking":"plan","signature":"signed"},{"type":"tool_use","id":"call1","name":"lookup","input":{}}]`, string(raw))
	_, err = DecodeClaudeAssistantContent(encoded, "claude-sonnet-4-6")
	require.Error(t, err)
	_, err = DecodeClaudeAssistantContent(claudeAssistantPrefix+"bad", "claude-opus-5-5")
	require.Error(t, err)
	request, err := ResponsesRequestToChatCompletionsRequest(&dto.OpenAIResponsesRequest{Model: "claude-opus-5-5", Input: mustRawMessage(t, []map[string]any{{"role": "user", "content": "hello"}, {"type": "reasoning", "encrypted_content": encoded}, {"type": "function_call", "call_id": "call1", "name": "lookup", "arguments": "{}"}, {"type": "function_call_output", "call_id": "call1", "output": "ok"}})})
	require.NoError(t, err)
	require.Len(t, request.Messages, 3)
	require.NotEmpty(t, request.Messages[1].ClaudeAssistantContent)
	require.Equal(t, "assistant", request.Messages[1].Role)
}
