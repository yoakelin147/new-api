package claude

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func messagesResponsesFixture(t *testing.T, body, mime string, stream bool) (*gin.Context, *httptest.ResponseRecorder, *http.Response, *relaycommon.RelayInfo) {
	t.Helper()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
	c.Set(common.RequestIdKey, "native-responses-test")
	c.Set("responses_via_messages", true)
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "claude-opus-5-5"}, RelayFormat: types.RelayFormatOpenAIResponses, IsStream: stream, DisablePing: true}
	if stream {
		helper.SetEventStreamHeaders(c)
	}
	resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{mime}}, Body: io.NopCloser(strings.NewReader(body))}
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = old })
	return c, rec, resp, info
}

const messagesResponseJSON = `{"id":"msg_native","type":"message","model":"claude-opus-5-5","role":"assistant","content":[{"type":"thinking","thinking":"plan","signature":"native-signature"},{"type":"text","text":"first "},{"type":"text","text":"second"},{"type":"tool_use","id":"call1","name":"lookup","input":{"q":"a"}}],"stop_reason":"tool_use","usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":20,"cache_creation_input_tokens":7,"cache_creation":{"ephemeral_5m_input_tokens":7}}}`

const messagesResponseSSE = `data: {"type":"message_start","message":{"id":"msg_native","model":"claude-opus-5-5","usage":{"input_tokens":10,"output_tokens":0,"cache_read_input_tokens":20,"cache_creation_input_tokens":7,"cache_creation":{"ephemeral_5m_input_tokens":7}}}}

data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"plan"}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"native-signature"}}

data: {"type":"content_block_stop","index":0}

data: {"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}

data: {"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"hello"}}

data: {"type":"content_block_stop","index":1}

data: {"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"call1","name":"lookup","input":{}}}

data: {"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"q\":"}}

data: {"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"\"a\"}"}}

data: {"type":"content_block_stop","index":2}

data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":5}}

data: {"type":"message_stop"}

`

func TestMessagesResponsesJSONAndBufferedSSE(t *testing.T) {
	for _, sample := range []struct{ body, mime string }{{messagesResponseJSON, "application/json"}, {messagesResponseSSE, "text/event-stream"}} {
		c, rec, resp, info := messagesResponsesFixture(t, sample.body, sample.mime, false)
		usage, err := (&Adaptor{}).DoResponse(c, resp, info)
		require.Nil(t, err)
		actual := usage.(*dto.Usage)
		require.Equal(t, 10, actual.PromptTokens)
		require.Equal(t, 5, actual.CompletionTokens)
		require.Equal(t, 20, actual.PromptTokensDetails.CachedTokens)
		require.Equal(t, 7, actual.ClaudeCacheCreation5mTokens)
		out := rec.Body.String()
		require.Equal(t, "response", gjson.Get(out, "object").String())
		require.Equal(t, "completed", gjson.Get(out, "status").String())
		require.Equal(t, int64(37), gjson.Get(out, "usage.input_tokens").Int())
		require.Equal(t, int64(5), gjson.Get(out, "usage.output_tokens").Int())
		require.Contains(t, out, "encrypted_content")
		require.Contains(t, out, "function_call")
		require.Contains(t, out, "call1")
		require.NotContains(t, out, "native-signature")
	}
}

func TestMessagesResponsesStreamingAndJSONUpstream(t *testing.T) {
	for _, sample := range []struct{ body, mime string }{{messagesResponseJSON, "application/json"}, {messagesResponseSSE, "text/event-stream"}} {
		c, rec, resp, info := messagesResponsesFixture(t, sample.body, sample.mime, true)
		usage, err := (&Adaptor{}).DoResponse(c, resp, info)
		require.Nil(t, err)
		require.Equal(t, 5, usage.(*dto.Usage).CompletionTokens)
		out := rec.Body.String()
		for _, kind := range []string{"response.created", "response.output_text.delta", "response.reasoning_summary_text.delta", "response.function_call_arguments.delta", "response.completed"} {
			require.Contains(t, out, "event: "+kind)
		}
		require.Equal(t, 1, strings.Count(out, "event: response.completed"))
		require.NotContains(t, out, "native-signature")
		require.Contains(t, out, "encrypted_content")
	}
}

func TestMessagesResponsesIncompleteStreamFails(t *testing.T) {
	body := strings.ReplaceAll(messagesResponseSSE, "data: {\"type\":\"message_stop\"}\n\n", "")
	c, rec, resp, info := messagesResponsesFixture(t, body, "text/event-stream", true)
	_, err := (&Adaptor{}).DoResponse(c, resp, info)
	require.NotNil(t, err)
	require.Contains(t, err.Error(), "message_stop")
	require.Contains(t, rec.Body.String(), "event: response.failed")
	require.NotContains(t, rec.Body.String(), "event: response.completed")
	require.True(t, c.GetBool("responses_error_sent"))
	require.True(t, types.IsSkipRetryError(err))
}

func TestMessagesResponsesCustomToolRoundTrip(t *testing.T) {
	for _, stream := range []bool{false, true} {
		body := strings.ReplaceAll(messagesResponseJSON, `"name":"lookup","input":{"q":"a"}`, `"name":"apply_patch","input":{"input":"patch\ntext"}`)
		c, rec, resp, info := messagesResponsesFixture(t, body, "application/json", stream)
		_, prepareErr := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: info.UpstreamModelName, Input: []byte(`"hello"`), Tools: []byte(`[{"type":"custom","name":"apply_patch"}]`)})
		require.NoError(t, prepareErr)
		_, err := (&Adaptor{}).DoResponse(c, resp, info)
		require.Nil(t, err)
		out := rec.Body.String()
		require.Contains(t, out, `"type":"custom_tool_call"`)
		require.Contains(t, out, `"input":"patch\ntext"`)
		if stream {
			require.Contains(t, out, "response.custom_tool_call_input.done")
			require.NotContains(t, out, "event: response.function_call_arguments.delta")
		}
		converted, convertErr := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: "claude-opus-5-5", Input: []byte(`[{"role":"user","content":"hello"},{"type":"custom_tool_call","call_id":"call1","name":"apply_patch","input":"patch\ntext"},{"type":"custom_tool_call_output","call_id":"call1","output":"ok"}]`), Tools: []byte(`[{"type":"custom","name":"apply_patch","format":{"type":"text"}}]`)})
		require.NoError(t, convertErr)
		request := converted.(*dto.ClaudeRequest)
		data, _ := common.Marshal(request.Messages[1])
		require.Contains(t, string(data), `"input":{"input":"patch\ntext"}`)
	}
}

func TestMessagesResponsesZeroAndInvalidUsage(t *testing.T) {
	body := strings.ReplaceAll(messagesResponseSSE, `"output_tokens":5`, `"output_tokens":0`)
	c, _, resp, info := messagesResponsesFixture(t, body, "text/event-stream", true)
	usage, err := (&Adaptor{}).DoResponse(c, resp, info)
	require.Nil(t, err)
	require.Zero(t, usage.(*dto.Usage).CompletionTokens)
	for _, value := range []string{"0", "null"} {
		body := strings.ReplaceAll(messagesResponseSSE, `"usage":{"output_tokens":5}`, `"usage":{"output_tokens":5,"cache_read_input_tokens":`+value+`,"cache_creation_input_tokens":`+value+`}`)
		c, _, resp, info := messagesResponsesFixture(t, body, "text/event-stream", true)
		usage, err := (&Adaptor{}).DoResponse(c, resp, info)
		require.Nil(t, err)
		if value == "0" {
			require.Zero(t, usage.(*dto.Usage).PromptTokensDetails.CachedTokens)
			require.Zero(t, usage.(*dto.Usage).ClaudeCacheCreation5mTokens)
		} else {
			require.Equal(t, 20, usage.(*dto.Usage).PromptTokensDetails.CachedTokens)
			require.Equal(t, 7, usage.(*dto.Usage).ClaudeCacheCreation5mTokens)
		}
	}
	for _, replacement := range []string{`"output_tokens":-1`, `"output_tokens":3000000000`} {
		body := strings.ReplaceAll(messagesResponseJSON, `"output_tokens":5`, replacement)
		c, _, resp, info := messagesResponsesFixture(t, body, "application/json", false)
		_, err := (&Adaptor{}).DoResponse(c, resp, info)
		require.NotNil(t, err)
	}
}

func TestMessagesResponsesSignatureOnlyHistory(t *testing.T) {
	body := strings.ReplaceAll(messagesResponseSSE, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"plan\"}}\n\n", "")
	c, rec, resp, info := messagesResponsesFixture(t, body, "text/event-stream", false)
	_, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
	require.Nil(t, apiErr)
	var response dto.OpenAIResponsesResponse
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &response))
	input := []map[string]any{{"role": "user", "content": "hello"}}
	for _, output := range response.Output {
		raw, err := common.Marshal(output)
		require.NoError(t, err)
		var item map[string]any
		require.NoError(t, common.Unmarshal(raw, &item))
		input = append(input, item)
	}
	input = append(input, map[string]any{"type": "function_call_output", "call_id": "call1", "output": "ok"})
	raw, err := common.Marshal(input)
	require.NoError(t, err)
	chat, err := service.ResponsesRequestToChatCompletionsRequest(&dto.OpenAIResponsesRequest{Model: "claude-opus-5-5", Input: raw})
	require.NoError(t, err)
	request, err := RequestOpenAI2ClaudeMessage(c, *chat)
	require.NoError(t, err)
	encoded, err := common.Marshal(request.Messages[1])
	require.NoError(t, err)
	require.Contains(t, string(encoded), "native-signature")
}
