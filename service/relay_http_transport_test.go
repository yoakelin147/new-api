package service

import (
	"net/http"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestRelayTransportKeepsBoundedDefaultsForDirectAndProxy(t *testing.T) {
	previousTLS := common.TLSInsecureSkipVerify
	common.TLSInsecureSkipVerify = true
	t.Cleanup(func() { common.TLSInsecureSkipVerify = previousTLS; ResetProxyClientCache() })
	first, second := newRelayHTTPTransport(), newRelayHTTPTransport()
	require.NotNil(t, first.DialContext)
	require.Equal(t, 10*time.Second, first.TLSHandshakeTimeout)
	require.Equal(t, time.Second, first.ExpectContinueTimeout)
	require.NotSame(t, first.TLSClientConfig, second.TLSClientConfig)
	require.NotSame(t, common.InsecureTLSConfig, first.TLSClientConfig)
	for _, proxyURL := range []string{"http://127.0.0.1:1", "socks5://127.0.0.1:2"} {
		client, err := NewProxyHttpClient(proxyURL)
		require.NoError(t, err)
		transport := client.Transport.(*http.Transport)
		require.Equal(t, 10*time.Second, transport.TLSHandshakeTimeout)
		require.NotNil(t, transport.DialContext)
	}
}
