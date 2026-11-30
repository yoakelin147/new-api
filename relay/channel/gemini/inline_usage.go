package gemini

import (
	"math"
	"mime"
	"strconv"
	"strings"

	"github.com/MoeForge/moego/base64"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
)

// Keep duration across chunks before rounding so short PCM chunks are not lost.
type geminiInlineOutput struct {
	images       int
	audioSeconds float64
}

func (o *geminiInlineOutput) observe(response *dto.GeminiChatResponse) {
	for _, candidate := range response.Candidates {
		for _, part := range candidate.Content.Parts {
			data := part.InlineData
			if data == nil || data.Data == "" {
				continue
			}
			mediaType, params, err := mime.ParseMediaType(data.MimeType)
			if err != nil {
				continue
			}
			if strings.HasPrefix(mediaType, "image/") {
				o.images++
				continue
			}
			if mediaType != "audio/l16" && mediaType != "audio/pcm" {
				continue
			}
			rate, err := strconv.Atoi(params["rate"])
			if err != nil || rate < 8000 || rate > 192000 {
				continue
			}
			channels := 1
			if value, ok := params["channels"]; ok {
				channels, err = strconv.Atoi(value)
				if err != nil || channels < 1 || channels > 8 {
					continue
				}
			}
			decoded, err := base64.StdEncoding.ValidateString(data.Data)
			frameBytes := channels * 2
			if err == nil && decoded%frameBytes == 0 {
				o.audioSeconds += float64(decoded) / float64(rate*frameBytes)
			}
		}
	}
}

func (o geminiInlineOutput) fillZeroCompletion(usage *dto.Usage) {
	if usage.CompletionTokens > 0 {
		return
	}
	audio := common.QuotaFromFloat(math.Ceil(o.audioSeconds * 25))
	completion := common.QuotaFromFloat(float64(o.images)*1400 + float64(audio))
	if completion == 0 {
		return
	}
	usage.CompletionTokens = completion
	usage.CompletionTokenDetails.AudioTokens = min(audio, completion)
	usage.TotalTokens = common.QuotaFromFloat(float64(usage.PromptTokens) + float64(completion))
}

func buildUsageFromGeminiResponse(response *dto.GeminiChatResponse, promptEstimate int) dto.Usage {
	usage := buildUsageFromGeminiMetadata(response.UsageMetadata, promptEstimate)
	if usage.CompletionTokens <= 0 {
		var output geminiInlineOutput
		output.observe(response)
		output.fillZeroCompletion(&usage)
	}
	return usage
}
