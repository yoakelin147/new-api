package claude

import (
	"encoding/json"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/service/relayconvert"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestResponsesSignedHistoryReplaysOriginalBlocks(t *testing.T) {
	encoded, err := relayconvert.EncodeClaudeAssistantContent("claude-opus-5-5", []json.RawMessage{[]byte(`{"type":"thinking","thinking":"plan","signature":"signed"}`), []byte(`{"type":"tool_use","id":"call1","name":"lookup","input":{"q":"test"}}`)})
	require.NoError(t, err)
	input, _ := common.Marshal([]map[string]any{{"role": "user", "content": "hello"}, {"type": "reasoning", "encrypted_content": encoded}, {"type": "function_call", "call_id": "call1", "name": "lookup", "arguments": "{\"q\":\"test\"}"}, {"type": "function_call_output", "call_id": "call1", "output": "ok"}})
	chat, err := relayconvert.ResponsesRequestToChatCompletionsRequest(&dto.OpenAIResponsesRequest{Model: "claude-opus-5-5", Input: input})
	require.NoError(t, err)
	request, err := RequestOpenAI2ClaudeMessage(nil, *chat)
	require.NoError(t, err)
	data, err := common.Marshal(request.Messages[1].Content)
	require.NoError(t, err)
	require.JSONEq(t, `[{"type":"thinking","thinking":"plan","signature":"signed"},{"type":"tool_use","id":"call1","name":"lookup","input":{"q":"test"}}]`, string(data))
	chat.Messages[1].ToolCalls = []byte(`[{"id":"call1","type":"function","function":{"name":"lookup","arguments":"{\"q\":\"changed\"}"}}]`)
	_, err = RequestOpenAI2ClaudeMessage(nil, *chat)
	require.ErrorContains(t, err, "signed Claude assistant content was changed")
}
