package gemini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGeminiPartialFunctionArgumentsAcrossRelayFormats(t *testing.T) {
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })
	const first = `{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"id":"call_weather","name":"get_weather","partialArgs":[{"jsonPath":"$.city","stringValue":"Bei"}],"willContinue":true}}]}}]}`
	const last = `{"candidates":[{"finishReason":"STOP","content":{"role":"model","parts":[{"functionCall":{"partialArgs":[{"jsonPath":"$.city","stringValue":"jing"}],"willContinue":false}}]}}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":3,"totalTokenCount":13,"cachedContentTokenCount":2}}`
	for _, tc := range []struct {
		format  types.RelayFormat
		handler func(*gin.Context, *relaycommon.RelayInfo, *http.Response) (*dto.Usage, *types.NewAPIError)
	}{
		{types.RelayFormatGemini, GeminiTextGenerationStreamHandler},
		{types.RelayFormatOpenAI, GeminiChatStreamHandler},
		{types.RelayFormatOpenAIResponses, GeminiResponsesStreamHandler},
	} {
		t.Run(string(tc.format), func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
			info := &relaycommon.RelayInfo{RelayFormat: tc.format, IsStream: true, DisablePing: true, ShouldIncludeUsage: true, ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-test"}}
			resp := &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("data: " + first + "\n\ndata: " + last + "\n\n")), Header: http.Header{}}
			usage, apiErr := tc.handler(c, info, resp)
			require.Nil(t, apiErr)
			require.Equal(t, 2, usage.PromptTokensDetails.CachedTokens)
			body := recorder.Body.String()
			if tc.format == types.RelayFormatGemini {
				require.Contains(t, body, first)
				require.Contains(t, body, last)
				return
			}
			var calls []string
			var arguments strings.Builder
			for _, line := range strings.Split(body, "\n") {
				data, ok := strings.CutPrefix(line, "data: ")
				if !ok {
					continue
				}
				if tc.format == types.RelayFormatOpenAI {
					for _, tool := range gjson.Get(data, "choices.0.delta.tool_calls").Array() {
						if id := tool.Get("id").String(); id != "" {
							calls = append(calls, id)
						}
						arguments.WriteString(tool.Get("function.arguments").String())
					}
				} else {
					switch gjson.Get(data, "type").String() {
					case "response.output_item.added":
						if id := gjson.Get(data, "item.call_id").String(); id != "" {
							calls = append(calls, id)
						}
					case "response.function_call_arguments.delta":
						arguments.WriteString(gjson.Get(data, "delta").String())
					}
				}
			}
			require.Equal(t, []string{"call_weather"}, calls, body)
			require.JSONEq(t, `{"city":"Beijing"}`, arguments.String(), body)
		})
	}
}

func TestGeminiToolStreamRejectsIncompleteCallAtEnd(t *testing.T) {
	more := true
	chunk := &dto.GeminiChatResponse{Candidates: []dto.GeminiChatCandidate{{
		Index: 1,
		Content: dto.GeminiChatContent{Parts: []dto.GeminiPart{{
			FunctionCall: &dto.FunctionCall{ID: "call_weather", FunctionName: "get_weather", WillContinue: &more},
		}}},
	}}}
	var tools geminiToolStream
	require.NoError(t, tools.prepare(t.Context(), chunk))
	require.Empty(t, chunk.Candidates[0].Content.Parts)
	require.ErrorContains(t, tools.finalize(t.Context()), "incomplete function call")
	stop := "STOP"
	chunk.Candidates[0].FinishReason = &stop
	require.ErrorContains(t, tools.prepare(t.Context(), chunk), "finished with incomplete function arguments")
}
