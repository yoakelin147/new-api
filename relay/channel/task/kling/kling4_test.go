package kling

import (
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestKling4AspectRatiosAndPolling(t *testing.T) {
	for size, ratio := range map[string]string{"1024x768": "4:3", "768x1024": "3:4", "1920x1080": "16:9"} {
		body, hasFrames, err := buildKling4Request(relaycommon.TaskSubmitReq{Prompt: "scene", Size: size, Duration: 5})
		require.NoError(t, err)
		require.False(t, hasFrames)
		require.Equal(t, ratio, body["settings"].(map[string]any)["aspect_ratio"])
	}
	result, err := (&TaskAdaptor{}).ParseTaskResult([]byte(`{"data":[{"id":"k4","status":"succeeded","outputs":[{"type":"video","url":"https://media.example/video.mp4"}]}]}`))
	require.NoError(t, err)
	require.Equal(t, &relaycommon.TaskInfo{TaskID: "k4", Status: model.TaskStatusSuccess, Progress: "100%", Url: "https://media.example/video.mp4"}, result)
}
