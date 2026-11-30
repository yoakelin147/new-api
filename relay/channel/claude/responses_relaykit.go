package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	kitconvert "github.com/QuantumNous/new-api/relaykit/relayconvert"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/convmeta"
	kittypes "github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/service/relayconvert"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

type claudeKitContextKey struct{}

var claudeResponsesToolName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func claudeKitContext(c *gin.Context) context.Context {
	return context.WithValue(c.Request.Context(), claudeKitContextKey{}, c)
}

func init() {
	// Keep upstream media conversion behind the gateway's existing URL and size checks.
	kitconvert.SetMediaResolver(kitconvert.MediaResolver{GetBase64Data: func(ctx context.Context, source kittypes.FileSource, reason ...string) (string, string, error) {
		c, ok := ctx.Value(claudeKitContextKey{}).(*gin.Context)
		if !ok || c == nil {
			return "", "", fmt.Errorf("Claude media conversion requires request context")
		}
		return service.GetBase64Data(c, types.NewFileSourceFromData(source.GetRawData(), ""), reason...)
	}})
}

func copyClaudeKitValue(source, target any) error {
	data, err := common.Marshal(source)
	if err != nil {
		return err
	}
	return common.Unmarshal(data, target)
}

func claudeResponsesMeta(c *gin.Context, info *relaycommon.RelayInfo) *convmeta.Values {
	if value, ok := c.Get("claude_responses_meta"); ok {
		if meta, ok := value.(*convmeta.Values); ok && meta != nil {
			return meta
		}
	}
	settings := model_setting.GetClaudeSettings()
	meta := &convmeta.Values{OriginModelName: info.OriginModelName, UpstreamModelName: info.UpstreamModelName, ChannelMetaAttached: true, ChannelID: info.ChannelId, ChannelType: info.ChannelType, IsStream: info.IsStream,
		Options: &convmeta.Options{ToolLossPolicy: kittypes.ConversionLossPolicyAllow, PreserveThinkingSuffix: model_setting.ShouldPreserveThinkingSuffix,
			Claude: convmeta.ClaudeOptions{ThinkingAdapterEnabled: settings.ThinkingAdapterEnabled, ThinkingAdapterBudgetTokensPercentage: settings.ThinkingAdapterBudgetTokensPercentage, DefaultMaxTokens: settings.GetDefaultMaxTokens}},
	}
	c.Set("claude_responses_meta", meta)
	return meta
}

func logClaudeConversionDiagnostics(c *gin.Context, diagnostics []kittypes.ConversionDiagnostic, restoresHosted bool) error {
	for _, diagnostic := range diagnostics {
		if restoresHosted && diagnostic.Code == "web_search_continuation_unrepresentable" {
			continue
		}
		logger.LogWarn(c, fmt.Sprintf("Responses/Messages conversion: %s (%s): %s", diagnostic.Code, diagnostic.Path, diagnostic.Message))
		// Follow upstream's permissive web-search mapping; Claude has no external_web_access control.
		if diagnostic.Code == "unsupported_search_controls" && strings.HasSuffix(diagnostic.Path, ".external_web_access") {
			continue
		}
		if diagnostic.Severity == kittypes.ConversionDiagnosticError {
			return fmt.Errorf("Responses/Messages conversion cannot preserve %s: %s", diagnostic.Path, diagnostic.Message)
		}
	}
	return nil
}

func convertClaudeResponsesRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.OpenAIResponsesRequest) (*dto.ClaudeRequest, error) {
	seen := map[string]bool{}
	hostedResults := map[string]bool{}
	hostedActions := map[string]json.RawMessage{}
	var hostedCalls []struct {
		ID     string
		Action json.RawMessage
	}
	if err := validateClaudeKitTools(request.Tools, "", seen); err != nil {
		return nil, err
	}
	if common.GetJsonType(request.Input) == "array" {
		var items []struct {
			Type             string          `json:"type"`
			Tools            json.RawMessage `json:"tools"`
			EncryptedContent string          `json:"encrypted_content"`
			ID               string          `json:"id"`
			Action           json.RawMessage `json:"action"`
		}
		if err := common.Unmarshal(request.Input, &items); err != nil {
			return nil, err
		}
		for _, item := range items {
			if item.Type == "additional_tools" {
				if err := validateClaudeKitTools(item.Tools, "", seen); err != nil {
					return nil, err
				}
			}
			if item.Type == "web_search_call" {
				hostedCalls = append(hostedCalls, struct {
					ID     string
					Action json.RawMessage
				}{item.ID, item.Action})
			}
			if item.Type == "reasoning" {
				original, err := relayconvert.DecodeClaudeAssistantContent(item.EncryptedContent, request.Model)
				if err != nil {
					return nil, err
				}
				if len(original) > 0 {
					var blocks []struct {
						Type      string          `json:"type"`
						ToolUseID string          `json:"tool_use_id"`
						ID        string          `json:"id"`
						Name      string          `json:"name"`
						Input     json.RawMessage `json:"input"`
					}
					if err := common.Unmarshal(original, &blocks); err != nil {
						return nil, err
					}
					for _, block := range blocks {
						if block.Type == "server_tool_use" && block.Name == "web_search" {
							action, err := kitdto.NormalizeResponsesWebSearchAction(block.Input)
							if err != nil {
								return nil, err
							}
							hostedActions[block.ID] = action
						}
						if block.Type == "web_search_tool_result" {
							hostedResults[block.ToolUseID] = true
						}
					}
				}
			}
		}
	}
	var source kitdto.OpenAIResponsesRequest
	if err := copyClaudeKitValue(request, &source); err != nil {
		return nil, err
	}
	meta := claudeResponsesMeta(c, info)
	restoresHosted := len(hostedCalls) > 0
	for _, call := range hostedCalls {
		restoresHosted = restoresHosted && call.ID != "" && hostedResults[call.ID] && len(hostedActions[call.ID]) > 0
		if hostedResults[call.ID] && len(hostedActions[call.ID]) > 0 {
			expected, err := kitdto.NormalizeResponsesWebSearchAction(call.Action)
			if err != nil {
				return nil, err
			}
			var actualFields, expectedFields map[string]any
			if err := common.Unmarshal(hostedActions[call.ID], &actualFields); err != nil {
				return nil, err
			}
			if err := common.Unmarshal(expected, &expectedFields); err != nil {
				return nil, err
			}
			if !reflect.DeepEqual(actualFields, expectedFields) {
				return nil, fmt.Errorf("signed Claude hosted tool content was changed")
			}
		}
	}
	result, err := kitconvert.ConvertRequest(claudeKitContext(c), meta, kittypes.RelayFormatClaude, &source)
	if result != nil {
		if diagnosticErr := logClaudeConversionDiagnostics(c, result.Diagnostics, restoresHosted); err == nil {
			err = diagnosticErr
		}
	}
	if err != nil {
		return nil, err
	}
	var target dto.ClaudeRequest
	if err := copyClaudeKitValue(result.Value, &target); err != nil {
		return nil, err
	}
	if target.ToolChoice != nil {
		var choice dto.ClaudeToolChoice
		if err := copyClaudeKitValue(target.ToolChoice, &choice); err != nil {
			return nil, err
		}
		target.ToolChoice = &choice
	}
	if request.MaxOutputTokens != nil {
		target.MaxTokens = request.MaxOutputTokens
	}
	// Retain this branch's newer model rules and structured-output support.
	parameterSource := dto.GeneralOpenAIRequest{Model: request.Model, EnableThinking: request.EnableThinking}
	if request.Reasoning != nil {
		parameterSource.ReasoningEffort = request.Reasoning.Effort
	}
	parameterRequest := request
	parameterRequest.Input, parameterRequest.Tools, parameterRequest.ToolChoice = nil, nil, nil
	parameters, err := service.ResponsesRequestToChatCompletionsRequest(&parameterRequest)
	if err != nil {
		return nil, err
	}
	parameterSource.ResponseFormat = parameters.ResponseFormat
	if err := applyClaudeModelParameters(parameterSource, &target); err != nil {
		return nil, err
	}
	if err := restoreResponsesSignedHistory(request.Input, request.Model, &target); err != nil {
		return nil, err
	}
	var definitions []struct {
		Name string `json:"name"`
	}
	if err := copyClaudeKitValue(target.Tools, &definitions); err != nil {
		return nil, err
	}
	for _, definition := range definitions {
		if !claudeResponsesToolName.MatchString(definition.Name) {
			return nil, fmt.Errorf("Claude tool name must match ^[a-zA-Z0-9_-]{1,128}$ after namespace conversion")
		}
	}
	meta.UpstreamModelName = target.Model
	return &target, nil
}

func validateClaudeKitTools(raw json.RawMessage, namespace string, seen map[string]bool) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var tools []map[string]any
	if err := common.Unmarshal(raw, &tools); err != nil {
		return fmt.Errorf("tools must be an array: %w", err)
	}
	for _, tool := range tools {
		if tool == nil {
			return fmt.Errorf("tool definition must be an object")
		}
		kind, _ := tool["type"].(string)
		if kind == "namespace" {
			name, _ := tool["name"].(string)
			if namespace != "" || !claudeResponsesToolName.MatchString(name) {
				return fmt.Errorf("namespace tool requires a valid name and cannot be nested")
			}
			children, ok := tool["tools"].([]any)
			if !ok {
				return fmt.Errorf("namespace %q tools must be an array", name)
			}
			childRaw, err := common.Marshal(children)
			if err != nil {
				return err
			}
			if err := validateClaudeKitTools(childRaw, name, seen); err != nil {
				return err
			}
			continue
		}
		if namespace != "" && kind != "function" && kind != "custom" {
			return fmt.Errorf("namespace tools must be function/custom tools")
		}
		if kind != "function" && kind != "custom" {
			continue
		}
		name, _ := tool["name"].(string)
		name = convmeta.NamespacedToolName(namespace, strings.TrimSpace(name))
		if !claudeResponsesToolName.MatchString(name) || seen[name] {
			return fmt.Errorf("tools require distinct valid names after namespace conversion")
		}
		seen[name] = true
	}
	return nil
}

// Use relaykit's Claude schema normalization without changing the legacy Chat conversion.
func flattenClaudeChatToolSchema(tool dto.ToolCallRequest) (map[string]any, error) {
	var converted kitdto.ToolCallRequest
	if err := copyClaudeKitValue(tool, &converted); err != nil {
		return nil, err
	}
	// The synthetic request only carries the tool; max_tokens satisfies Messages validation.
	result, err := kitconvert.ConvertRequest(context.Background(), &convmeta.Values{}, kittypes.RelayFormatClaude, &kitdto.GeneralOpenAIRequest{MaxTokens: common.GetPointer(uint(1)), Tools: []kitdto.ToolCallRequest{converted}})
	if err != nil {
		return nil, err
	}
	request, ok := result.Value.(*kitdto.ClaudeRequest)
	if !ok {
		return nil, fmt.Errorf("invalid normalized Claude tool request")
	}
	tools := request.GetTools()
	if len(tools) != 1 {
		return nil, fmt.Errorf("missing normalized Claude tool schema")
	}
	native, ok := tools[0].(*kitdto.Tool)
	if !ok {
		return nil, fmt.Errorf("invalid normalized Claude tool schema")
	}
	var schema map[string]any
	if err := common.Unmarshal(native.InputSchema, &schema); err != nil {
		return nil, err
	}
	return schema, nil
}
