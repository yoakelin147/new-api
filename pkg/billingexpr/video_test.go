package billingexpr

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

const videoExample = `video("auto", 0, "", "", "", "720p", video_resolution == "1080p" ? (video_has_reference ? tier("1080p_has_video", c * 31) : tier("1080p_no_video", c * 51)) : (video_has_reference ? tier("720p_has_video", c * 28) : tier("720p_no_video", c * 46)))`

func TestVideoExpressionUsesOrdinaryTokenCoefficients(t *testing.T) {
	config, err := ParseVideoConfig(videoExample)
	require.NoError(t, err)
	require.Equal(t, "auto", config.UsageField)
	value, trace, err := RunExprWithRequest(videoExample, TokenParams{C: 100}, RequestInput{Video: &VideoInput{Resolution: "1080p", HasReference: true}})
	require.NoError(t, err)
	require.Equal(t, 3100.0, value)
	require.Equal(t, "1080p_has_video", trace.MatchedTier)
	prices, ok := ExtractTierUnitPrices(videoExample, trace.MatchedTier)
	require.True(t, ok)
	require.Equal(t, 31.0, prices.Output)
}

func TestVideoExpressionFreezesOnlyReferencedScalars(t *testing.T) {
	expr := videoExample + ` * (header("x-tier") == "fast" && param("service_tier") == "priority" ? 2 : 1)`
	input, err := FreezeTaskRequestInput(expr, RequestInput{EvaluatedAt: time.Now(), Headers: map[string]string{"Authorization": "secret", "X-Tier": "fast"}, Body: []byte(`{"messages":["private"],"service_tier":"priority"}`)})
	require.NoError(t, err)
	raw, err := common.Marshal(input)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "secret")
	require.NotContains(t, string(raw), "private")
	value, _, err := RunExprWithRequest(expr, TokenParams{C: 100}, input)
	require.NoError(t, err)
	require.Equal(t, 9200.0, value)
	_, err = FreezeTaskRequestInput(`tier("base",c) * (header("Authorization") == "a" ? 2 : 1)`, RequestInput{})
	require.Error(t, err)
}

func TestVideoCustomSpecificationNamesDoNotChangeBilling(t *testing.T) {
	expression := `video("auto",0,"","","","720p",video_has_reference ? tier("720p / 参考视频生成",c*28) : tier("720p / 基础生成",c*46))`
	value, trace, err := RunExprWithRequest(expression, TokenParams{C: 100}, RequestInput{Video: &VideoInput{Resolution: "720p", HasReference: true}})
	require.NoError(t, err)
	require.Equal(t, 2800.0, value)
	require.Equal(t, "720p / 参考视频生成", trace.MatchedTier)
	prices, ok := ExtractTierUnitPrices(expression, trace.MatchedTier)
	require.True(t, ok)
	require.Equal(t, 28.0, prices.Output)
}
