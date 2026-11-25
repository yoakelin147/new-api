package doubao

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/stretchr/testify/require"
)

func TestDoubaoTaskPathRewriteAppliesToSubmitAndPolling(t *testing.T) {
	service.InitHttpClient()
	var received string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = r.Method + " " + r.URL.EscapedPath() + "?" + r.URL.RawQuery
		if r.Method == http.MethodPost {
			w.Write([]byte(`{"id":"upstream/a+b"}`))
		} else {
			w.Write([]byte(`{"status":"running"}`))
		}
	}))
	defer server.Close()
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		ChannelType: constant.ChannelTypeDoubaoVideo, ChannelBaseUrl: server.URL,
		ChannelSetting: dto.ChannelSettings{RequestPathRewrite: []dto.RequestPathRewriteRule{{
			Conditions: map[string]string{"request_path": constant.DoubaoVideoTaskPath},
			TargetPath: "/seedance/api/v3/contents/generations/tasks?region=test",
		}}},
	}}
	adaptor := &TaskAdaptor{}
	adaptor.Init(info)
	submitURL, err := adaptor.BuildRequestURL(info)
	require.NoError(t, err)
	require.Equal(t, server.URL+"/seedance/api/v3/contents/generations/tasks?region=test", submitURL)
	_, c, submitInfo := doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, constant.DoubaoVideoTaskPath, `{"model":"mini","content":[{"type":"text","text":"scene"}],"duration":4}`)
	submitInfo.ChannelMeta = info.ChannelMeta
	submitInfo.ApiKey = "test-key"
	adaptor.Init(submitInfo)
	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, submitInfo))
	requestBody, err := adaptor.BuildRequestBody(c, submitInfo)
	require.NoError(t, err)
	submitted, err := adaptor.DoRequest(c, submitInfo, requestBody)
	require.NoError(t, err)
	upstreamID, _, taskErr := adaptor.DoResponse(c, submitted, submitInfo)
	require.Nil(t, taskErr)
	require.Equal(t, "upstream/a+b", upstreamID)
	require.Equal(t, "POST /seedance/api/v3/contents/generations/tasks?region=test", received)
	response, err := adaptor.FetchTask(server.URL, "test-key", map[string]any{"task_id": upstreamID}, "")
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, "GET /seedance/api/v3/contents/generations/tasks/upstream%2Fa+b?region=test", received)
}

func TestDoubaoExplicitFetchRewriteKeepsOpaqueTaskID(t *testing.T) {
	service.InitHttpClient()
	var received string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = r.URL.Query().Get("id")
		w.Write([]byte(`{"status":"running"}`))
	}))
	defer server.Close()
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		ChannelType: constant.ChannelTypeDoubaoVideo,
		ChannelSetting: dto.ChannelSettings{RequestPathRewrite: []dto.RequestPathRewriteRule{{
			Conditions: map[string]string{"request_path": constant.DoubaoVideoTaskPath + "/{task_id}"},
			TargetPath: "/seedance/task?id={task_id}",
		}}},
	}}
	adaptor := &TaskAdaptor{}
	adaptor.Init(info)
	response, err := adaptor.FetchTask(server.URL, "test-key", map[string]any{"task_id": "upstream/a+b&c"}, "")
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, "upstream/a+b&c", received)
}
