package common

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestTaskCallbacksRejectedBeforeSubmission(t *testing.T) {
	for _, channelType := range []int{constant.ChannelTypeKling, constant.ChannelTypeVidu, constant.ChannelTypeMiniMax, constant.ChannelTypeDoubaoVideo} {
		for _, field := range []string{"callback_url", "CALLBACK_URL"} {
			body, err := common.Marshal(map[string]interface{}{"prompt": "test", "metadata": map[string]interface{}{field: "https://example.invalid/result"}})
			require.NoError(t, err)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			info := &RelayInfo{ChannelMeta: &ChannelMeta{ChannelType: channelType}, TaskRelayInfo: &TaskRelayInfo{}}
			errTask := ValidateBasicTaskRequest(c, info, constant.TaskActionGenerate)
			require.NotNil(t, errTask)
			require.Equal(t, http.StatusBadRequest, errTask.StatusCode)
			require.Contains(t, errTask.Message, "callback_url")
			_, stored := c.Get("task_request")
			require.False(t, stored, "blocked callback must not proceed to billing or upstream submission")
		}
	}
	for _, metadata := range []map[string]interface{}{nil, {"callback_url": nil}, {"resolution": "720p"}} {
		body, err := common.Marshal(map[string]interface{}{"prompt": "test", "metadata": metadata})
		require.NoError(t, err)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		info := &RelayInfo{ChannelMeta: &ChannelMeta{ChannelType: constant.ChannelTypeKling}, TaskRelayInfo: &TaskRelayInfo{}}
		require.Nil(t, ValidateBasicTaskRequest(c, info, constant.TaskActionGenerate))
	}
}
