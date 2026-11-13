package moonshot

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/service/relayconvert"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestKimiCacheSamplesParametersSurviveProtocolConversion(t *testing.T) {
	for _, ttl := range []string{"5m", "1h"} {
		t.Run(ttl, func(t *testing.T) {
			options, err := common.Marshal(map[string]string{"mode": "implicit", "ttl": ttl})
			require.NoError(t, err)
			var chat dto.GeneralOpenAIRequest
			body := `{"model":"kimi-k3.1-pro","messages":[{"role":"user","content":"fixture"}],"prompt_cache_key":"fixture-key","prompt_cache_options":` + string(options) + `}`
			require.NoError(t, common.UnmarshalJsonStr(body, &chat))
			encoded, err := common.Marshal(chat)
			require.NoError(t, err)
			require.Contains(t, string(encoded), `"prompt_cache_options":`+string(options))
			converted, err := relayconvert.ResponsesRequestToChatCompletionsRequest(&dto.OpenAIResponsesRequest{Model: "kimi-k3.1-pro", Input: []byte(`"fixture"`), PromptCacheOptions: options})
			require.NoError(t, err)
			require.JSONEq(t, string(options), string(converted.PromptCacheOptions))
			reversed, err := relayconvert.ChatCompletionsRequestToResponsesRequest(&chat)
			require.NoError(t, err)
			require.JSONEq(t, string(options), string(reversed.PromptCacheOptions))
			require.Equal(t, `"fixture-key"`, string(reversed.PromptCacheKey))
			control, _ := common.Marshal(map[string]string{"type": "ephemeral", "ttl": ttl})
			target := &dto.GeneralOpenAIRequest{}
			require.NoError(t, applyKimiCacheControl(&dto.ClaudeRequest{CacheControl: control}, target))
			require.JSONEq(t, string(options), string(target.PromptCacheOptions))
		})
	}
	target := &dto.GeneralOpenAIRequest{}
	require.NoError(t, applyKimiCacheControl(&dto.ClaudeRequest{}, target))
	require.Empty(t, target.PromptCacheOptions)
	require.Error(t, applyKimiCacheControl(&dto.ClaudeRequest{CacheControl: []byte(`{"type":"ephemeral","ttl":"2h"}`)}, target))
}
