package doubao

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestVideoTokenEstimateUsesConfiguredUnitPrice(t *testing.T) {
	config := types.VideoTokenPricingConfig{UsageField: "auto", Prices: []types.VideoTokenPriceRow{
		{Resolution: "480p", NoVideo: 37, HasVideo: 22}, {Resolution: "720p", NoVideo: 37, HasVideo: 22},
		{Resolution: "1080p", NoVideo: 37, HasVideo: 22}, {Resolution: "4k", NoVideo: 37, HasVideo: 22},
	}}
	raw, err := common.Marshal(map[string]types.VideoTokenPricingConfig{"m": config})
	require.NoError(t, err)
	common.OptionMapRWMutex.Lock()
	old := common.OptionMap[billing_setting.VideoTokenPricingOptionKey]
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	common.OptionMap[billing_setting.VideoTokenPricingOptionKey] = string(raw)
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		common.OptionMap[billing_setting.VideoTokenPricingOptionKey] = old
		common.OptionMapRWMutex.Unlock()
	})
	a, c, info := doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, "/v1/videos", `{"model":"m","prompt":"ok","seconds":"4","resolution":"480p"}`)
	require.Nil(t, a.ValidateRequestAndSetAction(c, info))
	info.PriceData.GroupRatioInfo.GroupRatio = 1
	video, _, err := relaycommon.EstimateVideoTokens(c, config)
	require.NoError(t, err)
	require.NotNil(t, video)
	require.Equal(t, 38430, video.EstimatedTokens)
	require.Equal(t, 854, video.EstimatedWidth)
}
