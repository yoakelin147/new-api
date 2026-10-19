package openai

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestDeepSeekCompatibilityOnlyUsesMappedOpenAIModel(t *testing.T) {
	for _, tc := range []struct {
		name, origin, upstream string
		channel                int
		enabled, want          bool
	}{
		{"disabled", "deepseek-v4-pro", "deepseek-v4-pro", 1, false, false},
		{"deepseek", "deepseek-v4-pro", "deepseek-v4-pro", 1, true, true},
		{"gpt unchanged", "gpt-5.5", "gpt-5.5", 1, true, false},
		{"claude unchanged", "claude-sonnet", "claude-sonnet", 1, true, false},
		{"mapped to gpt", "deepseek-v4-pro", "gpt-5.5", 1, true, false},
		{"mapped to deepseek", "provider-model", "deepseek-v4-pro", 1, true, true},
		{"other channel", "deepseek-v4-pro", "deepseek-v4-pro", constant.ChannelTypeAzure, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := &relaycommon.RelayInfo{OriginModelName: tc.origin, ChannelMeta: &relaycommon.ChannelMeta{ChannelType: tc.channel, UpstreamModelName: tc.upstream, ChannelSetting: dto.ChannelSettings{DeepSeekToolCompatibility: tc.enabled}}}
			adaptor := &Adaptor{}
			adaptor.Init(info)
			require.Equal(t, tc.want, info.DeepSeekToolUsage != nil)
			if !tc.want {
				request := &dto.GeneralOpenAIRequest{Model: tc.upstream, Messages: []dto.Message{{Role: "user", Content: "hello"}}, Temperature: common.GetPointer(0.3)}
				baselineInfo, cloneErr := common.DeepCopy(info)
				require.NoError(t, cloneErr)
				baselineInfo.ChannelSetting.DeepSeekToolCompatibility = false
				baselineRequest, cloneErr := common.DeepCopy(request)
				require.NoError(t, cloneErr)
				baselineAdaptor := &Adaptor{}
				baselineAdaptor.Init(baselineInfo)
				before, baselineErr := baselineAdaptor.ConvertOpenAIRequest(nil, baselineInfo, baselineRequest)
				require.NoError(t, baselineErr)
				converted, err := adaptor.ConvertOpenAIRequest(nil, info, request)
				require.NoError(t, err)
				require.Equal(t, before, converted)
			}
		})
	}
}

func TestDeepSeekHostedSearchRequiresNativeResponses(t *testing.T) {
	settings := model_setting.GetGlobalSettings()
	old := settings.ResponsesToChatCompletionsPolicy
	settings.ResponsesToChatCompletionsPolicy = model_setting.ChatCompletionsToResponsesPolicy{Enabled: true, AllChannels: true, ModelPatterns: []string{".*"}}
	t.Cleanup(func() { settings.ResponsesToChatCompletionsPolicy = old })
	info := &relaycommon.RelayInfo{OriginModelName: "deepseek-v4-pro", RelayMode: relayconstant.RelayModeResponses, ChannelMeta: &relaycommon.ChannelMeta{ChannelType: 1, UpstreamModelName: "deepseek-v4-pro", ChannelSetting: dto.ChannelSettings{DeepSeekToolCompatibility: true}}}
	adaptor := &Adaptor{}
	adaptor.Init(info)
	_, err := adaptor.ConvertOpenAIResponsesRequest(nil, info, dto.OpenAIResponsesRequest{Model: "deepseek-v4-pro", Tools: []byte(`[{"type":"web_search"}]`)})
	apiErr, ok := err.(*types.NewAPIError)
	require.True(t, ok)
	require.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
}

func TestDeepSeekToolsRecordedBeforeResponsesConversion(t *testing.T) {
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = old })
	output := `[{"id":"search1","type":"web_search_call","status":"completed","action":{"type":"search"}},{"id":"fetch1","type":"web_search_call","status":"completed","action":{"type":"open_page"}},{"id":"failed","type":"web_search_call","status":"failed"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"hello"}]}]`
	response := `{"id":"r1","object":"response","model":"deepseek-v4-pro","output":` + output + `,"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}`
	stream := `data: {"type":"response.output_item.done","output_index":0,"item":{"id":"search1","type":"web_search_call","status":"completed","action":{"type":"search"}}}` + "\n\n"
	stream += `data: {"type":"response.output_item.done","output_index":0,"item":{"id":"search1","type":"web_search_call","status":"completed","action":{"type":"search"}}}` + "\n\n"
	stream += `data: {"type":"response.output_text.delta","delta":"hello"}` + "\n\n"
	stream += `data: {"type":"response.completed","response":` + response + `}` + "\n\n"
	for _, tc := range []struct {
		name, body string
		handler    func(*gin.Context, *relaycommon.RelayInfo, *http.Response) (*dto.Usage, *types.NewAPIError)
	}{
		{"native json", response, OaiResponsesHandler},
		{"native stream", stream, OaiResponsesStreamHandler},
		{"chat json", response, OaiResponsesToChatHandler},
		{"chat buffered", stream, OaiResponsesToChatBufferedStreamHandler},
		{"chat stream", stream, OaiResponsesToChatStreamHandler},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, writer, resp, info := newResponsesChatTestContext(t, tc.body, strings.Contains(tc.name, "stream"))
			info.ChannelType = 1
			info.UpstreamModelName = "deepseek-v4-pro"
			info.ChannelSetting.DeepSeekToolCompatibility = true
			info.ResponsesUsageInfo = &relaycommon.ResponsesUsageInfo{BuiltInTools: map[string]*relaycommon.BuildInToolInfo{dto.BuildInToolWebSearchPreview: {}}}
			(&Adaptor{}).Init(info)
			usage, apiErr := tc.handler(c, info, resp)
			require.Nil(t, apiErr)
			require.Equal(t, 15, usage.TotalTokens)
			require.Equal(t, map[string]int{"deepseek_search": 1, "deepseek_fetch": 1}, info.DeepSeekToolCalls)
			require.Equal(t, 0, info.BuiltInTools[dto.BuildInToolWebSearchPreview].CallCount)
			require.Contains(t, writer.Body.String(), "hello")
		})
	}
}

func TestDeepSeekToolStateClearedOnChannelRetry(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	info := &relaycommon.RelayInfo{}
	info.EnableDeepSeekTools()
	info.DeepSeekToolCalls["deepseek_search"] = 2
	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeOpenAI)
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "gpt-5.5")
	common.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{DeepSeekToolCompatibility: true})
	info.InitChannelMeta(c)
	(&Adaptor{}).Init(info)
	require.Nil(t, info.DeepSeekToolUsage)
	require.Nil(t, info.DeepSeekToolCalls)
}
