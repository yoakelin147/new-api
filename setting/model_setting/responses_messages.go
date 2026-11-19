package model_setting

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

const ResponsesToMessagesOptionKey = "global.responses_to_messages_policy"

func ValidateResponsesToMessagesPolicyJSON(raw string) error {
	var policy ChatCompletionsToResponsesPolicy
	if err := common.UnmarshalJsonStr(raw, &policy); err != nil {
		return fmt.Errorf("invalid Responses to Messages policy: %w", err)
	}
	for _, id := range append(append([]int{}, policy.ChannelIDs...), policy.ChannelTypes...) {
		if id <= 0 {
			return fmt.Errorf("channel IDs and channel types must be positive integers")
		}
	}
	if policy.Enabled && (!policy.AllChannels && len(policy.ChannelIDs)+len(policy.ChannelTypes) == 0 || len(policy.ModelPatterns) == 0) {
		return fmt.Errorf("enabled Responses to Messages policy requires a channel scope and model_patterns")
	}
	for _, pattern := range policy.ModelPatterns {
		if strings.TrimSpace(pattern) == "" {
			return fmt.Errorf("model_patterns cannot contain empty patterns")
		}
		if _, err := regexp.Compile(strings.TrimSpace(pattern)); err != nil {
			return fmt.Errorf("invalid model pattern %q: %w", pattern, err)
		}
	}
	return nil
}
