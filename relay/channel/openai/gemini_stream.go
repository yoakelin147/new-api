package openai

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	kitconvert "github.com/QuantumNous/new-api/relaykit/relayconvert"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/convmeta"
	kittypes "github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

func handleGeminiFormat(c *gin.Context, data string, info *relaycommon.RelayInfo) error {
	if data == "" {
		return nil
	}
	var chunk kitdto.ChatCompletionsStreamResponse
	if err := common.UnmarshalJsonStr(data, &chunk); err != nil {
		return err
	}
	if info.ChatToGeminiStream == nil {
		state, err := kitconvert.NewResponseStreamState(kittypes.RelayFormatOpenAI, kittypes.RelayFormatGemini, kitconvert.ResponseStreamOptions{})
		if err != nil {
			return err
		}
		info.ChatToGeminiStream = state
	}
	meta := &convmeta.Values{EstimatePromptTokens: info.GetEstimatePromptTokens()}
	results, err := kitconvert.ConvertStreamResponseChunk(c.Request.Context(), meta, info.ChatToGeminiStream, &chunk)
	if err != nil {
		return err
	}
	return sendGeminiStreamResults(c, results)
}

func finalizeGeminiStream(c *gin.Context, info *relaycommon.RelayInfo, usage *dto.Usage) error {
	state := info.ChatToGeminiStream
	if state == nil {
		return nil
	}
	if usage != nil {
		// Keep settlement in our billing path, and pass the final usage to the downstream converter.
		encoded, err := common.Marshal(usage)
		if err != nil {
			return err
		}
		var finalUsage kitdto.Usage
		if err := common.Unmarshal(encoded, &finalUsage); err != nil {
			return err
		}
		state.SetUsage(&finalUsage)
	}
	meta := &convmeta.Values{EstimatePromptTokens: info.GetEstimatePromptTokens()}
	results, err := kitconvert.FinalizeStreamResponse(c.Request.Context(), meta, state)
	if err != nil {
		return err
	}
	return sendGeminiStreamResults(c, results)
}

func sendGeminiStreamResults(c *gin.Context, results []kitconvert.ResponseResult) error {
	for _, result := range results {
		if err := helper.ObjectData(c, result.Value); err != nil {
			return err
		}
	}
	return nil
}
