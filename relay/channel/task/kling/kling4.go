package kling

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

const kling4Model = "kling-4.0"

func (a *TaskAdaptor) ValidateMappedTask(c *gin.Context, info *relaycommon.RelayInfo) error {
	if info.UpstreamModelName != kling4Model {
		return nil
	}
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return err
	}
	_, _, err = buildKling4Request(req)
	return err
}

func buildKling4Request(req relaycommon.TaskSubmitReq) (map[string]any, bool, error) {
	var metadata struct {
		Image     string
		ImageTail string `json:"image_tail"`
		Duration  *int
		Settings  struct {
			Resolution  string
			AspectRatio string `json:"aspect_ratio"`
			Duration    *int
		}
	}
	if err := req.UnmarshalMetadata(&metadata); err != nil {
		return nil, false, err
	}
	first := req.Image
	if first == "" && len(req.Images) > 0 {
		first = req.Images[0]
	}
	if first == "" {
		first = metadata.Image
	}
	hasFrames := first != "" || metadata.ImageTail != ""
	settings := map[string]any{}
	if req.Size != "" {
		w, h, found := strings.Cut(strings.ToLower(strings.TrimSpace(req.Size)), "x")
		width, wErr := strconv.ParseInt(w, 10, 32)
		height, hErr := strconv.ParseInt(h, 10, 32)
		if !found || wErr != nil || hErr != nil || width <= 0 || height <= 0 {
			return nil, false, fmt.Errorf("invalid Kling 4.0 size %q", req.Size)
		}
		settings["resolution"] = "1080p"
		if min(width, height) < 900 {
			settings["resolution"] = "720p"
		}
		if !hasFrames {
			nearest, distance := "16:9", math.Inf(1)
			for _, ratio := range []struct {
				label string
				value float64
			}{{"16:9", 16.0 / 9}, {"9:16", 9.0 / 16}, {"1:1", 1}, {"21:9", 21.0 / 9}, {"4:3", 4.0 / 3}, {"3:4", 3.0 / 4}} {
				if d := math.Abs(math.Log(float64(width) / float64(height) / ratio.value)); d < distance {
					nearest, distance = ratio.label, d
				}
			}
			settings["aspect_ratio"] = nearest
		}
	}
	if metadata.Settings.Resolution != "" {
		settings["resolution"] = metadata.Settings.Resolution
	}
	if metadata.Settings.AspectRatio != "" {
		settings["aspect_ratio"] = metadata.Settings.AspectRatio
	}
	duration := req.Duration
	if duration == 0 && req.Seconds != "" {
		var err error
		duration, err = strconv.Atoi(req.Seconds)
		if err != nil {
			return nil, false, fmt.Errorf("invalid Kling 4.0 seconds: %w", err)
		}
	}
	if metadata.Duration != nil {
		duration = *metadata.Duration
	}
	if metadata.Settings.Duration != nil {
		duration = *metadata.Settings.Duration
	}
	if duration != 0 || req.Seconds != "" || metadata.Duration != nil || metadata.Settings.Duration != nil {
		if duration < 3 || duration > 30 {
			return nil, false, fmt.Errorf("Kling 4.0 duration must be between 3 and 30 seconds")
		}
		settings["duration"] = duration
	}
	body := map[string]any{"prompt": req.Prompt}
	if hasFrames {
		contents := []map[string]string{{"type": "prompt", "text": req.Prompt}}
		if first != "" {
			contents = append(contents, map[string]string{"type": "first_frame", "url": first})
		}
		if metadata.ImageTail != "" {
			contents = append(contents, map[string]string{"type": "last_frame", "url": metadata.ImageTail})
		}
		body = map[string]any{"contents": contents}
	}
	if len(settings) > 0 {
		body["settings"] = settings
	}
	return body, hasFrames, nil
}

func parseKling4Response(data []byte) (*relaycommon.TaskInfo, error) {
	var envelope struct {
		Data    json.RawMessage
		Code    int
		Message string
	}
	if err := common.Unmarshal(data, &envelope); err != nil {
		return nil, err
	}
	type entry struct {
		ID      string
		Status  string
		Message string
		Outputs []struct {
			Type string
			URL  string
		}
	}
	var item entry
	if common.GetJsonType(envelope.Data) == "array" {
		var entries []entry
		if err := common.Unmarshal(envelope.Data, &entries); err != nil {
			return nil, err
		}
		if len(entries) != 1 {
			return nil, fmt.Errorf("expected one Kling 4.0 task, got %d", len(entries))
		}
		item = entries[0]
	} else if common.GetJsonType(envelope.Data) == "object" {
		if err := common.Unmarshal(envelope.Data, &item); err != nil {
			return nil, err
		}
	}
	if item.ID == "" {
		return nil, nil
	}
	result := &relaycommon.TaskInfo{Code: envelope.Code, TaskID: item.ID, Reason: item.Message}
	switch item.Status {
	case "", "submitted":
		result.Status, result.Progress = model.TaskStatusSubmitted, "30%"
	case "processing":
		result.Status, result.Progress = model.TaskStatusInProgress, "50%"
	case "succeeded":
		result.Status, result.Progress = model.TaskStatusSuccess, "100%"
		for _, output := range item.Outputs {
			if output.Type == "video" {
				result.Url = output.URL
				break
			}
		}
	case "failed":
		result.Status, result.Progress = model.TaskStatusFailure, "100%"
	default:
		return nil, fmt.Errorf("unknown Kling 4.0 task status: %s", item.Status)
	}
	return result, nil
}
