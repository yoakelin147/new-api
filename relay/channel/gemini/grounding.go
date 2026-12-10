package gemini

import (
	"strings"

	"github.com/QuantumNous/new-api/dto"
)

// Count a cumulative set across candidates and stream chunks, as in upstream RC52.
type geminiGroundingCounter struct {
	queries map[string]struct{}
}

func (g *geminiGroundingCounter) observe(response *dto.GeminiChatResponse) int {
	for _, candidate := range response.Candidates {
		metadata := candidate.GroundingMetadata
		if metadata == nil {
			continue
		}
		for _, queries := range [2][]string{metadata.WebSearchQueries, metadata.ImageSearchQueries} {
			for _, query := range queries {
				if len(g.queries) >= maxGeminiSearchQueries {
					return maxGeminiSearchQueries
				}
				if query = strings.TrimSpace(query); query != "" {
					if g.queries == nil {
						g.queries = make(map[string]struct{})
					}
					g.queries[query] = struct{}{}
				}
			}
		}
	}
	return len(g.queries)
}

const maxGeminiSearchQueries = 10_000
