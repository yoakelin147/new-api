package common

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestVideoTokenGenericRequestFieldsAndReservation(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{"parameters":{"quality":"ultra","reference":"https://example.com/ref.mp4"}}`))
	c.Request.Header.Set("Content-Type", "application/json")
	t.Cleanup(func() { common.CleanupBodyStorage(c) })
	c.Set("task_request", TaskSubmitReq{Duration: 4})
	config := types.VideoTokenPricingConfig{ReservedTokens: 100000, RequestResolutionField: "parameters.quality", ReferenceVideoField: "parameters.reference",
		Prices: []types.VideoTokenPriceRow{{Resolution: "ultra", NoVideo: 40, HasVideo: 20}}}
	video, _, err := EstimateVideoTokens(c, config)
	require.NoError(t, err)
	require.Equal(t, 100000, video.EstimatedTokens)
	require.Equal(t, true, video.HasVideo)
	require.Equal(t, "ultra", video.Resolution)
	config.ReservedTokens = 0
	_, _, err = EstimateVideoTokens(c, config)
	require.Error(t, err)
}

func TestVideoTokenEmptyReferencesAndSaturation(t *testing.T) {
	for _, raw := range []string{`[ ]`, `{}`, `false`, `0`, `null`, `" "`} {
		require.False(t, videoReferencePresent(gjson.Parse(raw)))
	}
	require.True(t, videoReferencePresent(gjson.Parse(`[{"url":"https://example.com/v.mp4"}]`)))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/videos", nil)
	c.Set("task_request", TaskSubmitReq{Size: "16384x16384", Duration: MaxTaskDurationSeconds})
	config := types.VideoTokenPricingConfig{Prices: []types.VideoTokenPriceRow{{Resolution: "default", NoVideo: 37, HasVideo: 22}}}
	video, clamp, err := EstimateVideoTokens(c, config)
	require.NoError(t, err)
	require.GreaterOrEqual(t, video.EstimatedTokens, 0)
	require.NotNil(t, clamp)
}

func TestVideoExpressionRejectsOversizedMetadataDuration(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{"metadata":{"duration":3601}}`))
	c.Request.Header.Set("Content-Type", "application/json")
	t.Cleanup(func() { common.CleanupBodyStorage(c) })
	_, _, err := EstimateVideoTokens(c, types.VideoTokenPricingConfig{ReservedTokens: 50000})
	require.Error(t, err)
}
