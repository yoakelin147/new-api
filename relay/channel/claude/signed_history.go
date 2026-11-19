package claude

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/service/relayconvert"
)

type claudeVisibleContent struct {
	Text  string
	Tools []map[string]any
}

func visibleClaudeContent(raw []byte) (claudeVisibleContent, error) {
	var result claudeVisibleContent
	if common.GetJsonType(raw) == "string" {
		return result, common.Unmarshal(raw, &result.Text)
	}
	var blocks []map[string]any
	if err := common.Unmarshal(raw, &blocks); err != nil {
		return result, err
	}
	for _, block := range blocks {
		switch block["type"] {
		case "text":
			if text, ok := block["text"].(string); ok {
				result.Text += text
			}
		case "tool_use", "mcp_tool_use":
			result.Tools = append(result.Tools, map[string]any{"id": block["id"], "name": block["name"], "input": block["input"]})
		}
	}
	return result, nil
}

func restoreResponsesSignedHistory(input json.RawMessage, model string, target *dto.ClaudeRequest) error {
	if common.GetJsonType(input) != "array" {
		return nil
	}
	var items []map[string]any
	if err := common.Unmarshal(input, &items); err != nil {
		return err
	}
	cursor, userTurns := 0, 0
	lastRole := ""
	for _, item := range items {
		if item["type"] != "reasoning" {
			role, _ := item["role"].(string)
			if item["type"] == "function_call_output" || item["type"] == "custom_tool_call_output" {
				if lastRole != "user" {
					userTurns++
				}
				lastRole = "user"
			} else if role == "user" || role == "" && (item["type"] == nil || item["type"] == "message") {
				userTurns++
				lastRole = "user"
			} else if role == "assistant" || item["type"] == "function_call" || item["type"] == "custom_tool_call" {
				lastRole = "assistant"
			}
			continue
		}
		original, err := relayconvert.DecodeClaudeAssistantContent(common.Interface2String(item["encrypted_content"]), model)
		if err != nil {
			return err
		}
		if len(original) == 0 {
			continue
		}
		expected, err := visibleClaudeContent(original)
		if err != nil {
			return err
		}
		if expected.Text == "" && len(expected.Tools) == 0 {
			// A signature-only thinking turn has no visible Responses message to match.
			position, seenUsers := 0, 0
			for i, message := range target.Messages {
				if message.Role == "user" {
					seenUsers++
				}
				if seenUsers == userTurns {
					position = i + 1
					break
				}
			}
			target.Messages = append(target.Messages, dto.ClaudeMessage{})
			copy(target.Messages[position+1:], target.Messages[position:])
			target.Messages[position] = dto.ClaudeMessage{Role: "assistant", Content: original}
			cursor = position + 1
			continue
		}
		matched := false
		for start := cursor; start < len(target.Messages); start++ {
			if target.Messages[start].Role != "assistant" {
				continue
			}
			actual := claudeVisibleContent{}
			for end := start; end < len(target.Messages) && target.Messages[end].Role == "assistant"; end++ {
				raw, err := common.Marshal(target.Messages[end].Content)
				if err != nil {
					return err
				}
				part, err := visibleClaudeContent(raw)
				if err != nil {
					return err
				}
				actual.Text += part.Text
				actual.Tools = append(actual.Tools, part.Tools...)
				if !reflect.DeepEqual(expected, actual) {
					continue
				}
				target.Messages[start].Content = original
				target.Messages = append(target.Messages[:start+1], target.Messages[end+1:]...)
				cursor, matched = start+1, true
				break
			}
			if matched {
				break
			}
		}
		if !matched {
			return fmt.Errorf("signed Claude assistant content was changed; replay the original response output and tool call IDs")
		}
	}
	return nil
}

func restoreSignedClaudeMessage(message *dto.ClaudeMessage, original json.RawMessage) error {
	current, err := common.Marshal(message.Content)
	if err != nil {
		return err
	}
	expected, err := visibleClaudeContent(original)
	if err != nil {
		return err
	}
	actual, err := visibleClaudeContent(current)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(expected, actual) {
		return fmt.Errorf("signed Claude assistant content was changed; replay the original response output and tool call IDs")
	}
	message.Content = original
	return nil
}
