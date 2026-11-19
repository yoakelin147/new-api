package relay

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
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestResponsesMessagesOutboundPolicyAndIsolation(t *testing.T) {
	settings := model_setting.GetGlobalSettings()
	previous := *settings
	t.Cleanup(func() { *settings = previous })
	settings.PassThroughRequestEnabled = false
	settings.ResponsesToMessagesPolicy = model_setting.ChatCompletionsToResponsesPolicy{Enabled: true, ChannelIDs: []int{24}, ModelPatterns: []string{" ^claude-.*$ "}}
	settings.ResponsesToChatCompletionsPolicy = model_setting.ChatCompletionsToResponsesPolicy{Enabled: true, AllChannels: true, ModelPatterns: []string{"^claude-.*$"}}
	for _, sample := range []struct {
		name     string
		id, kind int
		model    string
		pass     bool
		path     string
	}{
		{"openai", 24, 1, "claude-opus-5-5", false, "/v1/messages"},
		{"anthropic", 24, 14, "claude-opus-5-5", false, "/v1/messages"},
		{"other-channel", 25, 1, "claude-opus-5-5", false, "/v1/chat/completions"},
		{"other-model", 24, 1, "gpt-6-sol", false, "/v1/responses"},
		{"passthrough", 24, 1, "claude-opus-5-5", true, "/v1/responses"},
	} {
		t.Run(sample.name, func(t *testing.T) {
			var captured, path, key, version string
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				captured = string(raw)
				path = r.URL.Path
				key = r.Header.Get("x-api-key")
				version = r.Header.Get("anthropic-version")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(400)
				_, _ = io.WriteString(w, `{"error":{"type":"invalid_request_error","message":"mock boundary"}}`)
			}))
			defer upstream.Close()
			body := `{"model":"` + sample.model + `","input":"hello","reasoning":{"effort":"high"},"max_output_tokens":100,"stream":false}`
			if sample.path == "/v1/messages" {
				body = strings.TrimSuffix(body, "}") + `,"tools":[{"type":"namespace","name":"functions","description":"Codex tools","tools":[{"type":"function","name":"exec_command","parameters":{"type":"object","properties":{"cmd":{"type":"string"}}}}]},{"type":"namespace","name":"crm","description":"CRM tools","tools":[{"type":"function","name":"lookup"}]},{"type":"web_search","external_web_access":false}]}`
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/responses", strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			common.SetContextKey(c, constant.ContextKeyChannelType, sample.kind)
			common.SetContextKey(c, constant.ContextKeyChannelId, sample.id)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
			common.SetContextKey(c, constant.ContextKeyChannelKey, "fixture-upstream-key")
			common.SetContextKey(c, constant.ContextKeyOriginalModel, sample.model)
			common.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{PassThroughBodyEnabled: sample.pass})
			request, err := helper.GetAndValidateResponsesRequest(c)
			require.NoError(t, err)
			info := relaycommon.GenRelayInfoResponses(c, request)
			info.RequestConversionChain = []types.RelayFormat{types.RelayFormatOpenAIResponses, types.RelayFormatClaude}
			info.FinalRequestRelayFormat = types.RelayFormatClaude
			info.RequestURLPath = "/v1/messages"
			c.Set("responses_via_messages", true)
			apiErr := ResponsesHelper(c, info)
			require.NotNil(t, apiErr)
			require.Contains(t, apiErr.Error(), "mock boundary")
			require.Equal(t, sample.path, path)
			if sample.path == "/v1/messages" {
				require.Equal(t, "adaptive", gjson.Get(captured, "thinking.type").String())
				require.Equal(t, "high", gjson.Get(captured, "output_config.effort").String())
				require.False(t, gjson.Get(captured, "thinking.budget_tokens").Exists())
				require.Equal(t, "hello", gjson.Get(captured, "messages.0.content.0.text").String())
				require.Equal(t, "exec_command", gjson.Get(captured, "tools.0.name").String())
				require.Equal(t, "crm__lookup", gjson.Get(captured, "tools.1.name").String())
				require.Equal(t, "web_search_20250305", gjson.Get(captured, "tools.2.type").String())
				require.Equal(t, "fixture-upstream-key", key)
				require.Equal(t, "2023-06-01", version)
				require.Equal(t, types.RelayFormat(types.RelayFormatClaude), info.GetFinalRequestRelayFormat())
			} else {
				require.False(t, c.GetBool("responses_via_messages"))
				require.NotEqual(t, types.RelayFormat(types.RelayFormatClaude), info.GetFinalRequestRelayFormat())
			}
			common.CleanupBodyStorage(c)
		})
	}
}
