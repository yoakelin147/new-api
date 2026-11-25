package relay

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestDoubaoNativeQueryOwnsAndRedactsTask(t *testing.T) {
	previous := model.DB
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:doubao-native-%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{})
	require.NoError(t, err)
	model.DB = db
	t.Cleanup(func() { model.DB = previous })
	require.NoError(t, db.AutoMigrate(&model.Task{}))
	task := model.Task{
		TaskID: "task_public", UserId: 7, Platform: constant.TaskPlatform("54"), Status: model.TaskStatusSuccess, Progress: "100%",
		Properties:  model.Properties{OriginModelName: "dreamina-seedance-2-5-260628"},
		PrivateData: model.TaskPrivateData{UpstreamTaskID: "private_task"},
		Data:        []byte(`{"id":"private_task","model":"private_model","status":"succeeded","content":{"video_url":"https://example.com/result.mp4","last_frame_url":"https://example.com/last.png"},"usage":{"total_tokens":100},"api_key":"private_key"}`),
	}
	require.NoError(t, db.Create(&task).Error)
	for _, userID := range []int{7, 8} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v3/contents/generations/tasks/task_public", nil)
		c.Params = gin.Params{{Key: "task_id", Value: "task_public"}}
		c.Set("id", userID)
		taskErr := RelayTaskFetch(c, relayconstant.RelayModeVideoFetchByID)
		if userID == 8 {
			require.NotNil(t, taskErr)
			continue
		}
		require.Nil(t, taskErr)
		require.JSONEq(t, `{"id":"task_public","model":"dreamina-seedance-2-5-260628","status":"succeeded","content":{"video_url":"https://example.com/result.mp4","last_frame_url":"https://example.com/last.png"},"usage":{"total_tokens":100}}`, recorder.Body.String())
		require.NotContains(t, recorder.Body.String(), "private_")
	}
	task.Status = model.TaskStatusFailure
	task.FailReason = "upstream timeout"
	task.Data = []byte(`{"id":"private_task","status":"running"}`)
	require.NoError(t, db.Save(&task).Error)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v3/contents/generations/tasks/task_public", nil)
	c.Params = gin.Params{{Key: "task_id", Value: "task_public"}}
	c.Set("id", 7)
	require.Nil(t, RelayTaskFetch(c, relayconstant.RelayModeVideoFetchByID))
	var failed map[string]any
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &failed))
	require.Equal(t, "failed", failed["status"])
	require.Equal(t, map[string]any{"code": "InternalServiceError", "message": "upstream timeout"}, failed["error"])

	task.Platform = constant.TaskPlatform("1")
	require.NoError(t, db.Save(&task).Error)
	require.NotNil(t, RelayTaskFetch(c, relayconstant.RelayModeVideoFetchByID))
}

func TestDoubaoPollingInitializationKeepsCompatibilityScoped(t *testing.T) {
	for _, platform := range []constant.TaskPlatform{"54", "45"} {
		adaptor := GetTaskAdaptor(platform)
		adaptor.Init(&relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelBaseUrl: "https://example.com"}})
		result, err := adaptor.ParseTaskResult([]byte(`{"status":"succeeded","content":{"video_url":"https://example.com/result.mp4"},"usage":{"completion_tokens":10}}`))
		require.NoError(t, err)
		if platform == "54" {
			require.Equal(t, 10, result.TotalTokens)
		} else {
			require.Zero(t, result.TotalTokens)
		}
	}
}

func TestDoubaoNativeTemplateQueryShowsMappedResultAndRedactsIDs(t *testing.T) {
	task := &model.Task{
		TaskID: "task_public", Status: model.TaskStatusSuccess,
		Properties:  model.Properties{OriginModelName: "public-mini"},
		PrivateData: model.TaskPrivateData{UpstreamTaskID: "private-task", ResultURL: "https://example.com/result.mp4"},
		Data:        []byte(`{"data":{"job_id":"private-task","state":"done"},"headers":{"Authorization":"private-key"}}`),
	}
	data, err := renderDoubaoNativeTask(task)
	require.NoError(t, err)
	require.JSONEq(t, `{"id":"task_public","model":"public-mini","status":"succeeded","data":{"job_id":"task_public","state":"done"},"content":{"video_url":"https://example.com/result.mp4"}}`, string(data))
	require.NotContains(t, string(data), "private-")
}
