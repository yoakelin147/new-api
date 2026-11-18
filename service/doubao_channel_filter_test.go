package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestDoubaoNativeRouteFiltersOnlyVideoChannels(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v3/contents/generations/tasks", nil)
	filter := BuildAsyncTaskChannelFilter(c, "m")
	require.NotNil(t, filter)
	require.True(t, filter(&model.Channel{Type: constant.ChannelTypeDoubaoVideo}))
	for _, channelType := range []int{constant.ChannelTypeOpenAI, constant.ChannelTypeSora, constant.ChannelTypeVolcEngine, constant.ChannelTypeGemini} {
		require.False(t, filter(&model.Channel{Type: channelType}))
	}
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", nil)
	require.Nil(t, BuildAsyncTaskChannelFilter(c, "m"))
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	require.Nil(t, BuildAsyncTaskChannelFilter(c, "m"))
}
