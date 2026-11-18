package common

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// EstimateVideoTokens reads validated video parameters without determining prices.
func EstimateVideoTokens(c *gin.Context, config types.VideoTokenPricingConfig) (*types.VideoTokenBilling, *common.QuotaClamp, error) {
	req, _ := GetTaskRequest(c)
	raw, err := common.Marshal(req)
	if err != nil {
		return nil, nil, err
	}
	if strings.Contains(c.GetHeader("Content-Type"), "json") {
		var body map[string]any
		if err := common.UnmarshalBodyReusable(c, &body); err != nil {
			return nil, nil, err
		}
		raw, err = common.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
	}
	resolution := ""
	paths := []string{"resolution", "metadata.resolution"}
	if config.RequestResolutionField != "" {
		paths = []string{config.RequestResolutionField}
	}
	for _, path := range paths {
		if value := gjson.GetBytes(raw, path); value.Exists() {
			if value.Type != gjson.String {
				return nil, nil, fmt.Errorf("video resolution must be a string")
			}
			resolution = strings.ToLower(strings.TrimSpace(value.String()))
			break
		}
	}
	width, height := 0, 0
	if size := req.Size; size != "" {
		parts := strings.Split(strings.ToLower(size), "x")
		if len(parts) == 2 {
			width, _ = strconv.Atoi(parts[0])
			height, _ = strconv.Atoi(parts[1])
			if width <= 0 || height <= 0 || width > 16384 || height > 16384 {
				return nil, nil, fmt.Errorf("video size dimensions must be between 1 and 16384")
			}
			if resolution == "" {
				smaller := height
				if width < height {
					smaller = width
				}
				resolution = fmt.Sprintf("%dp", smaller)
				if smaller == 2160 {
					resolution = "4k"
				}
			}
		}
	}
	if resolution == "" {
		resolution = config.DefaultResolution
	}
	if resolution == "" {
		resolution = "720p"
	}
	hasVideo := false
	if config.ReferenceVideoField != "" {
		value := gjson.GetBytes(raw, config.ReferenceVideoField)
		hasVideo = videoReferencePresent(value)
	} else {
		for _, path := range []string{"content", "metadata.content"} {
			for _, item := range gjson.GetBytes(raw, path).Array() {
				if item.Get("type").String() == "video_url" && videoReferencePresent(item.Get("video_url")) {
					hasVideo = true
				}
			}
		}
		for _, path := range []string{"video_url", "video_urls", "metadata.video_url", "metadata.video_urls"} {
			value := gjson.GetBytes(raw, path)
			if videoReferencePresent(value) {
				hasVideo = true
			}
		}
	}
	seconds := req.Duration
	for _, path := range []string{"duration", "seconds", "metadata.duration", "metadata.seconds", "parameters.duration", "parameters.seconds"} {
		value := gjson.GetBytes(raw, path)
		if !value.Exists() || value.Type == gjson.Null {
			continue
		}
		var duration dto.IntValue
		if (value.Type != gjson.Number && value.Type != gjson.String) || common.Unmarshal([]byte(value.Raw), &duration) != nil || duration < -1 || duration > MaxTaskDurationSeconds {
			return nil, nil, fmt.Errorf("video duration must be an integer between -1 and %d", MaxTaskDurationSeconds)
		}
		if seconds == 0 {
			seconds = int(duration)
		}
	}
	if req.Seconds != "" {
		seconds, err = strconv.Atoi(req.Seconds)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid video seconds")
		}
	}
	if seconds == 0 {
		seconds = 5
	}
	if seconds == -1 {
		seconds = 30
	}
	if seconds < 1 || seconds > MaxTaskDurationSeconds {
		return nil, nil, fmt.Errorf("video duration must be between 1 and %d", MaxTaskDurationSeconds)
	}
	tokens := config.ReservedTokens
	var tokenClamp *common.QuotaClamp
	if tokens == 0 {
		if width == 0 || height == 0 {
			switch resolution {
			case "480p":
				width, height = 854, 480
			case "720p":
				width, height = 1280, 720
			case "1080p":
				width, height = 1920, 1080
			case "4k":
				width, height = 3840, 2160
			default:
				return nil, nil, fmt.Errorf("configure reserved tokens in video() for a custom video resolution")
			}
		}
		// shortcut: frame-based estimation fits Seedance; other providers can set reserved_tokens.
		tokens, tokenClamp = common.QuotaRoundChecked(float64(width) * float64(height) * float64(seconds) * 24 / 1024)
	}
	return &types.VideoTokenBilling{Resolution: resolution, HasVideo: hasVideo, EstimatedTokens: tokens, EstimatedWidth: width, EstimatedHeight: height,
		OutputSeconds: seconds, TokenName: c.GetString("token_name")}, tokenClamp, nil
}

func videoReferencePresent(value gjson.Result) bool {
	if value.Type == gjson.String {
		return strings.TrimSpace(value.String()) != ""
	}
	if value.IsArray() {
		for _, item := range value.Array() {
			if videoReferencePresent(item) {
				return true
			}
		}
	}
	if value.IsObject() {
		return videoReferencePresent(value.Get("url")) || videoReferencePresent(value.Get("video_url"))
	}
	return false
}
