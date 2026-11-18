package doubao

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func doubaoRequestContext(t *testing.T, channelType int, path, body string) (*TaskAdaptor, *gin.Context, *relaycommon.RelayInfo) {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	t.Cleanup(func() { common.CleanupBodyStorage(c) })
	info := &relaycommon.RelayInfo{
		ChannelMeta:   &relaycommon.ChannelMeta{ChannelType: channelType},
		TaskRelayInfo: &relaycommon.TaskRelayInfo{PublicTaskID: "task_public"},
	}
	a := &TaskAdaptor{ChannelType: channelType}
	a.Init(info)
	return a, c, info
}

func readDoubaoRequest(t *testing.T, a *TaskAdaptor, c *gin.Context, info *relaycommon.RelayInfo) map[string]any {
	t.Helper()
	require.Nil(t, a.ValidateRequestAndSetAction(c, info))
	reader, err := a.BuildRequestBody(c, info)
	require.NoError(t, err)
	body, err := io.ReadAll(reader)
	require.NoError(t, err)
	var result map[string]any
	require.NoError(t, common.Unmarshal(body, &result))
	return result
}

func TestDoubaoNativeRequestPreservesMixedReferencesAndExplicitValues(t *testing.T) {
	body := `{"model":"dreamina-seedance-2-0-260128","content":[
		{"type":"text","text":"animate the scene"},
		{"type":"image_url","image_url":{"url":"asset://image-1"},"role":"reference_image"},
		{"type":"video_url","video_url":{"url":"https://example.com/ref.mp4"},"role":"reference_video"},
		{"type":"audio_url","audio_url":{"url":"https://example.com/ref.mp3"},"role":"reference_audio"}
	],"duration":"10","resolution":"720p","ratio":"16:9","generate_audio":false,"watermark":false,"seed":0,"return_last_frame":true}`
	a, c, info := doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, "/api/v3/contents/generations/tasks", body)
	info.IsModelMapped = true
	info.UpstreamModelName = "provider-seedance"
	got := readDoubaoRequest(t, a, c, info)
	var expected map[string]any
	require.NoError(t, common.Unmarshal([]byte(body), &expected))
	expected["model"] = "provider-seedance"
	expected["duration"] = float64(10)
	require.Equal(t, expected, got)
	request, err := relaycommon.GetTaskRequest(c)
	require.NoError(t, err)
	require.Equal(t, "animate the scene", request.Prompt)
	url, err := a.BuildRequestURL(info)
	require.NoError(t, err)
	require.Equal(t, "/api/v3/contents/generations/tasks", url)
}

func TestDoubaoGenericRequestMergesReferencesAndDurationAliases(t *testing.T) {
	a, c, info := doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, "/v1/videos", `{
		"model":"dreamina-seedance-2-5-260628","prompt":"animate","seconds":"8","duration":5,
		"image":"https://example.com/first.png","input_reference":"https://example.com/extra.png",
		"resolution":"1080p","generate_audio":false,"seed":0,
		"metadata":{"model":"must-not-override","resolution":"480p","content":[
			{"type":"image_url","image_url":{"url":"https://example.com/last.png"},"role":"last_frame"}
		]}}`)
	got := readDoubaoRequest(t, a, c, info)
	require.Equal(t, "dreamina-seedance-2-5-260628", got["model"])
	require.Equal(t, float64(8), got["duration"])
	require.Equal(t, "1080p", got["resolution"])
	require.Equal(t, false, got["generate_audio"])
	require.Equal(t, float64(0), got["seed"])
	require.Len(t, got["content"], 4)
	require.NotContains(t, got, "seconds")
	require.NotContains(t, got, "prompt")
	require.NotContains(t, got, "metadata")

	a, c, info = doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, "/v1/videos", `{"model":"dreamina-seedance-2-0-mini-260615","prompt":"animate","duration":"6"}`)
	require.Equal(t, float64(6), readDoubaoRequest(t, a, c, info)["duration"])
}

func TestDoubaoRejectsInvalidNativeRequestsBeforeBilling(t *testing.T) {
	for _, body := range []string{
		`{"model":"m","content":[]}`,
		`{"model":"m","content":[{"type":"text","text":""}]}`,
		`{"model":"m","content":[{"type":"audio_url","audio_url":{"url":"https://example.com/audio.mp3"}}]}`,
		`{"model":"m","content":[{"type":"text","text":"ok"}],"duration":0}`,
		`{"model":"m","content":[{"type":"text","text":"ok"}],"duration":3601}`,
		`{"model":"m","content":[{"type":"text","text":"ok"}],"duration":1.5}`,
		`{"model":"m","content":[{"type":"text","text":"ok"}],"duration":"bad"}`,
		`{"model":"m","content":[{"type":"text","text":"ok"}],"metadata":[]}`,
		`{"model":"m","content":[{"type":"text","text":"ok"}],"generate_audio":"no"}`,
		`{"model":"m","content":[{"type":"text","text":"ok"}],"callback_url":"https://example.com/callback"}`,
		`{"model":"m","content":[{"type":"draft_task","draft_task":{"id":"upstream-private-id"}}]}`,
	} {
		t.Run(body, func(t *testing.T) {
			a, c, info := doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, "/api/v3/contents/generations/tasks", body)
			err := a.ValidateRequestAndSetAction(c, info)
			require.NotNil(t, err)
			require.Equal(t, http.StatusBadRequest, err.StatusCode)
		})
	}
}

func TestDoubaoNativeCreationReturnsOnlyPublicTaskID(t *testing.T) {
	a, _, info := doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, "/api/v3/contents/generations/tasks", `{}`)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v3/contents/generations/tasks", nil)
	response := &http.Response{Body: io.NopCloser(strings.NewReader(`{"id":"upstream_task"}`))}
	upstreamID, _, err := a.DoResponse(c, response, info)
	require.Nil(t, err)
	require.Equal(t, "upstream_task", upstreamID)
	require.JSONEq(t, `{"id":"task_public"}`, recorder.Body.String())
}

func TestDoubaoCompletedUsageAndTerminalStates(t *testing.T) {
	a := &TaskAdaptor{ChannelType: constant.ChannelTypeDoubaoVideo}
	result, err := a.ParseTaskResult([]byte(`{"status":"succeeded","content":{"video_url":"https://example.com/result.mp4"},"usage":{"completion_tokens":123}}`))
	require.NoError(t, err)
	require.Equal(t, &relaycommon.TaskInfo{Status: model.TaskStatusSuccess, Progress: "100%", Url: "https://example.com/result.mp4", CompletionTokens: 123, TotalTokens: 123}, result)
	for _, status := range []string{"expired", "cancelled", "canceled"} {
		result, err = a.ParseTaskResult([]byte(`{"status":"` + status + `","error":{"message":"task stopped"}}`))
		require.NoError(t, err)
		require.Equal(t, model.TaskStatusFailure, result.Status)
		require.Equal(t, "task stopped", result.Reason)
	}
}

func TestDoubaoCompatibilityDoesNotChangeVolcengineVideo(t *testing.T) {
	a, c, info := doubaoRequestContext(t, constant.ChannelTypeVolcEngine, "/v1/videos", `{"model":"m","prompt":"ok","duration":6,"generate_audio":false}`)
	got := readDoubaoRequest(t, a, c, info)
	require.NotContains(t, got, "duration")
	require.NotContains(t, got, "generate_audio")
	a, c, info = doubaoRequestContext(t, constant.ChannelTypeVolcEngine, "/api/v3/contents/generations/tasks", `{"model":"m","content":[{"type":"text","text":"ok"}]}`)
	require.NotNil(t, a.ValidateRequestAndSetAction(c, info))
	result, err := a.ParseTaskResult([]byte(`{"status":"expired"}`))
	require.NoError(t, err)
	require.Equal(t, model.TaskStatusInProgress, result.Status)
}

func TestDoubaoAddsSeedanceFamiliesOnlyToVideoChannel(t *testing.T) {
	a := &TaskAdaptor{ChannelType: constant.ChannelTypeDoubaoVideo}
	for _, name := range []string{"doubao-seedance-2-5-260628", "doubao-seedance-2-0-mini-260615", "dreamina-seedance-2-5-260628", "dreamina-seedance-2-0-260128", "dreamina-seedance-2-0-fast-260128", "dreamina-seedance-2-0-mini-260615"} {
		require.Contains(t, a.GetModelList(), name)
	}
	a.ChannelType = constant.ChannelTypeVolcEngine
	require.Equal(t, ModelList, a.GetModelList())
}

func TestDoubaoReferenceFramesAndAdvancedParameters(t *testing.T) {
	a, c, info := doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, "/v1/videos", `{
		"model":"dreamina-seedance-2-0-260128","content":[
			{"type":"image_url","image_url":{"url":"https://example.com/first.png"},"role":"first_frame"},
			{"type":"image_url","image_url":{"url":"https://example.com/last.png"},"role":"last_frame"}
		],"duration":-1,"return_last_frame":true,"draft":true,"seed":"0","watermark":"false","camera_fixed":false,
		"tools":[{"type":"web_search"}]}`)
	got := readDoubaoRequest(t, a, c, info)
	require.Equal(t, float64(-1), got["duration"])
	require.Equal(t, float64(0), got["seed"])
	require.Equal(t, false, got["watermark"])
	require.Equal(t, true, got["draft"])
	require.Equal(t, []any{map[string]any{"type": "web_search"}}, got["tools"])
	require.Equal(t, "first_frame", got["content"].([]any)[0].(map[string]any)["role"])
	require.Equal(t, "last_frame", got["content"].([]any)[1].(map[string]any)["role"])
}

func TestDoubaoDraftReferenceChecksOwnerChannelAndAccount(t *testing.T) {
	previous := model.DB
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:doubao-draft-%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{})
	require.NoError(t, err)
	model.DB = db
	t.Cleanup(func() { model.DB = previous })
	require.NoError(t, db.AutoMigrate(&model.Task{}))
	task := model.Task{TaskID: "task_draft", UserId: 7, ChannelId: 3, Platform: "54", Status: model.TaskStatusSuccess,
		PrivateData: model.TaskPrivateData{UpstreamTaskID: "upstream_draft", Key: "same-account"}}
	require.NoError(t, db.Create(&task).Error)
	for _, tc := range []struct {
		userID    int
		channelID int
		key       string
		allowed   bool
	}{{7, 3, "same-account", true}, {8, 3, "same-account", false}, {7, 4, "same-account", false}, {7, 3, "other-account", false}} {
		a, c, info := doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, "/api/v3/contents/generations/tasks", `{"model":"m","content":[{"type":"draft_task","draft_task":{"id":"task_draft"}}]}`)
		c.Set("id", tc.userID)
		info.ChannelId = tc.channelID
		info.ApiKey = tc.key
		if !tc.allowed {
			require.NotNil(t, a.ValidateRequestAndSetAction(c, info))
			continue
		}
		got := readDoubaoRequest(t, a, c, info)
		require.Equal(t, "upstream_draft", got["content"].([]any)[0].(map[string]any)["draft_task"].(map[string]any)["id"])
	}
}

func TestDoubaoResultReturnsUpstreamLinksAndLastFrame(t *testing.T) {
	a := &TaskAdaptor{ChannelType: constant.ChannelTypeDoubaoVideo}
	body, err := a.ConvertToOpenAIVideo(&model.Task{TaskID: "task_public", Status: model.TaskStatusSuccess, Progress: "100%",
		Data: []byte(`{"status":"succeeded","duration":6,"resolution":"1080p","ratio":"16:9","content":{"video_url":"https://supplier.example.com/result.mp4","last_frame_url":"https://supplier.example.com/last.png"}}`)})
	require.NoError(t, err)
	var result map[string]any
	require.NoError(t, common.Unmarshal(body, &result))
	require.Equal(t, "https://supplier.example.com/result.mp4", result["video_url"])
	require.Equal(t, "6", result["seconds"])
	require.Equal(t, map[string]any{"url": "https://supplier.example.com/result.mp4", "last_frame_url": "https://supplier.example.com/last.png", "resolution": "1080p", "ratio": "16:9"}, result["metadata"])
}
