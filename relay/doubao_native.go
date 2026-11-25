package relay

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

// Mirrors the official Doubao native renderer while retaining this fork's
// task-data redaction and public IDs.
func renderDoubaoNativeTask(task *model.Task) ([]byte, error) {
	body := map[string]any{}
	if data := TaskModel2PublicDto(task).Data; len(data) > 0 {
		if err := common.Unmarshal(data, &body); err != nil {
			return nil, err
		}
	}
	body["id"] = task.TaskID
	body["model"] = task.Properties.OriginModelName
	switch task.Status {
	case model.TaskStatusSuccess:
		body["status"] = "succeeded"
		if resultURL := task.GetResultURL(); resultURL != "" {
			content, _ := body["content"].(map[string]any)
			if content == nil {
				content = map[string]any{}
				body["content"] = content
			}
			if content["video_url"] == nil || content["video_url"] == "" {
				content["video_url"] = resultURL
			}
		}
	case model.TaskStatusFailure:
		body["status"] = "failed"
		if errorBody, ok := body["error"].(map[string]any); !ok || errorBody["message"] == nil || errorBody["message"] == "" {
			body["error"] = map[string]any{"code": "InternalServiceError", "message": task.FailReason}
		}
	case model.TaskStatusInProgress:
		body["status"] = "running"
	default:
		body["status"] = "queued"
	}
	return common.Marshal(body)
}
