package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func TestGetStoredVideoResultURLPrefersDirectResultURL(t *testing.T) {
	task := &model.Task{
		TaskID: "task_public",
		PrivateData: model.TaskPrivateData{
			ResultURL: "https://cdn.example.com/video.mp4",
		},
	}

	require.Equal(t, "https://cdn.example.com/video.mp4", getStoredVideoResultURL(task))
}

func TestGetStoredVideoResultURLIgnoresProxyURL(t *testing.T) {
	task := &model.Task{
		TaskID: "task_public",
		PrivateData: model.TaskPrivateData{
			ResultURL: "https://api.example.com/v1/videos/task_public/content",
		},
	}

	require.Empty(t, getStoredVideoResultURL(task))
}

func TestGetStoredVideoResultURLIgnoresDataURL(t *testing.T) {
	task := &model.Task{
		TaskID: "task_public",
		PrivateData: model.TaskPrivateData{
			ResultURL: "data:video/mp4;base64,AAAA",
		},
	}

	require.Empty(t, getStoredVideoResultURL(task))
}

func TestSameTaskMediaOrigin(t *testing.T) {
	const base = "https://[fd00::2]/api"
	require.True(t, sameTaskMediaOrigin(base, "https://[fd00::2]:443/video"))
	require.False(t, sameTaskMediaOrigin(base, "https://[fd00::2]:8443/video"))
	require.False(t, sameTaskMediaOrigin(base, "http://[fd00::2]/video"))
	require.False(t, sameTaskMediaOrigin(base, "https://user@[fd00::2]/video"))
	require.False(t, sameTaskMediaOrigin("https://example.test", "https://example.test.evil/video"))
}

func TestVideoProxyUsesConfiguredPrivateOriginWithoutFollowingCrossOrigin(t *testing.T) {
	var crossed atomic.Bool
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { crossed.Store(true) }))
	defer external.Close()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture-key" {
			http.Error(w, "missing authorization", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, external.URL, http.StatusFound)
		default:
			_, _ = w.Write([]byte("video"))
		}
	}))
	defer provider.Close()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sc, err := db.DB()
	require.NoError(t, err)
	sc.SetMaxOpenConns(1)
	previousDB, previousCache := model.DB, common.MemoryCacheEnabled
	t.Cleanup(func() { model.DB = previousDB; common.MemoryCacheEnabled = previousCache; _ = sc.Close() })
	model.DB, common.MemoryCacheEnabled = db, false
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Task{}))
	channel := &model.Channel{Type: constant.ChannelTypeSora, Key: "fixture-key", BaseURL: &provider.URL}
	require.NoError(t, db.Create(channel).Error)
	task := &model.Task{TaskID: "task_public", UserId: 7, ChannelId: channel.Id, Status: model.TaskStatusSuccess, PrivateData: model.TaskPrivateData{ResultURL: provider.URL + "/asset"}}
	require.NoError(t, db.Create(task).Error)
	service.InitHttpClient()
	router := gin.New()
	router.GET("/v1/videos/:task_id/content", func(c *gin.Context) { c.Set("id", 7); VideoProxy(c) })
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/videos/task_public/content", nil))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, "video", recorder.Body.String())
	require.Equal(t, "private, no-store", recorder.Header().Get("Cache-Control"))
	task.PrivateData.ResultURL = provider.URL + "/redirect"
	require.NoError(t, db.Model(task).Update("private_data", task.PrivateData).Error)
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/videos/task_public/content", nil))
	require.Equal(t, http.StatusBadGateway, recorder.Code, recorder.Body.String())
	require.False(t, crossed.Load())
}
