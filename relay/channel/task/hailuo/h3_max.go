package hailuo

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

func (a *TaskAdaptor) ValidateMappedTask(c *gin.Context, info *relaycommon.RelayInfo) error {
	if info.UpstreamModelName != h3MaxModel {
		return nil
	}
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return err
	}
	_, err = buildH3MaxRequest(req)
	return err
}

type h3MaxContent struct {
	Type     string            `json:"type"`
	Text     string            `json:"text,omitempty"`
	Role     string            `json:"role,omitempty"`
	ImageURL map[string]string `json:"image_url,omitempty"`
	VideoURL map[string]string `json:"video_url,omitempty"`
	AudioURL map[string]string `json:"audio_url,omitempty"`
}

func buildH3MaxRequest(req relaycommon.TaskSubmitReq) (map[string]any, error) {
	var options struct {
		Duration      *int
		Resolution    string
		Ratio         string
		Content       []h3MaxContent
		AIGCWatermark *bool  `json:"aigc_watermark"`
		FirstFrame    string `json:"first_frame_image"`
		LastFrame     string `json:"last_frame_image"`
	}
	if err := req.UnmarshalMetadata(&options); err != nil {
		return nil, err
	}
	duration := req.Duration
	if req.Seconds != "" && duration == 0 {
		var err error
		duration, err = strconv.Atoi(req.Seconds)
		if err != nil {
			return nil, fmt.Errorf("invalid MiniMax-H3-Max seconds: %w", err)
		}
	}
	if duration == 0 && req.Seconds == "" {
		duration = 5
	}
	if options.Duration != nil {
		duration = *options.Duration
	}
	if duration < 5 || duration > 15 {
		return nil, fmt.Errorf("MiniMax-H3-Max duration must be between 5 and 15 seconds")
	}
	resolution := strings.ToUpper(strings.TrimSpace(options.Resolution))
	if resolution == "" {
		resolution = strings.ToUpper(strings.TrimSpace(req.Size))
	}
	switch {
	case strings.Contains(resolution, "480"):
		resolution = "480P"
	case resolution == "", strings.Contains(resolution, "768"):
		resolution = "768P"
	default:
		return nil, fmt.Errorf("MiniMax-H3-Max resolution must be 480P or 768P")
	}
	content := options.Content
	if len(content) == 0 {
		images := req.Images
		if options.FirstFrame != "" || options.LastFrame != "" {
			images = []string{options.FirstFrame, options.LastFrame}
		}
		if len(images) > 2 {
			return nil, fmt.Errorf("MiniMax-H3-Max accepts at most two frame images")
		}
		for i, image := range images {
			role := "first_frame"
			if i == 1 {
				role = "last_frame"
			}
			if image != "" {
				content = append(content, h3MaxContent{Type: "image_url", Role: role, ImageURL: map[string]string{"url": image}})
			}
		}
	}
	counts := map[string]int{}
	for _, item := range content {
		switch item.Type {
		case "text":
			if strings.TrimSpace(item.Text) != "" {
				counts["text"]++
			}
		case "image_url":
			if item.ImageURL["url"] == "" {
				return nil, fmt.Errorf("missing MiniMax-H3-Max image URL")
			}
			counts["image_url"]++
		case "video_url":
			if item.VideoURL["url"] == "" {
				return nil, fmt.Errorf("missing MiniMax-H3-Max video URL")
			}
			counts["video_url"]++
		case "audio_url":
			if item.AudioURL["url"] == "" {
				return nil, fmt.Errorf("missing MiniMax-H3-Max audio URL")
			}
			counts["audio_url"]++
		default:
			return nil, fmt.Errorf("unsupported MiniMax-H3-Max content type %q", item.Type)
		}
	}
	if counts["image_url"] > 9 || counts["video_url"] > 3 || counts["audio_url"] > 3 {
		return nil, fmt.Errorf("too many MiniMax-H3-Max media inputs")
	}
	if counts["text"] == 0 {
		if strings.TrimSpace(req.Prompt) == "" {
			return nil, fmt.Errorf("MiniMax-H3-Max requires a prompt")
		}
		content = append([]h3MaxContent{{Type: "text", Text: req.Prompt}}, content...)
	}
	ratio := options.Ratio
	if ratio == "" {
		ratio = "16:9"
		if counts["image_url"]+counts["video_url"]+counts["audio_url"] > 0 {
			ratio = "adaptive"
		}
	}
	body := map[string]any{"model": h3MaxModel, "content": content, "duration": duration, "resolution": resolution, "ratio": ratio}
	if options.AIGCWatermark != nil {
		body["aigc_watermark"] = *options.AIGCWatermark
	}
	return body, nil
}

func parseH3MaxTask(data []byte) (*relaycommon.TaskInfo, error) {
	var response struct {
		Task *struct {
			ID      string
			Status  string
			Content struct{ URL string }
			Error   struct{ Message string }
		}
		Error *struct {
			Message  string
			HTTPCode int `json:"http_code"`
		}
	}
	if err := common.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	if response.Error != nil && response.Error.Message != "" {
		code := response.Error.HTTPCode
		if code == 408 || code == 429 || code >= 500 {
			return nil, fmt.Errorf("MiniMax-H3-Max polling failed: %s", response.Error.Message)
		}
		return relaycommon.FailTaskInfo(response.Error.Message), nil
	}
	if response.Task == nil {
		return nil, nil
	}
	task := response.Task
	result := &relaycommon.TaskInfo{TaskID: task.ID, Reason: task.Error.Message}
	switch task.Status {
	case "queued":
		result.Status, result.Progress = model.TaskStatusQueued, "30%"
	case "running":
		result.Status, result.Progress = model.TaskStatusInProgress, "50%"
	case "succeeded":
		result.Status, result.Progress, result.Url = model.TaskStatusSuccess, "100%", task.Content.URL
	case "failed", "cancelled":
		result.Status, result.Progress = model.TaskStatusFailure, "100%"
	default:
		return nil, fmt.Errorf("unknown MiniMax-H3-Max task status: %s", task.Status)
	}
	return result, nil
}
