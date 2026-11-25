package doubao

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/stretchr/testify/require"
)

func setDoubaoTemplates(t *testing.T, templates ...dto.AsyncTaskUpstreamTemplate) {
	t.Helper()
	encoded, err := common.Marshal(templates)
	require.NoError(t, err)
	common.OptionMapRWMutex.Lock()
	wasNil := common.OptionMap == nil
	if wasNil {
		common.OptionMap = make(map[string]string)
	}
	previous, existed := common.OptionMap[setting.AsyncTaskUpstreamTemplatesOptionKey]
	common.OptionMap[setting.AsyncTaskUpstreamTemplatesOptionKey] = string(encoded)
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		if wasNil {
			common.OptionMap = nil
		} else if existed {
			common.OptionMap[setting.AsyncTaskUpstreamTemplatesOptionKey] = previous
		} else {
			delete(common.OptionMap, setting.AsyncTaskUpstreamTemplatesOptionKey)
		}
	})
}

func TestDoubaoTemplateMatchesOriginalModelAndPreservesExplicitValues(t *testing.T) {
	setDoubaoTemplates(t, dto.AsyncTaskUpstreamTemplate{
		Enabled: true, ChannelID: 7, ChannelType: constant.ChannelTypeDoubaoVideo,
		RequestPath: constant.DoubaoVideoTaskPath, Model: "public-mini",
		SubmitPath: "/seedance/tasks", Headers: map[string]string{"X-Model": "{model}/{upstream_model}", "X-Key": "{api_key}"},
		ParameterMappings: []dto.AsyncTaskParameterMapping{{
			When:      map[string]any{"duration": float64(4), "resolution": "480p"},
			SetFields: map[string]any{"mode": "cheap"},
		}},
	})
	a, c, info := doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, constant.DoubaoVideoTaskPath, `{"model":"public-mini","content":[{"type":"text","text":"scene"}],"duration":4,"resolution":"480p","generate_audio":false,"seed":0}`)
	info.ChannelId = 7
	info.ChannelSetting.RequestPathRewrite = []dto.RequestPathRewriteRule{{Conditions: map[string]string{"request_path": constant.DoubaoVideoTaskPath}, TargetPath: "/wrong-rewrite"}}
	info.ApiKey = "fake-provider-key"
	info.OriginModelName = "public-mini"
	info.UpstreamModelName = "provider-mini"
	info.IsModelMapped = true
	a.Init(info)
	body := readDoubaoRequest(t, a, c, info)
	require.Equal(t, map[string]any{
		"model": "provider-mini", "content": []any{map[string]any{"type": "text", "text": "scene"}},
		"duration": float64(4), "resolution": "480p", "generate_audio": false, "seed": float64(0), "mode": "cheap",
	}, body)
	uri, err := a.BuildRequestURL(info)
	require.NoError(t, err)
	require.Equal(t, "/seedance/tasks", uri)
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	require.NoError(t, a.BuildRequestHeader(c, req, info))
	require.Equal(t, "public-mini/provider-mini", req.Header.Get("X-Model"))
	require.Equal(t, "fake-provider-key", req.Header.Get("X-Key"))
}

func TestDoubaoTemplateSubmitAndFetchMappingsUseTheSameChannel(t *testing.T) {
	service.InitHttpClient()
	setDoubaoTemplates(t, dto.AsyncTaskUpstreamTemplate{
		Enabled: true, ChannelID: 7, ChannelType: constant.ChannelTypeDoubaoVideo,
		RequestPath: constant.DoubaoVideoTaskPath, Model: "public-mini",
		SubmitPath: "/seedance/create", FetchPath: "/seedance/query/{task_id}",
		Headers: map[string]string{"X-Model": "{upstream_model}", "X-Key": "{api_key}"},
		ResponseMapping: &dto.AsyncTaskResponseMapping{
			SubmitTaskIDPaths: []string{"data.job_id"}, FetchStatusPaths: []string{"data.state"},
			FetchStatusMap: map[string]string{"done": "SUCCESS"}, FetchResultURLPaths: []string{"data.video"},
		},
	})
	a, c, info := doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, constant.DoubaoVideoTaskPath, `{"model":"public-mini","content":[{"type":"text","text":"scene"}]}`)
	info.ChannelId = 7
	info.OriginModelName = "public-mini"
	a.Init(info)
	readDoubaoRequest(t, a, c, info)
	upstreamID, _, taskErr := a.DoResponse(c, &http.Response{Body: io.NopCloser(strings.NewReader(`{"data":{"job_id":"upstream/a+b"}}`))}, info)
	require.Nil(t, taskErr)
	require.Equal(t, "upstream/a+b", upstreamID)
	var received map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = map[string]string{"path": r.URL.EscapedPath(), "model": r.Header.Get("X-Model"), "key": r.Header.Get("X-Key"), "method": r.Method}
		w.Write([]byte(`{"data":{"state":"done","video":"https://example.com/result.mp4"},"usage":{"completion_tokens":123}}`))
	}))
	defer server.Close()
	response, err := a.FetchTask(server.URL, "fake-provider-key", map[string]any{
		"task_id": upstreamID, "channel_id": 7, "channel_type": constant.ChannelTypeDoubaoVideo,
		"request_path": constant.DoubaoVideoTaskPath, "model": "public-mini", "upstream_model": "provider-mini",
	}, "")
	require.NoError(t, err)
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	result, err := a.ParseTaskResult(data)
	require.NoError(t, err)
	require.Equal(t, model.TaskStatusSuccess, result.Status)
	require.Equal(t, "https://example.com/result.mp4", result.Url)
	require.Equal(t, 123, result.CompletionTokens)
	require.Equal(t, 123, result.TotalTokens)
	require.Equal(t, map[string]string{"path": "/seedance/query/upstream%2Fa+b", "model": "provider-mini", "key": "fake-provider-key", "method": "GET"}, received)
}

func TestDoubaoTemplateRejectsUnboundedDurationBeforeBilling(t *testing.T) {
	setDoubaoTemplates(t, dto.AsyncTaskUpstreamTemplate{
		Enabled: true, ChannelType: constant.ChannelTypeDoubaoVideo, RequestPath: constant.DoubaoVideoTaskPath,
		SetFields: map[string]any{"duration": 3601},
	})
	a, c, info := doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, constant.DoubaoVideoTaskPath, `{"model":"public-mini","content":[{"type":"text","text":"scene"}],"duration":4}`)
	taskErr := a.ValidateRequestAndSetAction(c, info)
	require.NotNil(t, taskErr)
	require.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
}

func TestDoubaoTemplateSubmitMethodDoesNotChangeClientMethod(t *testing.T) {
	setDoubaoTemplates(t, dto.AsyncTaskUpstreamTemplate{
		Enabled: true, ChannelType: constant.ChannelTypeDoubaoVideo, RequestPath: constant.DoubaoVideoTaskPath, Method: "GET",
	})
	a, c, info := doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, constant.DoubaoVideoTaskPath, `{"model":"public-mini","content":[{"type":"text","text":"scene"}]}`)
	readDoubaoRequest(t, a, c, info)
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	require.NoError(t, a.BuildRequestHeader(c, req, info))
	require.Equal(t, http.MethodGet, req.Method)
	require.Equal(t, http.MethodPost, c.Request.Method)
}

func TestDoubaoUnmatchedTemplateLeavesNativeRequestUnchanged(t *testing.T) {
	setDoubaoTemplates(t, dto.AsyncTaskUpstreamTemplate{
		Enabled: true, ChannelType: constant.ChannelTypeDoubaoVideo, RequestPath: constant.DoubaoVideoTaskPath, Model: "other-model",
		SubmitPath: "/wrong-path", SetFields: map[string]any{"unexpected": true},
	})
	a, c, info := doubaoRequestContext(t, constant.ChannelTypeDoubaoVideo, constant.DoubaoVideoTaskPath, `{"model":"public-mini","content":[{"type":"text","text":"scene"}],"generate_audio":false}`)
	got := readDoubaoRequest(t, a, c, info)
	require.Equal(t, map[string]any{"model": "public-mini", "content": []any{map[string]any{"type": "text", "text": "scene"}}, "generate_audio": false}, got)
	uri, err := a.BuildRequestURL(info)
	require.NoError(t, err)
	require.Equal(t, constant.DoubaoVideoTaskPath, uri)
}
