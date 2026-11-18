package billing_setting

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/tidwall/gjson"
)

const VideoTokenPricingOptionKey = "VideoTokenPricing"
const BillingModeVideoToken = "video_token"

var videoFieldPath = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*$`)

func ParseVideoTokenPricingJSON(raw string) (map[string]types.VideoTokenPricingConfig, error) {
	configs := map[string]types.VideoTokenPricingConfig{}
	if strings.TrimSpace(raw) == "" {
		return configs, nil
	}
	if err := common.UnmarshalJsonStr(raw, &configs); err != nil || configs == nil {
		return nil, fmt.Errorf("video pricing must be a JSON object")
	}
	var inputs map[string]json.RawMessage
	if err := common.UnmarshalJsonStr(raw, &inputs); err != nil {
		return nil, err
	}
	for model, config := range configs {
		if strings.TrimSpace(model) == "" {
			return nil, fmt.Errorf("video pricing model must not be empty")
		}
		for _, field := range []string{config.UsageField, config.RequestResolutionField, config.ResponseResolutionField, config.ReferenceVideoField} {
			if field != "" && !videoFieldPath.MatchString(field) {
				return nil, fmt.Errorf("%s: use a dot-separated JSON field path", model)
			}
		}
		if config.ReservedTokens < 0 || config.ReservedTokens > 2147483647 {
			return nil, fmt.Errorf("%s: reserved tokens must be between 0 and 2147483647", model)
		}
		seen := map[string]bool{}
		for _, row := range gjson.GetBytes(inputs[model], "prices").Array() {
			if row.Get("no_video").Type != gjson.Number || row.Get("has_video").Type != gjson.Number {
				return nil, fmt.Errorf("%s: both reference-video prices must be explicit numbers", model)
			}
		}
		for _, row := range config.Prices {
			if strings.TrimSpace(row.Resolution) == "" || row.Resolution != strings.ToLower(strings.TrimSpace(row.Resolution)) || seen[row.Resolution] {
				return nil, fmt.Errorf("%s: invalid or duplicate resolution", model)
			}
			seen[row.Resolution] = true
			for _, price := range []float64{row.NoVideo, row.HasVideo} {
				if price < 0 || math.IsNaN(price) || math.IsInf(price, 0) {
					return nil, fmt.Errorf("%s: price must be finite and non-negative", model)
				}
			}
		}
		if len(seen) == 0 {
			return nil, fmt.Errorf("%s: configure at least one resolution price", model)
		}
		if config.DefaultResolution != "" {
			if _, err := VideoTokenUnitPrice(config, config.DefaultResolution, false); err != nil {
				return nil, err
			}
		}
	}
	return configs, nil
}

func ValidateVideoTokenPricingJSON(raw string) error {
	_, err := ParseVideoTokenPricingJSON(raw)
	return err
}

func VideoTokenUnitPrice(config types.VideoTokenPricingConfig, resolution string, hasVideo bool) (float64, error) {
	var fallback *types.VideoTokenPriceRow
	for _, row := range config.Prices {
		if row.Resolution == "default" {
			copy := row
			fallback = &copy
		}
		if row.Resolution == resolution {
			if hasVideo {
				return row.HasVideo, nil
			}
			return row.NoVideo, nil
		}
	}
	if fallback != nil {
		if hasVideo {
			return fallback.HasVideo, nil
		}
		return fallback.NoVideo, nil
	}
	return 0, fmt.Errorf("video pricing is not configured for resolution %s", resolution)
}
