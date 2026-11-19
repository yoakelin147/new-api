package relayconvert

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/reasoning"
)

const claudeAssistantPrefix = "newapi_claude_v1:"

type claudeAssistantEnvelope struct {
	Model   string            `json:"model"`
	Content []json.RawMessage `json:"content"`
}

// This is an opaque transport envelope, not encryption. Anthropic verifies the original signatures.
func EncodeClaudeAssistantContent(model string, content []json.RawMessage) (string, error) {
	hasThinking := false
	hasHostedResult := false
	for _, block := range content {
		var kind struct {
			Type      string  `json:"type"`
			Thinking  *string `json:"thinking"`
			Signature string  `json:"signature"`
			Data      string  `json:"data"`
		}
		if err := common.Unmarshal(block, &kind); err != nil {
			return "", err
		}
		if kind.Type == "thinking" || kind.Type == "redacted_thinking" {
			if kind.Type == "thinking" && (kind.Thinking == nil || kind.Signature == "") || kind.Type == "redacted_thinking" && kind.Data == "" {
				return "", nil
			}
			hasThinking = true
		}
		if kind.Type == "web_search_tool_result" {
			hasHostedResult = true
		}
	}
	if !hasThinking && !hasHostedResult {
		return "", nil
	}
	data, err := common.Marshal(claudeAssistantEnvelope{Model: canonicalClaudeModel(model), Content: content})
	if err != nil {
		return "", err
	}
	return claudeAssistantPrefix + base64.StdEncoding.EncodeToString(data), nil
}

func DecodeClaudeAssistantContent(encoded, model string) (json.RawMessage, error) {
	if !strings.HasPrefix(encoded, claudeAssistantPrefix) {
		return nil, nil
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(encoded, claudeAssistantPrefix))
	if err != nil {
		return nil, fmt.Errorf("invalid Claude reasoning envelope: %w", err)
	}
	var envelope claudeAssistantEnvelope
	if err := common.Unmarshal(data, &envelope); err != nil {
		return nil, err
	}
	if envelope.Model != canonicalClaudeModel(model) {
		return nil, fmt.Errorf("Claude reasoning signatures cannot be reused with a different model")
	}
	if len(envelope.Content) == 0 {
		return nil, fmt.Errorf("Claude reasoning envelope has no content")
	}
	for _, block := range envelope.Content {
		var fields struct {
			Type      string  `json:"type"`
			Thinking  *string `json:"thinking"`
			Signature string  `json:"signature"`
			Data      string  `json:"data"`
		}
		if err := common.Unmarshal(block, &fields); err != nil {
			return nil, err
		}
		switch fields.Type {
		case "thinking":
			if fields.Thinking == nil || fields.Signature == "" {
				return nil, fmt.Errorf("Claude thinking block is missing its original signature")
			}
		case "redacted_thinking":
			if fields.Data == "" {
				return nil, fmt.Errorf("Claude redacted thinking block is empty")
			}
		case "text", "tool_use", "server_tool_use", "web_search_tool_result", "web_fetch_tool_result", "mcp_tool_use", "mcp_tool_result":
		default:
			return nil, fmt.Errorf("unsupported Claude signed block type %q", fields.Type)
		}
	}
	return common.Marshal(envelope.Content)
}

func canonicalClaudeModel(model string) string {
	model = strings.TrimSuffix(strings.TrimSuffix(model, "-none"), "-nothinking")
	if base, _, ok := reasoning.TrimEffortSuffix(model); ok {
		return base
	}
	return strings.TrimSuffix(model, "-thinking")
}
