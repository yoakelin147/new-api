package claude

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

func claudeResponsesHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewErrorWithStatusCode(fmt.Errorf("missing Claude response"), types.ErrorCodeBadResponseBody, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
	}
	var usage *dto.Usage
	var apiErr *types.NewAPIError
	if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		usage, apiErr = ClaudeStreamHandler(c, resp, info)
	} else {
		usage, apiErr = ClaudeHandler(c, resp, info)
	}
	if apiErr != nil && info.IsStream && c.Request.Context().Err() == nil {
		id := c.GetString("claude_responses_id")
		if id == "" {
			id = helper.GetResponseID(c)
		}
		sequence := c.GetInt("claude_responses_sequence")
		payload := dto.ResponsesStreamResponse{Type: "response.failed", SequenceNumber: &sequence, Response: &dto.OpenAIResponsesResponse{ID: id, Object: "response", Status: []byte(`"failed"`), Model: info.UpstreamModelName, Error: apiErr.ToOpenAIError(), Output: []dto.ResponsesOutput{}}}
		data, err := common.Marshal(payload)
		if err == nil && helper.ResponseChunkData(c, payload, string(data)) == nil {
			c.Set("responses_error_sent", true)
		}
		apiErr = types.NewError(apiErr, types.ErrorCodeBadResponseBody, types.ErrOptionWithStatusCode(apiErr.StatusCode), types.ErrOptionWithSkipRetry())
	}
	return usage, apiErr
}
