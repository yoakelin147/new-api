package channel_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/openai"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestStreamBusinessHeadersReachClientWithoutEarlyPing(t *testing.T) {
	oldGeneral, oldBreaker := *operation_setting.GetGeneralSetting(), *operation_setting.GetUpstreamCircuitBreakerSetting()
	oldTimeout, oldRelay := constant.StreamingTimeout, common.RelayTimeout
	operation_setting.GetGeneralSetting().PingIntervalEnabled = true
	operation_setting.GetGeneralSetting().PingIntervalSeconds = 1
	operation_setting.GetUpstreamCircuitBreakerSetting().Enabled = false
	constant.StreamingTimeout = 30
	common.RelayTimeout = 0
	service.InitHttpClient()
	t.Cleanup(func() {
		*operation_setting.GetGeneralSetting() = oldGeneral
		*operation_setting.GetUpstreamCircuitBreakerSetting() = oldBreaker
		constant.StreamingTimeout = oldTimeout
		common.RelayTimeout = oldRelay
		service.InitHttpClient()
	})
	started, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Msh-Usage-Cache-Write-Tokens-1h", "700")
		w.Header().Set("Msh-Usage-Cache-Write-Tokens-5m", "0")
		w.Header().Set("X-Request-Id", "mock-origin")
		_, _ = io.WriteString(w, "data: "+`{"id":"fixture","model":"kimi-k3.1-pro","choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12}}`+"\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info := &relaycommon.RelayInfo{IsStream: true, RelayFormat: types.RelayFormatOpenAI, ShouldIncludeUsage: true, ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "kimi-k3.1-pro"}}
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	type result struct {
		resp *http.Response
		err  error
	}
	done := make(chan result, 1)
	go func() { resp, err := channel.DoRequest(c, req, info); done <- result{resp, err} }()
	<-started
	time.Sleep(1100 * time.Millisecond)
	written := c.Writer.Written()
	close(release)
	out := <-done
	require.NoError(t, out.err)
	require.False(t, written, "waiting for upstream headers must not flush a headerless ping response")
	usage, apiErr := openai.OaiStreamHandler(c, info, out.resp)
	require.Nil(t, apiErr)
	require.Equal(t, 12, usage.TotalTokens)
	resp := recorder.Result()
	require.Equal(t, "700", resp.Header.Get("Msh-Usage-Cache-Write-Tokens-1h"))
	require.Equal(t, "0", resp.Header.Get("Msh-Usage-Cache-Write-Tokens-5m"))
	require.Equal(t, "mock-origin", resp.Header.Get("X-Request-Id"))
	require.Contains(t, resp.Header.Get("Access-Control-Expose-Headers"), "Msh-Usage-Cache-Write-Tokens-1h")
	require.True(t, bytes.Contains(recorder.Body.Bytes(), []byte("[DONE]")))
}
