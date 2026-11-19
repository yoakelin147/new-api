package claude

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	kitconvert "github.com/QuantumNous/new-api/relaykit/relayconvert"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/convmeta"
	kittypes "github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/service/relayconvert"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

type claudeResponsesState struct {
	Kit              *kitconvert.ResponseStreamState
	InitErr          error
	Hosted           *kitconvert.ClaudeHostedStreamBridge
	Meta             *convmeta.Values
	ID               string
	Blocks           map[int]map[string]any
	Arguments        map[int]string
	Sequence         int
	WantsStream      bool
	SawStop          bool
	SawReasoning     bool
	Final            json.RawMessage
	InputUsage       bool
	FinalOutputUsage bool
}

func newClaudeResponsesState(c *gin.Context, info *relaycommon.RelayInfo) *claudeResponsesState {
	id := helper.GetResponseID(c)
	kit, err := kitconvert.NewResponseStreamState(kittypes.RelayFormatClaude, kittypes.RelayFormatOpenAIResponses, kitconvert.ResponseStreamOptions{ID: id, Model: info.UpstreamModelName, EmitSequenceNumber: true})
	c.Set("claude_responses_id", id)
	return &claudeResponsesState{Kit: kit, InitErr: err, Hosted: kitconvert.NewClaudeHostedStreamBridge(), Meta: claudeResponsesMeta(c, info), ID: id, Blocks: map[int]map[string]any{}, Arguments: map[int]string{}, WantsStream: info.IsStream}
}

func (s *claudeResponsesState) observe(response *dto.ClaudeResponse, data string) error {
	if response.Type == "message_start" || response.Type == "message_delta" {
		usage, err := claudeUsageFields([]byte(data), response.Type == "message_start")
		if err != nil {
			return err
		}
		if usage["input_tokens"] != nil {
			s.InputUsage = true
		}
		if response.Type == "message_delta" && usage["output_tokens"] != nil {
			s.FinalOutputUsage = true
		}
	}
	if response.Type == "message_stop" {
		s.SawStop = true
		return nil
	}
	if !strings.HasPrefix(response.Type, "content_block_") {
		return nil
	}
	if response.Index == nil || *response.Index < 0 {
		return fmt.Errorf("Claude content block event is missing a valid index")
	}
	index := *response.Index
	if response.Type == "content_block_start" {
		var frame struct {
			Block map[string]any `json:"content_block"`
		}
		if err := common.UnmarshalJsonStr(data, &frame); err != nil {
			return err
		}
		if frame.Block == nil {
			return fmt.Errorf("Claude content block is missing")
		}
		s.Blocks[index] = frame.Block
	} else if response.Type == "content_block_delta" {
		block := s.Blocks[index]
		if block == nil || response.Delta == nil {
			return fmt.Errorf("Claude delta has no matching content block")
		}
		appendField := func(field string, value *string) {
			if value != nil {
				block[field] = common.Interface2String(block[field]) + *value
			}
		}
		switch response.Delta.Type {
		case "text_delta":
			appendField("text", response.Delta.Text)
		case "thinking_delta":
			appendField("thinking", response.Delta.Thinking)
		case "signature_delta":
			appendField("signature", response.Delta.Signature)
		case "input_json_delta":
			if response.Delta.PartialJson != nil {
				s.Arguments[index] += *response.Delta.PartialJson
			}
		}
	} else if response.Type == "content_block_stop" && s.Arguments[index] != "" {
		var input map[string]any
		if err := common.UnmarshalJsonStr(s.Arguments[index], &input); err != nil {
			return err
		}
		s.Blocks[index]["input"] = input
	}
	return nil
}

func (s *claudeResponsesState) encoded(model string) (string, error) {
	keys := make([]int, 0, len(s.Blocks))
	for index := range s.Blocks {
		keys = append(keys, index)
	}
	sort.Ints(keys)
	content := make([]json.RawMessage, 0, len(keys))
	for _, index := range keys {
		raw, err := common.Marshal(s.Blocks[index])
		if err != nil {
			return "", err
		}
		content = append(content, raw)
	}
	return relayconvert.EncodeClaudeAssistantContent(model, content)
}

func (s *claudeResponsesState) emit(c *gin.Context, payload map[string]any) error {
	if !s.WantsStream {
		return nil
	}
	payload["sequence_number"] = s.Sequence
	s.Sequence++
	c.Set("claude_responses_sequence", s.Sequence)
	data, err := common.Marshal(payload)
	if err != nil {
		return err
	}
	return helper.ResponseChunkData(c, dto.ResponsesStreamResponse{Type: common.Interface2String(payload["type"])}, string(data))
}

func (s *claudeResponsesState) write(c *gin.Context, info *relaycommon.RelayInfo, results []kitconvert.ResponseResult) error {
	for _, result := range results {
		for _, diagnostic := range result.Diagnostics {
			logger.LogWarn(c, "Responses/Messages stream conversion: "+diagnostic.Code+": "+diagnostic.Message)
		}
		var payload map[string]any
		if err := copyClaudeKitValue(result.Value, &payload); err != nil {
			return err
		}
		if nested, ok := payload["Payload"].(map[string]any); ok {
			payload = nested
		}
		kind := common.Interface2String(payload["type"])
		if item, ok := payload["item"].(map[string]any); ok && item["type"] == "reasoning" {
			s.SawReasoning = true
			if kind == "response.output_item.done" {
				encoded, err := s.encoded(info.UpstreamModelName)
				if err != nil {
					return err
				}
				if encoded != "" {
					item["encrypted_content"] = encoded
				}
			}
		}
		if kind == "response.completed" || kind == "response.incomplete" {
			response, ok := payload["response"].(map[string]any)
			if !ok {
				return fmt.Errorf("Responses terminal event is missing response")
			}
			encoded, err := s.encoded(info.UpstreamModelName)
			if err != nil {
				return err
			}
			if encoded != "" && !s.SawReasoning {
				output, _ := response["output"].([]any)
				item := map[string]any{"type": "reasoning", "id": common.Interface2String(response["id"]) + "_reasoning_0", "status": "completed", "summary": []any{}, "encrypted_content": encoded}
				for _, event := range []string{"response.output_item.added", "response.output_item.done"} {
					if err := s.emit(c, map[string]any{"type": event, "output_index": len(output), "item": item}); err != nil {
						return err
					}
				}
				s.SawReasoning = true
			}
			decorateClaudeKitResponse(response, encoded)
			if usage, ok := response["usage"].(map[string]any); ok {
				delete(usage, "billing_usage")
			}
			s.Final, err = common.Marshal(response)
			if err != nil {
				return err
			}
		}
		if err := s.emit(c, payload); err != nil {
			return err
		}
	}
	return nil
}

func handleClaudeResponsesChunk(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo, response *dto.ClaudeResponse, data string) *types.NewAPIError {
	state := claudeInfo.Responses
	if state.InitErr != nil {
		return types.NewError(state.InitErr, types.ErrorCodeBadResponseBody)
	}
	if err := state.observe(response, data); err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	FormatClaudeResponseInfo(response, nil, claudeInfo)
	if response.Type == "message_delta" {
		fields, err := claudeUsageFields([]byte(data), false)
		if err != nil {
			return types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		if fields["input_tokens"] != nil {
			claudeInfo.Usage.PromptTokens = response.Usage.InputTokens
		}
		if fields["output_tokens"] != nil {
			claudeInfo.Usage.CompletionTokens = response.Usage.OutputTokens
		}
		if info.DeepSeekToolUsage == nil && response.Usage != nil && response.Usage.ServerToolUse != nil {
			c.Set("claude_web_search_requests", response.Usage.ServerToolUse.WebSearchRequests)
		}
		if fields["cache_read_input_tokens"] != nil {
			claudeInfo.Usage.PromptTokensDetails.CachedTokens = response.Usage.CacheReadInputTokens
		}
		if fields["cache_creation_input_tokens"] != nil {
			claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens = response.Usage.CacheCreationInputTokens
			if response.Usage.CacheCreationInputTokens == 0 {
				claudeInfo.Usage.ClaudeCacheCreation5mTokens, claudeInfo.Usage.ClaudeCacheCreation1hTokens = 0, 0
			}
		}
		if nested, ok := fields["cache_creation"].(map[string]any); ok {
			if nested["ephemeral_5m_input_tokens"] != nil {
				claudeInfo.Usage.ClaudeCacheCreation5mTokens = response.Usage.GetCacheCreation5mTokens()
			}
			if nested["ephemeral_1h_input_tokens"] != nil {
				claudeInfo.Usage.ClaudeCacheCreation1hTokens = response.Usage.GetCacheCreation1hTokens()
			}
		}
	}
	if response.Type == "content_block_delta" && response.Delta != nil && (response.Delta.Type == "signature_delta" || response.Delta.Type == "input_json_delta" && response.Delta.PartialJson == nil) {
		return nil
	}
	var native kitdto.ClaudeResponse
	if err := common.UnmarshalJsonStr(data, &native); err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if err := normalizeClaudeHostedDirectCaller(&native); err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	hosted, handled, err := state.Hosted.Convert(&native, state.Kit)
	if err != nil {
		if block := state.Blocks[native.GetIndex()]; block != nil {
			if caller, ok := block["caller"].(map[string]any); ok && caller["type"] != nil {
				err = fmt.Errorf("%w (caller.type=%s)", err, common.Interface2String(caller["type"]))
			}
		}
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if handled {
		results := make([]kitconvert.ResponseResult, 0, len(hosted))
		for _, event := range hosted {
			results = append(results, kitconvert.ResponseResult{Value: event.Payload})
		}
		if err := state.write(c, info, results); err != nil {
			return types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		return nil
	}
	results, err := kitconvert.ConvertStreamResponseChunk(claudeKitContext(c), state.Meta, state.Kit, &native)
	if err == nil {
		err = state.write(c, info, results)
	}
	if err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	return nil
}

func finishClaudeResponsesStream(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo, resp *http.Response) *types.NewAPIError {
	state := claudeInfo.Responses
	if !state.SawStop {
		if c.Request.Context().Err() != nil {
			return nil
		}
		return types.NewError(fmt.Errorf("Claude stream ended without message_stop"), types.ErrorCodeBadResponseBody)
	}
	if !state.InputUsage || !state.FinalOutputUsage {
		return types.NewError(fmt.Errorf("Claude stream is missing token usage"), types.ErrorCodeBadResponseBody)
	}
	usage := buildOpenAIStyleUsageFromClaudeUsage(claudeInfo.Usage)
	var nativeUsage kitdto.Usage
	if err := copyClaudeKitValue(relayconvert.UsageFromChatUsage(&usage), &nativeUsage); err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	state.Kit.SetUsage(&nativeUsage)
	results, err := kitconvert.FinalizeStreamResponse(claudeKitContext(c), state.Meta, state.Kit)
	if err == nil {
		err = state.write(c, info, results)
	}
	if err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if !state.WantsStream {
		buffered := *resp
		buffered.Header = resp.Header.Clone()
		buffered.Header.Set("Content-Type", "application/json")
		service.IOCopyBytesGracefully(c, &buffered, state.Final)
	}
	return nil
}

func renderClaudeJSONAsResponsesStream(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo, resp *http.Response, raw []byte) *types.NewAPIError {
	var body map[string]any
	if err := common.Unmarshal(raw, &body); err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	claudeInfo.Responses = newClaudeResponsesState(c, info)
	process := func(frame map[string]any) *types.NewAPIError {
		data, err := common.Marshal(frame)
		if err != nil {
			return types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		var response dto.ClaudeResponse
		if err := common.Unmarshal(data, &response); err != nil {
			return types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		return handleClaudeResponsesChunk(c, info, claudeInfo, &response, string(data))
	}
	usage, _ := body["usage"].(map[string]any)
	startUsage := map[string]any{}
	for key, value := range usage {
		startUsage[key] = value
	}
	startUsage["output_tokens"] = 0
	if err := process(map[string]any{"type": "message_start", "message": map[string]any{"id": body["id"], "model": body["model"], "usage": startUsage}}); err != nil {
		return err
	}
	content, _ := body["content"].([]any)
	for index, value := range content {
		block, ok := value.(map[string]any)
		if !ok {
			return types.NewError(fmt.Errorf("invalid Claude content block"), types.ErrorCodeBadResponseBody)
		}
		start := map[string]any{}
		for key, value := range block {
			start[key] = value
		}
		var delta map[string]any
		switch block["type"] {
		case "tool_use":
			start["input"] = map[string]any{}
			input, err := common.Marshal(block["input"])
			if err != nil {
				return types.NewError(err, types.ErrorCodeBadResponseBody)
			}
			delta = map[string]any{"type": "input_json_delta", "partial_json": string(input)}
		case "text":
			start["text"] = ""
			delta = map[string]any{"type": "text_delta", "text": block["text"]}
		case "thinking":
			start["thinking"], start["signature"] = "", ""
			delta = map[string]any{"type": "thinking_delta", "thinking": block["thinking"]}
		}
		if err := process(map[string]any{"type": "content_block_start", "index": index, "content_block": start}); err != nil {
			return err
		}
		if delta != nil {
			if err := process(map[string]any{"type": "content_block_delta", "index": index, "delta": delta}); err != nil {
				return err
			}
		}
		if block["type"] == "thinking" && block["signature"] != nil {
			if err := process(map[string]any{"type": "content_block_delta", "index": index, "delta": map[string]any{"type": "signature_delta", "signature": block["signature"]}}); err != nil {
				return err
			}
		}
		if err := process(map[string]any{"type": "content_block_stop", "index": index}); err != nil {
			return err
		}
	}
	if err := process(map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": body["stop_reason"]}, "usage": usage}); err != nil {
		return err
	}
	if err := process(map[string]any{"type": "message_stop"}); err != nil {
		return err
	}
	return finishClaudeResponsesStream(c, info, claudeInfo, resp)
}
