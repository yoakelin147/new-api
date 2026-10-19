package relay

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// DeepSeekToolsHelper forwards Search/Fetch without injecting model. Existing
// billing sessions reserve/refund quota, and successful calls use the normal log sink.
func DeepSeekToolsHelper(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	info.InitChannelMeta(c)
	if info.ChannelType != constant.ChannelTypeDeepSeek && info.ChannelType != constant.ChannelTypeOpenAI {
		return types.NewError(fmt.Errorf("channel does not support %s", c.Request.URL.Path), types.ErrorCodeInvalidRequest)
	}
	request, ok := info.Request.(*dto.DeepSeekToolsRequest)
	if !ok {
		return types.NewError(errors.New("invalid DeepSeek tools request"), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}
	body := []byte(request.RawBody)
	if len(info.ParamOverride) > 0 {
		var err error
		body, err = relaycommon.ApplyParamOverrideWithRelayInfo(body, info)
		if err != nil {
			return newAPIErrorFromParamOverride(err)
		}
	}
	adaptor := GetAdaptor(info.ApiType)
	if adaptor == nil {
		return types.NewError(errors.New("invalid adaptor"), types.ErrorCodeInvalidApiType)
	}
	adaptor.Init(info)
	result, err := adaptor.DoRequest(c, info, bytes.NewReader(body))
	if err != nil {
		return types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
	}
	resp, ok := result.(*http.Response)
	if !ok || resp == nil {
		return types.NewError(errors.New("invalid upstream response"), types.ErrorCodeBadResponseBody)
	}
	defer service.CloseResponseBodyGracefully(resp)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		upstreamError := service.RelayErrorHandler(c.Request.Context(), resp, false)
		service.ResetStatusCode(upstreamError, c.GetString("status_code_mapping"))
		return upstreamError
	}
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError, types.ErrOptionWithSkipRetry())
	}
	info.SetFirstResponseTime()
	service.IOCopyBytesGracefully(c, resp, responseBody)
	if !deepSeekToolsBillable(info.RelayMode, responseBody) {
		if info.Billing != nil {
			info.Billing.Refund(c)
		}
		return nil
	}
	service.PostTextConsumeQuota(c, info, &dto.Usage{}, []string{"DeepSeek tool request"})
	return nil
}

func deepSeekToolsBillable(mode int, body []byte) bool {
	if mode == relayconstant.RelayModeToolsFetch {
		content := gjson.GetBytes(body, "content")
		return content.Type == gjson.String && content.String() != ""
	}
	results := gjson.GetBytes(body, "results")
	return results.IsArray() && len(results.Array()) > 0
}
