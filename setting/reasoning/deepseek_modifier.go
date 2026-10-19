package reasoning

import (
	"fmt"
	"strconv"
	"strings"
)

func IsDeepSeekV4Model(name string) bool {
	return name == "deepseek-flash" || strings.HasPrefix(name, "deepseek-flash-") || strings.HasPrefix(name, "deepseek-v4-")
}

// ParseDeepSeekThinking applies explicit modifiers after suffixes. Effort wins
// over thinking, regardless of modifier order, as in upstream rc.45.
func ParseDeepSeekThinking(name string) (base, thinking, effort string, applied bool, err error) {
	parts := strings.Split(name, "@")
	base = parts[0]
	if !IsDeepSeekV4Model(base) {
		return name, "", "", false, nil
	}
	base, thinking, effort, applied = ParseDeepSeekV4ThinkingSuffix(base)
	var explicitEffort string
	seen := map[string]bool{}
	for _, part := range parts[1:] {
		key, value, ok := strings.Cut(part, ":")
		if !ok || seen[key] {
			return "", "", "", false, fmt.Errorf("invalid DeepSeek modifier: %s", part)
		}
		seen[key] = true
		switch key {
		case "effort":
			switch value {
			case "none", "minimal", "low", "medium", "high", "xhigh", "max":
				explicitEffort = value
			default:
				return "", "", "", false, fmt.Errorf("invalid DeepSeek effort: %s", value)
			}
		case "thinking":
			thinking, effort = "enabled", ""
			switch value {
			case "off", "0":
				thinking = "disabled"
			case "on", "adaptive":
			default:
				budget, parseErr := strconv.Atoi(value)
				if parseErr != nil || budget < 0 || budget > 2147483647 {
					return "", "", "", false, fmt.Errorf("invalid DeepSeek thinking budget: %s", value)
				}
				switch {
				case budget <= 1024:
					effort = "low"
				case budget <= 8192:
					effort = "medium"
				default:
					effort = "high"
				}
			}
		default:
			return "", "", "", false, fmt.Errorf("unsupported DeepSeek modifier: %s", key)
		}
		applied = true
	}
	if explicitEffort != "" {
		thinking, effort = "enabled", explicitEffort
		if explicitEffort == "none" {
			thinking, effort = "disabled", ""
		}
	}
	return
}

func DeepSeekBaseModelName(name string) string {
	base := strings.SplitN(name, "@", 2)[0]
	if !IsDeepSeekV4Model(base) {
		return name
	}
	base, _, _, _ = ParseDeepSeekV4ThinkingSuffix(base)
	return base
}
