package claude

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/setting/reasoning"
)

var claudeVersionPattern = regexp.MustCompile(`^claude-(opus|sonnet|haiku|fable|mythos)-(\d+)(?:[.-](\d{1,2}))?(?:[.-]|$)`)

// Versions are parsed separately from dated model IDs, so old -20250514 IDs do not become new minor versions.
func applyClaudeModelParameters(source dto.GeneralOpenAIRequest, target *dto.ClaudeRequest) error {
	modelName := strings.ToLower(source.Model)
	modelName = modelName[strings.LastIndex(modelName, "/")+1:]
	match := claudeVersionPattern.FindStringSubmatch(modelName)
	if match == nil {
		return nil
	}
	major, _ := strconv.Atoi(match[2])
	minor, _ := strconv.Atoi(match[3])
	family := match[1]
	adaptive := major >= 5 || major == 4 && (family == "opus" && minor >= 6 || family == "sonnet" && minor >= 6)
	adaptiveOnly := major >= 5 || major == 4 && family == "opus" && minor >= 7
	latest55 := major > 5 || major == 5 && minor >= 5
	alwaysThinking := family == "opus" && latest55 || (family == "fable" || family == "mythos") && (major > 5 || major == 5 && minor >= 1)
	config := map[string]any{}
	if len(target.OutputConfig) > 0 {
		if err := common.Unmarshal(target.OutputConfig, &config); err != nil {
			return err
		}
	}
	effort := source.ReasoningEffort
	if effort == "" {
		_, effort, _ = reasoning.TrimEffortSuffix(source.Model)
	}
	if effort == "" && strings.HasSuffix(source.Model, "-thinking") {
		effort = "high"
	}
	if effort == "" && (strings.HasSuffix(source.Model, "-none") || strings.HasSuffix(source.Model, "-nothinking")) {
		effort = "none"
	}
	var enabled *bool
	if len(source.EnableThinking) > 0 && string(source.EnableThinking) != "null" {
		var value bool
		if err := common.Unmarshal(source.EnableThinking, &value); err != nil {
			return fmt.Errorf("enable_thinking must be a boolean")
		}
		enabled = &value
	}
	if adaptive {
		if !model_setting.ShouldPreserveThinkingSuffix(source.Model) {
			if base, _, ok := reasoning.TrimEffortSuffix(source.Model); ok {
				target.Model = base
			}
			if strings.HasSuffix(source.Model, "-thinking") {
				target.Model = strings.TrimSuffix(source.Model, "-thinking")
			}
			if strings.HasSuffix(source.Model, "-none") {
				target.Model = strings.TrimSuffix(source.Model, "-none")
			}
			if strings.HasSuffix(source.Model, "-nothinking") {
				target.Model = strings.TrimSuffix(source.Model, "-nothinking")
			}
		}
		if effort == "minimal" {
			effort = "low"
		}
		switch effort {
		case "", "none", "low", "medium", "high":
		case "xhigh":
			if major < 5 && (family != "opus" || minor < 7) {
				return fmt.Errorf("%s does not support xhigh effort", source.Model)
			}
		case "max":
			if major < 5 && family != "opus" {
				return fmt.Errorf("%s does not support max effort", source.Model)
			}
		default:
			return fmt.Errorf("unsupported Claude reasoning effort %q", effort)
		}
		if effort == "none" || enabled != nil && !*enabled {
			if alwaysThinking {
				return fmt.Errorf("%s always uses adaptive thinking; use low effort instead of disabling thinking", source.Model)
			}
			if family == "sonnet" && latest55 {
				target.Thinking = &dto.Thinking{Type: "between_tools"}
				if effort != "" && effort != "none" {
					config["effort"] = effort
				}
			} else {
				target.Thinking = &dto.Thinking{Type: "disabled"}
				delete(config, "effort")
			}
		} else if effort != "" || enabled != nil && *enabled || alwaysThinking || latest55 {
			target.Thinking = &dto.Thinking{Type: "adaptive", Display: "summarized"}
			if effort != "" {
				config["effort"] = effort
			}
		}
	}
	if adaptiveOnly {
		target.Temperature, target.TopP, target.TopK = nil, nil, nil
	}
	if toolChoice, ok := target.ToolChoice.(*dto.ClaudeToolChoice); ok && toolChoice != nil && (toolChoice.Type == "any" || toolChoice.Type == "tool") && (alwaysThinking || family == "sonnet" && latest55 || target.Thinking != nil && target.Thinking.Type != "disabled" && !(family == "haiku" && latest55)) {
		return fmt.Errorf("%s thinking does not support forced tool choice; use auto or none", source.Model)
	}
	if len(target.Messages) > 0 && target.Messages[len(target.Messages)-1].Role == "assistant" && (alwaysThinking || latest55 || target.Thinking != nil && target.Thinking.Type != "disabled") {
		return fmt.Errorf("%s does not support assistant prefill; finish input with a user or tool-result message", source.Model)
	}
	if source.ResponseFormat != nil {
		if source.ResponseFormat.Type != "json_schema" {
			return fmt.Errorf("Claude structured output requires json_schema format")
		}
		var schema struct {
			Schema json.RawMessage `json:"schema"`
		}
		if err := common.Unmarshal(source.ResponseFormat.JsonSchema, &schema); err != nil {
			return err
		}
		if len(schema.Schema) == 0 || common.GetJsonType(schema.Schema) != "object" {
			return fmt.Errorf("Claude structured output requires an object schema")
		}
		config["format"] = map[string]any{"type": "json_schema", "schema": schema.Schema}
	}
	if len(config) > 0 {
		data, err := common.Marshal(config)
		if err != nil {
			return err
		}
		target.OutputConfig = data
	} else {
		target.OutputConfig = nil
	}
	return nil
}
