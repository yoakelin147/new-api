package gemini

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/QuantumNous/new-api/dto"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	kitconvert "github.com/QuantumNous/new-api/relaykit/relayconvert"
	kittypes "github.com/QuantumNous/new-api/relaykit/types"
)

// Only assemble streamed function arguments with relaykit. The existing
// renderer retains text, images, reasoning, and usage handling for other parts.
// Native Gemini responses bypass this bridge and keep their original SSE frames.
type geminiToolStream struct {
	state   *kitconvert.ResponseStreamState
	pending map[int64]bool
}

func (s *geminiToolStream) prepare(ctx context.Context, response *dto.GeminiChatResponse) error {
	for i := range response.Candidates {
		candidate := &response.Candidates[i]
		parts := candidate.Content.Parts[:0]
		for _, part := range candidate.Content.Parts {
			call := part.FunctionCall
			if call == nil || (len(call.PartialArgs) == 0 && (call.WillContinue == nil || !*call.WillContinue) && !s.pending[candidate.Index]) {
				parts = append(parts, part)
				continue
			}
			if s.state == nil {
				state, err := kitconvert.NewResponseStreamState(kittypes.RelayFormatGemini, kittypes.RelayFormatOpenAI, kitconvert.ResponseStreamOptions{})
				if err != nil {
					return err
				}
				s.state = state
				s.pending = make(map[int64]bool)
			}
			results, err := kitconvert.ConvertStreamResponseChunk(ctx, nil, s.state, &kitdto.GeminiChatResponse{
				Candidates: []kitdto.GeminiChatCandidate{{
					Index:   candidate.Index,
					Content: kitdto.GeminiChatContent{Parts: []kitdto.GeminiPart{{FunctionCall: call}}},
				}},
			})
			if err != nil {
				return err
			}
			if call.WillContinue != nil && *call.WillContinue {
				s.pending[candidate.Index] = true
				continue
			}
			delete(s.pending, candidate.Index)
			for _, result := range results {
				chunk, ok := result.Value.(*kitdto.ChatCompletionsStreamResponse)
				if !ok {
					return fmt.Errorf("expected Chat Completions stream chunk, got %T", result.Value)
				}
				for _, choice := range chunk.Choices {
					for _, tool := range choice.Delta.ToolCalls {
						completed := part
						completed.FunctionCall = &dto.FunctionCall{ID: tool.ID, FunctionName: tool.Function.Name, Arguments: json.RawMessage(tool.Function.Arguments)}
						parts = append(parts, completed)
					}
				}
			}
		}
		candidate.Content.Parts = parts
		if s.pending[candidate.Index] && candidate.FinishReason != nil && *candidate.FinishReason != "" {
			return fmt.Errorf("Gemini candidate %d finished with incomplete function arguments", candidate.Index)
		}
	}
	return nil
}

func (s *geminiToolStream) finalize(ctx context.Context) error {
	if len(s.pending) == 0 {
		return nil
	}
	_, err := kitconvert.FinalizeStreamResponse(ctx, nil, s.state)
	return err
}
