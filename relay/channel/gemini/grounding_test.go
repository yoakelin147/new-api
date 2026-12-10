package gemini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGeminiGroundingCountsUpstreamSearches(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	const first = `{"candidates":[{"content":{"parts":[{"text":"ok"}]},"groundingMetadata":{"webSearchQueries":["alpha","alpha","  "," beta "],"imageSearchQueries":["alpha","gamma"]}},{"content":{"parts":[{"text":"ok"}]},"groundingMetadata":{"webSearchQueries":["beta"]}}],"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":2,"totalTokenCount":10}}`
	const last = `{"candidates":[{"finishReason":"STOP","groundingMetadata":{"webSearchQueries":["alpha","delta"]}}]}`
	const mapsOnly = `{"candidates":[{"content":{"parts":[{"text":"ok"}]},"groundingMetadata":{"googleMapsWidgetContextToken":"widget","groundingChunks":[{"maps":{"title":"example"}}],"webSearchQueries":[""]}}],"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":2,"totalTokenCount":10}}`
	stream := "data: " + first + "\n\ndata: " + last + "\n\ndata: [DONE]\n\n"
	for _, tc := range []struct {
		name     string
		body     string
		format   types.RelayFormat
		isStream bool
		count    int
	}{
		{name: "native", body: first, format: types.RelayFormatGemini, count: 3},
		{name: "chat", body: first, format: types.RelayFormatOpenAI, count: 3},
		{name: "responses", body: first, format: types.RelayFormatOpenAIResponses, count: 3},
		{name: "native stream", body: stream, format: types.RelayFormatGemini, isStream: true, count: 4},
		{name: "chat stream", body: stream, format: types.RelayFormatOpenAI, isStream: true, count: 4},
		{name: "responses stream", body: stream, format: types.RelayFormatOpenAIResponses, isStream: true, count: 4},
		{name: "maps results are not search queries", body: mapsOnly, format: types.RelayFormatGemini},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
			info := &relaycommon.RelayInfo{
				RelayFormat: tc.format,
				IsStream:    tc.isStream,
				DisablePing: true,
				ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-3-flash-preview"},
			}
			resp := &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tc.body))}
			_, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
			require.Nil(t, apiErr)
			require.Equal(t, tc.count, info.GeminiSearchQueryCount)
			if !tc.isStream && tc.format == types.RelayFormatGemini {
				require.JSONEq(t, tc.body, w.Body.String())
			}
			info.InitChannelMeta(c)
			require.Zero(t, info.GeminiSearchQueryCount, "retry must not carry search counts from the prior attempt")
		})
	}
}
