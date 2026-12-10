package openai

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
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIStreamToGeminiEmitsOneCompleteToolCall(t *testing.T) {
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })
	for _, finish := range []bool{true, false} {
		name := "finish chunk"
		if !finish {
			name = "EOF without finish chunk"
		}
		t.Run(name, func(t *testing.T) {
			frames := []string{
				`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_weather","type":"function","function":{"name":"get_weather","arguments":"{\"city\":\"Bei"}}]}}]}`,
				`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"jing\"}"}}]}}]}`,
			}
			if finish {
				frames = append(frames, `{"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`)
			}
			frames = append(frames, `{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":4,"total_tokens":14,"prompt_tokens_details":{"cached_tokens":3}}}`)
			if finish {
				frames = append(frames, "[DONE]")
			}
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/models/test:streamGenerateContent", nil)
			info := &relaycommon.RelayInfo{RelayFormat: types.RelayFormatGemini, FinalRequestRelayFormat: types.RelayFormatOpenAI, IsStream: true, DisablePing: true, ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "test"}}
			resp := &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("data: " + strings.Join(frames, "\n\ndata: ") + "\n\n")), Header: http.Header{}}
			usage, apiErr := OaiStreamHandler(c, info, resp)
			require.Nil(t, apiErr)
			require.Equal(t, 14, usage.TotalTokens)
			require.Equal(t, 3, usage.PromptTokensDetails.CachedTokens)
			body := recorder.Body.String()
			require.Equal(t, 1, strings.Count(body, `"functionCall"`), body)
			require.Contains(t, body, `"id":"call_weather"`)
			require.Contains(t, body, `"name":"get_weather"`)
			require.Contains(t, body, `"args":{"city":"Beijing"}`)
			require.Contains(t, body, `"finishReason":"STOP"`)
			require.Contains(t, body, `"cachedContentTokenCount":3`)
		})
	}
}

func TestGeminiToolHistoryToOpenAIKeepsExplicitAndLegacyCallsMatched(t *testing.T) {
	const input = `{"contents":[{"role":"model","parts":[{"functionCall":{"id":"call_1","name":"get_weather","args":{}}},{"functionCall":{"name":"get_time","args":{}}}]},{"role":"user","parts":[{"functionResponse":{"name":"get_time","response":{}}},{"functionResponse":{"id":"call_1","name":"get_weather","response":{}}}]}]}`
	var request dto.GeminiChatRequest
	require.NoError(t, common.UnmarshalJsonStr(input, &request))
	adapter := &Adaptor{}
	converted, err := adapter.ConvertGeminiRequest(nil, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "test"}}, &request)
	require.NoError(t, err)
	body, err := common.Marshal(converted)
	require.NoError(t, err)
	require.Equal(t, []string{"call_1", "call_2", "call_2", "call_1"}, []string{
		gjson.GetBytes(body, "messages.0.tool_calls.0.id").String(),
		gjson.GetBytes(body, "messages.0.tool_calls.1.id").String(),
		gjson.GetBytes(body, "messages.1.tool_call_id").String(),
		gjson.GetBytes(body, "messages.2.tool_call_id").String(),
	})
}

func TestResponsesStreamToGeminiEmitsOneCompleteToolCall(t *testing.T) {
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })
	body := strings.Join([]string{
		`data: {"type":"response.created","response":{"id":"resp_1","model":"gpt-test"}}`,
		`data: {"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"call_weather","name":"get_weather"}}`,
		`data: {"type":"response.function_call_arguments.delta","output_index":0,"delta":"{\"city\":\"Bei"}`,
		`data: {"type":"response.function_call_arguments.delta","output_index":0,"delta":"jing\"}"}`,
		`data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":10,"output_tokens":3,"total_tokens":13}}}`,
		`data: [DONE]`,
		``,
	}, "\n\n")
	c, recorder, resp, info := newResponsesChatTestContext(t, body, true)
	info.RelayFormat = types.RelayFormatGemini
	usage, err := OaiResponsesToChatStreamHandler(c, info, resp)
	require.Nil(t, err)
	require.Equal(t, 13, usage.TotalTokens)
	wire := recorder.Body.String()
	require.Equal(t, 1, strings.Count(wire, `"functionCall"`), wire)
	require.Contains(t, wire, `"id":"call_weather"`)
	require.Contains(t, wire, `"args":{"city":"Beijing"}`)
}
