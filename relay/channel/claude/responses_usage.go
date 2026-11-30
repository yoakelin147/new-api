package claude

import (
	"fmt"
	"math"

	"github.com/QuantumNous/new-api/common"
)

func validateClaudeResponsesUsage(usage map[string]any) error {
	for _, name := range []string{"input_tokens", "output_tokens", "cache_read_input_tokens", "cache_creation_input_tokens", "ephemeral_5m_input_tokens", "ephemeral_1h_input_tokens", "web_search_requests", "web_fetch_requests", "thinking_tokens"} {
		value, exists := usage[name]
		if !exists || value == nil {
			continue
		}
		number, ok := value.(float64)
		if !ok || number < 0 || number > math.MaxInt32 || math.Trunc(number) != number {
			return fmt.Errorf("Claude usage %s must be a nonnegative bounded integer", name)
		}
	}
	if nested, ok := usage["cache_creation"].(map[string]any); ok {
		if err := validateClaudeResponsesUsage(nested); err != nil {
			return err
		}
	}
	if nested, ok := usage["output_tokens_details"].(map[string]any); ok {
		if err := validateClaudeResponsesUsage(nested); err != nil {
			return err
		}
	}
	if nested, ok := usage["server_tool_use"].(map[string]any); ok {
		return validateClaudeResponsesUsage(nested)
	}
	return nil
}

func claudeUsageFields(data []byte, messageStart bool) (map[string]any, error) {
	var frame map[string]any
	if err := common.Unmarshal(data, &frame); err != nil {
		return nil, err
	}
	if messageStart {
		if message, ok := frame["message"].(map[string]any); ok {
			frame = message
		}
	}
	usage, _ := frame["usage"].(map[string]any)
	if err := validateClaudeResponsesUsage(usage); err != nil {
		return nil, err
	}
	return usage, nil
}
