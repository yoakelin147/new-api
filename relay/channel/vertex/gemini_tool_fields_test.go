package vertex

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/relay/channel/gemini"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestNativeGeminiToolFieldsFollowRC52ChannelPolicy(t *testing.T) {
	const conversation = `{"contents":[{"role":"model","parts":[{"thoughtSignature":"thought-proof","functionCall":{"id":"call_weather","name":"get_weather","args":{"city":"Beijing"},"partialArgs":[{"jsonPath":"$.city","stringValue":"","willContinue":false}],"willContinue":false}}]},{"role":"user","parts":[{"functionResponse":{"id":"call_weather","name":"get_weather","response":{"temp":20}}}]}],"toolConfig":{"functionCallingConfig":{"mode":"AUTO","streamFunctionCallArguments":false}}}`
	input := conversation[:len(conversation)-1] + `,"requests":[` + conversation + `]}`
	type converter interface {
		ConvertGeminiRequest(*gin.Context, *relaycommon.RelayInfo, *dto.GeminiChatRequest) (any, error)
	}
	settings := model_setting.GetGeminiSettings()
	original := settings.RemoveFunctionResponseIdEnabled
	t.Cleanup(func() { settings.RemoveFunctionResponseIdEnabled = original })
	for _, tc := range []struct {
		name      string
		adapter   converter
		removeIDs bool
		wantIDs   bool
	}{
		{"Gemini keeps IDs even when the setting is on", &gemini.Adaptor{}, true, true},
		{"Vertex strips both IDs when the setting is on", &Adaptor{}, true, false},
		{"Vertex keeps both IDs when the setting is off", &Adaptor{}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings.RemoveFunctionResponseIdEnabled = tc.removeIDs
			var request dto.GeminiChatRequest
			require.NoError(t, common.UnmarshalJsonStr(input, &request))
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			out, err := tc.adapter.ConvertGeminiRequest(c, &relaycommon.RelayInfo{}, &request)
			require.NoError(t, err)
			body, err := common.Marshal(out)
			require.NoError(t, err)
			for _, prefix := range []string{"", "requests.0."} {
				get := func(path string) gjson.Result { return gjson.GetBytes(body, prefix+path) }
				require.Equal(t, `false`, get("toolConfig.functionCallingConfig.streamFunctionCallArguments").Raw)
				require.Equal(t, `false`, get("contents.0.parts.0.functionCall.willContinue").Raw)
				require.Equal(t, `[{"jsonPath":"$.city","stringValue":"","willContinue":false}]`, get("contents.0.parts.0.functionCall.partialArgs").Raw)
				require.Equal(t, `thought-proof`, get("contents.0.parts.0.thoughtSignature").String())
				require.Equal(t, `get_weather`, get("contents.1.parts.0.functionResponse.name").String())
				for _, path := range []string{"contents.0.parts.0.functionCall.id", "contents.1.parts.0.functionResponse.id"} {
					if tc.wantIDs {
						require.Equal(t, "call_weather", get(path).String(), path)
					} else {
						require.False(t, get(path).Exists(), path)
					}
				}
			}
		})
	}
}

func TestVertexChatHistoryStripsOnlyToolIDsByDefault(t *testing.T) {
	const input = `{"model":"gemini-test","messages":[{"role":"assistant","tool_calls":[{"type":"function","id":"call_weather","function":{"name":"get_weather","arguments":"{}"}}]},{"role":"tool","tool_call_id":"call_weather","content":"{}"}]}`
	settings := model_setting.GetGeminiSettings()
	original := settings.RemoveFunctionResponseIdEnabled
	t.Cleanup(func() { settings.RemoveFunctionResponseIdEnabled = original })
	for _, strip := range []bool{true, false} {
		settings.RemoveFunctionResponseIdEnabled = strip
		var request dto.GeneralOpenAIRequest
		require.NoError(t, common.UnmarshalJsonStr(input, &request))
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: request.Model}}
		out, err := (&Adaptor{RequestMode: RequestModeGemini}).ConvertOpenAIRequest(c, info, &request)
		require.NoError(t, err)
		body, err := common.Marshal(out)
		require.NoError(t, err)
		for _, path := range []string{"contents.0.parts.0.functionCall", "contents.1.parts.0.functionResponse"} {
			require.Equal(t, "get_weather", gjson.GetBytes(body, path+".name").String(), string(body))
			id := gjson.GetBytes(body, path+".id")
			if strip {
				require.False(t, id.Exists(), string(body))
			} else {
				require.Equal(t, "call_weather", id.String(), string(body))
			}
		}
	}
}
