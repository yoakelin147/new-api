package openai

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGPTImage26JSONForwarding(t *testing.T) {
	for _, mode := range []int{relayconstant.RelayModeImagesGenerations, relayconstant.RelayModeImagesEdits} {
		raw := `{"model":"gpt-image-2.6-flare","prompt":"edit","n":1,"complexity":"low","markup":{"image_url":"https://example.invalid/overlay.png"},"svg":false,"frame_count":2,"frame_duration_ms":0}`
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", bytes.NewBufferString(raw))
		c.Request.Header.Set("Content-Type", "application/json")
		parsed, err := helper.GetAndValidOpenAIImageRequest(c, mode)
		require.NoError(t, err)
		copied, err := common.DeepCopy(parsed)
		require.NoError(t, err)
		converted, err := (&Adaptor{}).ConvertImageRequest(c, &relaycommon.RelayInfo{RelayMode: mode}, *copied)
		require.NoError(t, err)
		encoded, err := common.Marshal(converted)
		require.NoError(t, err)
		require.JSONEq(t, raw, string(encoded))
	}
}

func TestGPTImage26PreservesSVGAndGIFResponse(t *testing.T) {
	for _, format := range []string{"svg", "gif"} {
		body := fmt.Sprintf(`{"created":1,"data":[{"b64_json":"encoded-%s","output_format":"%s"}],"usage":{"input_tokens":3,"output_tokens":4,"total_tokens":7}}`, format, format)
		c, recorder, resp, info := newImageTestContext(t, body, "application/json", false)
		usage, apiErr := OpenaiImageHandler(c, info, resp)
		require.Nil(t, apiErr)
		require.JSONEq(t, body, recorder.Body.String())
		require.Equal(t, 3, usage.PromptTokens)
		require.Equal(t, 4, usage.CompletionTokens)
	}
}
