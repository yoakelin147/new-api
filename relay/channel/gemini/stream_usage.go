package gemini

import (
	"github.com/QuantumNous/new-api/dto"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/samber/lo"
)

// Reuse relaykit's cumulative merge without decoding its billing sidecar from the wire.
func mergeGeminiStreamUsage(current *kitdto.GeminiUsageMetadata, incoming dto.GeminiUsageMetadata) *kitdto.GeminiUsageMetadata {
	convertDetail := func(detail dto.GeminiPromptTokensDetails, _ int) kitdto.GeminiPromptTokensDetails {
		return kitdto.GeminiPromptTokensDetails(detail)
	}
	metadata := kitdto.GeminiUsageMetadata{
		PromptTokenCount:           incoming.PromptTokenCount,
		ToolUsePromptTokenCount:    incoming.ToolUsePromptTokenCount,
		CandidatesTokenCount:       incoming.CandidatesTokenCount,
		TotalTokenCount:            incoming.TotalTokenCount,
		ThoughtsTokenCount:         incoming.ThoughtsTokenCount,
		CachedContentTokenCount:    incoming.CachedContentTokenCount,
		PromptTokensDetails:        lo.Map(incoming.PromptTokensDetails, convertDetail),
		ToolUsePromptTokensDetails: lo.Map(incoming.ToolUsePromptTokensDetails, convertDetail),
		CandidatesTokensDetails:    lo.Map(incoming.CandidatesTokensDetails, convertDetail),
	}
	if !kitdto.HasGeminiUsageMetadataTokens(&metadata) {
		return current
	}
	return kitdto.MergeGeminiUsageMetadataNonZero(current, &metadata)
}

func buildGeminiStreamUsage(metadata *kitdto.GeminiUsageMetadata, fallbackPromptTokens int) dto.Usage {
	convertDetail := func(detail kitdto.GeminiPromptTokensDetails, _ int) dto.GeminiPromptTokensDetails {
		return dto.GeminiPromptTokensDetails(detail)
	}
	return buildUsageFromGeminiMetadata(dto.GeminiUsageMetadata{
		PromptTokenCount:           metadata.PromptTokenCount,
		ToolUsePromptTokenCount:    metadata.ToolUsePromptTokenCount,
		CandidatesTokenCount:       metadata.CandidatesTokenCount,
		TotalTokenCount:            metadata.TotalTokenCount,
		ThoughtsTokenCount:         metadata.ThoughtsTokenCount,
		CachedContentTokenCount:    metadata.CachedContentTokenCount,
		PromptTokensDetails:        lo.Map(metadata.PromptTokensDetails, convertDetail),
		ToolUsePromptTokensDetails: lo.Map(metadata.ToolUsePromptTokensDetails, convertDetail),
		CandidatesTokensDetails:    lo.Map(metadata.CandidatesTokensDetails, convertDetail),
	}, fallbackPromptTokens)
}
