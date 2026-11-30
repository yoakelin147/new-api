package doubao

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

// Port of QuantumNous/new-api main@ce8fc49e, plugins/tasks/doubao/plugin.js:
// keep native content, merge generic references, and resolve duration aliases.
func buildSeedanceRequest(c *gin.Context, info *relaycommon.RelayInfo) (map[string]any, relaycommon.TaskSubmitReq, error) {
	var raw map[string]any
	if err := common.UnmarshalBodyReusable(c, &raw); err != nil {
		return nil, relaycommon.TaskSubmitReq{}, err
	}
	modelName, _ := raw["model"].(string)
	if strings.TrimSpace(modelName) == "" {
		return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("model is required")
	}
	metadata := map[string]any{}
	if value := raw["metadata"]; value != nil {
		if encoded, ok := value.(string); ok {
			if err := common.UnmarshalJsonStr(encoded, &metadata); err != nil {
				return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("metadata must be a JSON object")
			}
		} else if object, ok := value.(map[string]any); ok {
			metadata = object
		} else {
			return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("metadata must be a JSON object")
		}
	}
	body := make(map[string]any, len(metadata))
	for key, value := range metadata {
		body[key] = value
	}
	if c.Request.URL.Path == constant.DoubaoVideoTaskPath {
		for key, value := range raw {
			if key != "metadata" && key != "prompt" && key != "seconds" && key != "group" {
				body[key] = value
			}
		}
	} else {
		for _, key := range []string{"content", "callback_url", "return_last_frame", "service_tier", "execution_expires_after", "generate_audio", "draft", "tools", "resolution", "ratio", "duration", "frames", "seed", "camera_fixed", "watermark", "omni_reference_task_type"} {
			if value, exists := raw[key]; exists {
				body[key] = value
			}
		}
	}
	body["model"] = strings.TrimSpace(modelName)
	for _, source := range []map[string]any{raw, metadata, body} {
		for key, value := range source {
			if strings.EqualFold(key, "callback_url") && value != nil {
				return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("callback_url is not supported; query the task instead")
			}
		}
	}

	prompt, _ := raw["prompt"].(string)
	content := []any{}
	if value, exists := body["content"]; exists {
		var ok bool
		content, ok = value.([]any)
		if !ok {
			return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("content must be an array")
		}
	}
	_, nativeContent := raw["content"]
	if c.Request.URL.Path == constant.DoubaoVideoTaskPath && !nativeContent {
		return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("content is required")
	}
	if !nativeContent {
		images := []string{}
		if value := raw["images"]; value != nil {
			data, err := common.Marshal(value)
			if err != nil {
				return nil, relaycommon.TaskSubmitReq{}, err
			}
			if err := common.Unmarshal(data, &images); err != nil {
				return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("images must be an array of URLs")
			}
		}
		for _, key := range []string{"image", "input_reference"} {
			if image, ok := raw[key].(string); ok && strings.TrimSpace(image) != "" {
				images = append(images, image)
			}
		}
		merged := make([]any, 0, len(images)+len(content)+1)
		for _, image := range images {
			merged = append(merged, map[string]any{"type": "image_url", "image_url": map[string]any{"url": image}})
		}
		for _, item := range content {
			if object, ok := item.(map[string]any); ok && object["type"] == "text" {
				continue
			}
			merged = append(merged, item)
		}
		if strings.TrimSpace(prompt) != "" {
			merged = append(merged, map[string]any{"type": "text", "text": prompt})
		}
		content = merged
	}
	var hasVisual, hasAudio bool
	texts := []string{}
	for index, item := range content {
		object, ok := item.(map[string]any)
		if !ok {
			return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("content items must be objects")
		}
		kind, _ := object["type"].(string)
		switch kind {
		case "text":
			text, ok := object["text"].(string)
			if !ok || strings.TrimSpace(text) == "" {
				return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("content text must not be empty")
			}
			texts = append(texts, text)
		case "image_url", "video_url", "audio_url":
			media, ok := object[kind].(map[string]any)
			url, _ := media["url"].(string)
			if !ok || strings.TrimSpace(url) == "" {
				return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("%s.url is required", kind)
			}
			if kind == "audio_url" {
				hasAudio = true
			} else {
				hasVisual = true
			}
		case "draft_task":
			draft, ok := object["draft_task"].(map[string]any)
			id, _ := draft["id"].(string)
			if !ok || !strings.HasPrefix(id, "task_") || model.DB == nil {
				return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("draft_task.id must be a platform task ID")
			}
			task, exists, err := model.GetByTaskId(c.GetInt("id"), id)
			if err != nil || !exists || task.Status != model.TaskStatusSuccess || task.Platform != constant.TaskPlatform("54") || task.GetUpstreamTaskID() == "" {
				return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("draft task is unavailable")
			}
			if task.ChannelId != info.ChannelId || (task.PrivateData.Key != "" && task.PrivateData.Key != info.ApiKey) {
				return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("draft task must use its original supplier channel and account")
			}
			copy := make(map[string]any, len(object))
			for key, value := range object {
				copy[key] = value
			}
			copy["draft_task"] = map[string]any{"id": task.GetUpstreamTaskID()}
			content[index] = copy
			hasVisual = true
		default:
			return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("unsupported content type: %s", kind)
		}
	}
	if len(content) == 0 || (hasAudio && !hasVisual) {
		return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("content must contain text or visual references; audio requires an image or video reference")
	}
	body["content"] = content
	duration := body["duration"]
	if value, exists := raw["seconds"]; exists {
		duration = value
	}
	seconds := ""
	if duration != nil {
		data, err := common.Marshal(duration)
		if err != nil {
			return nil, relaycommon.TaskSubmitReq{}, err
		}
		var value dto.IntValue
		if err := common.Unmarshal(data, &value); err != nil || (value != -1 && (value <= 0 || int(value) > relaycommon.MaxTaskDurationSeconds)) {
			return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("duration must be -1 or an integer between 1 and %d", relaycommon.MaxTaskDurationSeconds)
		}
		body["duration"] = int(value)
		seconds = strconv.Itoa(int(value))
	}
	data, err := common.Marshal(body)
	if err != nil {
		return nil, relaycommon.TaskSubmitReq{}, err
	}
	var checked requestPayload
	if err := common.Unmarshal(data, &checked); err != nil {
		return nil, relaycommon.TaskSubmitReq{}, fmt.Errorf("invalid Seedance parameters: %w", err)
	}
	for key, value := range map[string]*dto.BoolValue{"generate_audio": checked.GenerateAudio, "watermark": checked.Watermark, "camera_fixed": checked.CameraFixed, "draft": checked.Draft, "return_last_frame": checked.ReturnLastFrame} {
		if value != nil {
			body[key] = bool(*value)
		}
	}
	for key, value := range map[string]*dto.IntValue{"seed": checked.Seed, "frames": checked.Frames, "execution_expires_after": checked.ExecutionExpiresAfter} {
		if value != nil {
			body[key] = int(*value)
		}
	}
	return body, relaycommon.TaskSubmitReq{Model: strings.TrimSpace(modelName), Prompt: strings.Join(texts, "\n"), Seconds: seconds, Metadata: body}, nil
}
