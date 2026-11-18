package billing_setting

import (
	"fmt"
	"github.com/QuantumNous/new-api/types"
	"strconv"
	"strings"
)

// VideoPricingExpression moves legacy video settings into one billing contract.
func VideoPricingExpression(config types.VideoTokenPricingConfig) string {
	fallback := "-1"
	rows := config.Prices
	for _, row := range rows {
		if row.Resolution == "default" {
			fallback = fmt.Sprintf(`video_has_reference == true ? tier("default_has_video", c * %g) : tier("default_no_video", c * %g)`, row.HasVideo, row.NoVideo)
		}
	}
	parts := []string{}
	for _, row := range rows {
		if row.Resolution == "default" {
			continue
		}
		for _, ref := range []bool{false, true} {
			price, label := row.NoVideo, row.Resolution+"_no_video"
			if ref {
				price, label = row.HasVideo, row.Resolution+"_has_video"
			}
			parts = append(parts, fmt.Sprintf(`video_resolution == %s && video_has_reference == %t ? tier(%s, c * %g) : `, strconv.Quote(row.Resolution), ref, strconv.Quote(label), price))
		}
	}
	resolution := config.DefaultResolution
	if resolution == "" {
		resolution = "720p"
	}
	return fmt.Sprintf(`video(%s, %d, %s, %s, %s, %s, %s)`, strconv.Quote(config.UsageField), config.ReservedTokens, strconv.Quote(config.RequestResolutionField), strconv.Quote(config.ResponseResolutionField), strconv.Quote(config.ReferenceVideoField), strconv.Quote(resolution), strings.Join(parts, "")+fallback)
}
