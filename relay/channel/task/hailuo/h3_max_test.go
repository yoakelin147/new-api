package hailuo

import (
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestH3MaxRequestAndPolling(t *testing.T) {
	req := relaycommon.TaskSubmitReq{Prompt: "scene", Size: "480p", Duration: 5}
	payload, err := buildH3MaxRequest(req)
	require.NoError(t, err)
	require.Equal(t, "480P", payload["resolution"])
	require.Equal(t, 5, payload["duration"])
	req.Metadata = map[string]any{"duration": 16}
	_, err = buildH3MaxRequest(req)
	require.ErrorContains(t, err, "5 and 15")
	result, err := (&TaskAdaptor{}).ParseTaskResult([]byte(`{"task":{"id":"h3","status":"succeeded","content":{"url":"https://media.example/video.mp4"}}}`))
	require.NoError(t, err)
	require.Equal(t, &relaycommon.TaskInfo{TaskID: "h3", Status: model.TaskStatusSuccess, Progress: "100%", Url: "https://media.example/video.mp4"}, result)
}
