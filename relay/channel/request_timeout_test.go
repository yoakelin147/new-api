package channel

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/require"
)

func setupRequestTimeoutTest(t *testing.T) {
	t.Helper()
	previous := *operation_setting.GetUpstreamCircuitBreakerSetting()
	previousRelayTimeout := common.RelayTimeout
	common.RelayTimeout = 0
	service.InitHttpClient()
	*operation_setting.GetUpstreamCircuitBreakerSetting() = operation_setting.UpstreamCircuitBreakerSetting{
		Enabled: true, TimeoutSeconds: 1, RetryEnabled: true, RetryBeforeFirstResponseOnly: true,
	}
	t.Cleanup(func() {
		*operation_setting.GetUpstreamCircuitBreakerSetting() = previous
		common.RelayTimeout = previousRelayTimeout
		service.InitHttpClient()
	})
}

func TestStreamHeaderDeadlineClosesStalledTLSConnection(t *testing.T) {
	setupRequestTimeoutTest(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		accepted <- conn
	}()
	// A stalled TLS server, bounded even when the implementation regresses.
	watchdog := time.AfterFunc(3*time.Second, func() {
		select {
		case conn := <-accepted:
			_ = conn.Close()
			accepted <- conn
		default:
		}
	})
	defer watchdog.Stop()
	c := newDoRequestTestContext(t)
	req, err := http.NewRequest(http.MethodPost, "https://"+listener.Addr().String()+"/v1/responses", nil)
	require.NoError(t, err)
	started := time.Now()
	resp, requestErr := doRequest(c, req, &relaycommon.RelayInfo{IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}})
	conn := <-accepted
	defer conn.Close()
	require.Nil(t, resp)
	var apiErr *types.NewAPIError
	require.ErrorAs(t, requestErr, &apiErr)
	require.Equal(t, 599, apiErr.StatusCode)
	require.Less(t, time.Since(started), 2*time.Second)
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(time.Second)))
	_, readErr := io.Copy(io.Discard, conn)
	require.NoError(t, readErr, "the abandoned TLS connection must actually close")
}

func TestStreamHeadersDetachClientCancellationButCloseCancelsUpstream(t *testing.T) {
	setupRequestTimeoutTest(t)
	upstreamContext := make(chan context.Context, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamContext <- r.Context()
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	c := newDoRequestTestContext(t)
	downstream, cancelDownstream := context.WithCancel(c.Request.Context())
	c.Request = c.Request.WithContext(downstream)
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	resp, err := doRequest(c, req, &relaycommon.RelayInfo{IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}})
	require.NoError(t, err)
	ctx := <-upstreamContext
	defer resp.Body.Close()
	cancelDownstream()
	select {
	case <-ctx.Done():
		t.Fatal("downstream cancellation after headers must be handled by the stream scanner for usage settlement")
	case <-time.After(1200 * time.Millisecond):
	}
	require.NoError(t, resp.Body.Close())
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("closing the stream did not cancel the upstream connection")
	}
}

func TestStreamClientCancellationBeforeHeadersStopsRequest(t *testing.T) {
	setupRequestTimeoutTest(t)
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	c := newDoRequestTestContext(t)
	downstream, cancelDownstream := context.WithCancel(c.Request.Context())
	c.Request = c.Request.WithContext(downstream)
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	result := make(chan error, 1)
	go func() {
		resp, err := doRequest(c, req, &relaycommon.RelayInfo{IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}})
		if resp != nil {
			_ = resp.Body.Close()
		}
		result <- err
	}()
	<-started
	cancelDownstream()
	select {
	case err := <-result:
		var apiErr *types.NewAPIError
		require.ErrorAs(t, err, &apiErr)
		require.True(t, types.IsSkipRetryError(apiErr))
		require.Contains(t, apiErr.Error(), "client disconnected before upstream response headers")
	case <-time.After(500 * time.Millisecond):
		t.Fatal("cancelled request kept waiting for upstream headers")
	}
}

func TestStreamHeaderDeadlineIncludesBlockedRequestWrite(t *testing.T) {
	setupRequestTimeoutTest(t)
	clientConn, serverConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()
	transport := service.GetHttpClient().Transport.(*http.Transport)
	transport.Proxy = nil
	transport.DialContext = func(context.Context, string, string) (net.Conn, error) { return clientConn, nil }
	c := newDoRequestTestContext(t)
	req, err := http.NewRequest(http.MethodPost, "http://write-stall.invalid/v1/responses", strings.NewReader(strings.Repeat("x", 64<<10)))
	require.NoError(t, err)
	started := time.Now()
	resp, requestErr := doRequest(c, req, &relaycommon.RelayInfo{IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}})
	require.Nil(t, resp)
	var apiErr *types.NewAPIError
	require.ErrorAs(t, requestErr, &apiErr)
	require.Equal(t, 599, apiErr.StatusCode)
	require.Less(t, time.Since(started), 2*time.Second)
	require.Contains(t, apiErr.Error(), "phase=sending_request")
}

func TestStreamHeaderDeadlineCancelsAbandonedDial(t *testing.T) {
	setupRequestTimeoutTest(t)
	dialStopped := make(chan struct{})
	transport := service.GetHttpClient().Transport.(*http.Transport)
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if trace := httptrace.ContextClientTrace(ctx); trace != nil && trace.ConnectStart != nil {
			trace.ConnectStart(network, addr)
		}
		<-ctx.Done()
		close(dialStopped)
		return nil, ctx.Err()
	}
	c := newDoRequestTestContext(t)
	req, err := http.NewRequest(http.MethodPost, "http://dial-stall.invalid/v1/responses", nil)
	require.NoError(t, err)
	resp, requestErr := doRequest(c, req, &relaycommon.RelayInfo{IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}})
	require.Nil(t, resp)
	var apiErr *types.NewAPIError
	require.ErrorAs(t, requestErr, &apiErr)
	require.Equal(t, 599, apiErr.StatusCode)
	select {
	case <-dialStopped:
	case <-time.After(time.Second):
		t.Fatal("transport kept an abandoned dial alive after the header deadline")
	}
}

func TestStreamErrorBodyKeepsDeadline(t *testing.T) {
	setupRequestTimeoutTest(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, "incomplete error body")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	c := newDoRequestTestContext(t)
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	started := time.Now()
	resp, err := doRequest(c, req, &relaycommon.RelayInfo{IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}})
	require.NoError(t, err)
	defer resp.Body.Close()
	_, err = io.ReadAll(resp.Body)
	require.Error(t, err)
	require.Less(t, time.Since(started), 2*time.Second)
}

func TestNetworkTimeoutDoesNotClaimConfiguredDeadlineExpired(t *testing.T) {
	setupRequestTimeoutTest(t)
	transport := service.GetHttpClient().Transport.(*http.Transport)
	transport.Proxy = nil
	transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
		return nil, &net.DNSError{Err: "simulated network timeout", IsTimeout: true}
	}
	c := newDoRequestTestContext(t)
	req, err := http.NewRequest(http.MethodGet, "http://network-failure.invalid", nil)
	require.NoError(t, err)
	_, err = doRequest(c, req, &relaycommon.RelayInfo{IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}})
	var apiErr *types.NewAPIError
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, 599, apiErr.StatusCode)
	require.Contains(t, apiErr.Error(), "upstream network timeout")
	require.NotContains(t, apiErr.Error(), "circuit breaker timeout after")
}

func TestHeaderDeadlineHonorsDisabledRetry(t *testing.T) {
	setupRequestTimeoutTest(t)
	operation_setting.GetUpstreamCircuitBreakerSetting().RetryEnabled = false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer server.Close()
	c := newDoRequestTestContext(t)
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	_, err = doRequest(c, req, &relaycommon.RelayInfo{IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}})
	var apiErr *types.NewAPIError
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, 599, apiErr.StatusCode)
	require.True(t, types.IsSkipRetryError(apiErr))
}

func TestHTTP2StreamContinuesAfterHeaderDeadlineWasStopped(t *testing.T) {
	setupRequestTimeoutTest(t)
	ended := make(chan struct{})
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(ended)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: ok\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	transport := service.GetHttpClient().Transport.(*http.Transport)
	transport.TLSClientConfig = server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	c := newDoRequestTestContext(t)
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	resp, err := doRequest(c, req, &relaycommon.RelayInfo{IsStream: true, ChannelMeta: &relaycommon.ChannelMeta{}})
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, 2, resp.ProtoMajor)
	time.Sleep(1200 * time.Millisecond)
	data := make([]byte, len("data: ok\n\n"))
	_, err = io.ReadFull(resp.Body, data)
	require.NoError(t, err)
	require.Equal(t, "data: ok\n\n", string(data))
	require.NoError(t, resp.Body.Close())
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("HTTP/2 stream remained active after Close")
	}
}
