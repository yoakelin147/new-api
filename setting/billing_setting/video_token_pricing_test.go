package billing_setting

import (
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestVideoTokenPricingRejectsInvalidTables(t *testing.T) {
	for _, raw := range []string{`[]`, `{"m":{"prices":[]}}`, `{"m":{"prices":[{"resolution":"720p","no_video":null,"has_video":22}]}}`, `{"m":{"prices":[{"resolution":"720p","has_video":22}]}}`, `{"m":{"prices":[{"resolution":"720p","no_video":-1,"has_video":22}]}}`} {
		require.Error(t, ValidateVideoTokenPricingJSON(raw))
	}
}

func TestVideoTokenPricingSupportsFutureModels(t *testing.T) {
	config, err := ParseVideoTokenPricingJSON(`{"future-model":{"usage_field":"data.usage.billed_tokens","reserved_tokens":10000,"prices":[{"resolution":"default","no_video":40,"has_video":20}]}}`)
	require.NoError(t, err)
	price, err := VideoTokenUnitPrice(config["future-model"], "2k", true)
	require.NoError(t, err)
	require.Equal(t, 20.0, price)
	_, err = ParseVideoTokenPricingJSON(`{"future-model":{"usage_field":"usage.#(foo)","prices":[{"resolution":"default","no_video":40,"has_video":20}]}}`)
	require.Error(t, err)
}

func TestVideoTokenPricingSelectsReferenceAndResolution(t *testing.T) {
	config := types.VideoTokenPricingConfig{Prices: []types.VideoTokenPriceRow{
		{Resolution: "480p", NoVideo: 37, HasVideo: 22}, {Resolution: "720p", NoVideo: 37, HasVideo: 22},
		{Resolution: "1080p", NoVideo: 51, HasVideo: 31}, {Resolution: "4k", NoVideo: 26, HasVideo: 16},
	}}
	price, err := VideoTokenUnitPrice(config, "1080p", true)
	require.NoError(t, err)
	require.Equal(t, 31.0, price)
	price, err = VideoTokenUnitPrice(config, "720p", false)
	require.NoError(t, err)
	require.Equal(t, 37.0, price)
	_, err = VideoTokenUnitPrice(config, "unknown", false)
	require.Error(t, err)
}
