package service

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStreamResponseHeadersAbsentAndRepeatedCopy(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Header(common.RequestIdKey, "local")
	c.Header("Access-Control-Expose-Headers", "Existing, x-request-id")
	resp := &http.Response{Header: http.Header{}}
	resp.Header.Set("Msh-Usage-Cache-Write-Tokens-1h", "0")
	resp.Header.Set("X-Request-Id", "origin")
	resp.Header.Set("Set-Cookie", "secret")
	resp.Header.Set("Access-Control-Allow-Origin", "https://upstream.invalid")
	CopyStreamResponseHeaders(c, resp)
	CopyStreamResponseHeaders(c, resp)
	require.Equal(t, "0", c.Writer.Header().Get("Msh-Usage-Cache-Write-Tokens-1h"))
	require.Empty(t, c.Writer.Header().Get("Msh-Usage-Cache-Write-Tokens-5m"))
	require.Empty(t, c.Writer.Header().Get("Set-Cookie"))
	require.Empty(t, c.Writer.Header().Get("Access-Control-Allow-Origin"))
	require.Equal(t, 1, strings.Count(strings.ToLower(c.Writer.Header().Get("Access-Control-Expose-Headers")), "x-request-id"))
	CopyStreamResponseHeaders(c, &http.Response{Header: http.Header{}})
	require.Empty(t, c.Writer.Header().Get("Msh-Usage-Cache-Write-Tokens-1h"))
	require.Empty(t, c.Writer.Header().Get("X-Request-Id"))
	require.Equal(t, "local", c.Writer.Header().Get(common.RequestIdKey))
}
