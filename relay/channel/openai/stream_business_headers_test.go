package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiStreamHandlersPreserveBusinessHeadersAndUsage(t *testing.T) {
	previousTimeout := constant.StreamingTimeout
	previousGeneral := *operation_setting.GetGeneralSetting()
	constant.StreamingTimeout = 30
	operation_setting.GetGeneralSetting().PingIntervalEnabled = false
	t.Cleanup(func() {
		constant.StreamingTimeout = previousTimeout
		*operation_setting.GetGeneralSetting() = previousGeneral
	})
	chatBody := "data: " + `{"id":"chat-test","model":"kimi-k3.1-pro","choices":[{"index":0,"delta":{"content":"ok"},"finish_reason":null}]}` + "\n\n" +
		"data: " + `{"id":"chat-test","model":"kimi-k3.1-pro","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12}}` + "\n\n" +
		"data: [DONE]\n\n"
	responsesBody := "data: " + `{"type":"response.output_text.delta","delta":"ok"}` + "\n\n" +
		"data: " + `{"type":"response.completed","response":{"usage":{"input_tokens":10,"output_tokens":2,"total_tokens":12}}}` + "\n\n"
	for _, protocol := range []types.RelayFormat{types.RelayFormatOpenAI, types.RelayFormatClaude, types.RelayFormatOpenAIResponses} {
		t.Run(string(protocol), func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
			c.Header(common.RequestIdKey, "local-id")
			c.Header("Access-Control-Expose-Headers", "Existing-Header, X-Oneapi-Request-Id")
			body := chatBody
			if protocol == types.RelayFormatOpenAIResponses {
				body = responsesBody
			}
			resp := &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}
			for k, v := range map[string]string{
				"Msh-Usage-Cache-Write-Tokens-5m": "700",
				"Msh-Usage-Cache-Write-Tokens-1h": "0",
				"Msh-Trace-Mode":                  "implicit",
				"Msh-Uid":                         "fixture-user",
				"X-Request-Id":                    "upstream-origin-id",
				common.RequestIdKey:               "upstream-gateway-id",
				"Content-Type":                    "application/json",
				"Content-Length":                  "9999",
				"Content-Encoding":                "gzip",
			} {
				resp.Header.Set(k, v)
			}
			info := &relaycommon.RelayInfo{
				RelayFormat: protocol, FinalRequestRelayFormat: types.RelayFormatOpenAI,
				IsStream: true, DisablePing: true, ShouldIncludeUsage: true,
				ChannelMeta:       &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeMoonshot, UpstreamModelName: "kimi-k3.1-pro"},
				ClaudeConvertInfo: &relaycommon.ClaudeConvertInfo{},
			}
			if protocol == types.RelayFormatOpenAIResponses {
				usage, err := OaiResponsesStreamHandler(c, info, resp)
				require.Nil(t, err)
				require.Equal(t, 10, usage.PromptTokens)
				require.Equal(t, 2, usage.CompletionTokens)
				require.Contains(t, recorder.Body.String(), "response.completed")
			} else {
				usage, err := OaiStreamHandler(c, info, resp)
				require.Nil(t, err)
				require.Equal(t, 10, usage.PromptTokens)
				require.Equal(t, 2, usage.CompletionTokens)
				if protocol == types.RelayFormatClaude {
					require.Contains(t, recorder.Body.String(), "message_stop")
				} else {
					require.Contains(t, recorder.Body.String(), "[DONE]")
				}
			}
			headers := recorder.Result().Header
			require.Equal(t, "700", headers.Get("Msh-Usage-Cache-Write-Tokens-5m"))
			require.Equal(t, "0", headers.Get("Msh-Usage-Cache-Write-Tokens-1h"))
			require.Equal(t, "implicit", headers.Get("Msh-Trace-Mode"))
			require.Equal(t, "fixture-user", headers.Get("Msh-Uid"))
			require.Equal(t, "upstream-origin-id", headers.Get("X-Request-Id"))
			require.Equal(t, "local-id", headers.Get(common.RequestIdKey))
			require.Equal(t, "upstream-gateway-id", c.GetString(common.UpstreamRequestIdKey))
			require.Equal(t, "text/event-stream", headers.Get("Content-Type"))
			require.Empty(t, headers.Get("Content-Length"))
			require.Empty(t, headers.Get("Content-Encoding"))
			require.Contains(t, headers.Get("Access-Control-Expose-Headers"), "Existing-Header")
			require.Contains(t, headers.Get("Access-Control-Expose-Headers"), "Msh-Usage-Cache-Write-Tokens-1h")
		})
	}
}
