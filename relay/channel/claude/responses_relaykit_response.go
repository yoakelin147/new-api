package claude

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	kitconvert "github.com/QuantumNous/new-api/relaykit/relayconvert"
	kittypes "github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/service/relayconvert"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

func decorateClaudeKitResponse(response map[string]any, encoded string) {
	if encoded == "" {
		return
	}
	output, _ := response["output"].([]any)
	for _, value := range output {
		if item, ok := value.(map[string]any); ok && item["type"] == "reasoning" {
			item["encrypted_content"] = encoded
			return
		}
	}
	response["output"] = append(output, map[string]any{"type": "reasoning", "id": common.Interface2String(response["id"]) + "_reasoning_0", "status": "completed", "summary": []any{}, "encrypted_content": encoded})
}

func normalizeClaudeHostedDirectCaller(response *kitdto.ClaudeResponse) error {
	normalize := func(block *kitdto.ClaudeMediaMessage) error {
		if block == nil || (block.Type != "server_tool_use" && block.Type != "mcp_tool_use") || len(block.Caller) == 0 || string(block.Caller) == "null" {
			return nil
		}
		var caller struct {
			Type string `json:"type"`
		}
		if err := common.Unmarshal(block.Caller, &caller); err != nil {
			return fmt.Errorf("invalid Claude hosted-tool caller: %w", err)
		}
		// A direct caller is the default; omit it only from the kit copy, retaining the original envelope.
		if caller.Type == "direct" {
			block.Caller = nil
		}
		return nil
	}
	if err := normalize(response.ContentBlock); err != nil {
		return err
	}
	for i := range response.Content {
		if err := normalize(&response.Content[i]); err != nil {
			return err
		}
	}
	return nil
}

func renderClaudeKitResponsesJSON(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo, resp *http.Response, raw []byte) *types.NewAPIError {
	fields, err := claudeUsageFields(raw, false)
	if err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if fields["input_tokens"] == nil || fields["output_tokens"] == nil {
		return types.NewError(fmt.Errorf("Claude response is missing token usage"), types.ErrorCodeBadResponseBody)
	}
	if info.IsStream {
		return renderClaudeJSONAsResponsesStream(c, info, claudeInfo, resp, raw)
	}
	var response kitdto.ClaudeResponse
	if err := common.Unmarshal(raw, &response); err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if err := normalizeClaudeHostedDirectCaller(&response); err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	result, err := kitconvert.ConvertResponse(claudeKitContext(c), claudeResponsesMeta(c, info), kittypes.RelayFormatOpenAIResponses, &response)
	if err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	for _, diagnostic := range result.Diagnostics {
		logger.LogWarn(c, "Responses/Messages response conversion: "+diagnostic.Code+": "+diagnostic.Message)
	}
	var payload map[string]any
	if err := copyClaudeKitValue(result.Value, &payload); err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	content, err := responseContentRaw(raw)
	if err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	encoded, err := relayconvert.EncodeClaudeAssistantContent(info.UpstreamModelName, content)
	if err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	decorateClaudeKitResponse(payload, encoded)
	usage := buildOpenAIStyleUsageFromClaudeUsage(claudeInfo.Usage)
	payload["usage"] = relayconvert.UsageFromChatUsage(&usage)
	data, err := common.Marshal(payload)
	if err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	service.IOCopyBytesGracefully(c, resp, data)
	return nil
}

func responseContentRaw(raw []byte) ([]json.RawMessage, error) {
	var body struct {
		Content []json.RawMessage `json:"content"`
	}
	err := common.Unmarshal(raw, &body)
	return body.Content, err
}
