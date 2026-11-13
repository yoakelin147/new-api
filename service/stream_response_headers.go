package service

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

var streamBusinessHeaders = []string{
	"Msh-Usage-Cache-Write-Tokens-5m",
	"Msh-Usage-Cache-Write-Tokens-1h",
	"Msh-Trace-Mode",
	"Msh-Uid",
	"X-Request-Id",
}

// Only forward the requested business metadata, not upstream transport/CORS/cookie headers.
func CopyStreamResponseHeaders(c *gin.Context, resp *http.Response) {
	if c == nil || resp == nil || c.Writer == nil {
		return
	}
	if values := resp.Header.Values(common.RequestIdKey); len(values) > 0 {
		ShouldCopyUpstreamHeader(c, common.RequestIdKey, values)
	}
	if c.Writer.Written() {
		return
	}
	headers := c.Writer.Header()
	headers.Del("Content-Length")
	headers.Del("Content-Encoding")
	if previous, ok := c.Get("copied_stream_business_headers"); ok {
		for _, name := range previous.([]string) {
			headers.Del(name)
		}
	}
	copied := []string{}
	for _, name := range streamBusinessHeaders {
		values := resp.Header.Values(name)
		if len(values) == 0 {
			continue
		}
		headers[name] = append([]string(nil), values...)
		copied = append(copied, name)
	}
	c.Set("copied_stream_business_headers", copied)
	exposed, seen := []string{}, map[string]bool{}
	for _, list := range headers.Values("Access-Control-Expose-Headers") {
		for _, name := range strings.Split(list, ",") {
			name = strings.TrimSpace(name)
			if name != "" && !seen[strings.ToLower(name)] {
				exposed = append(exposed, name)
				seen[strings.ToLower(name)] = true
			}
		}
	}
	for _, name := range copied {
		if !seen[strings.ToLower(name)] {
			exposed = append(exposed, name)
			seen[strings.ToLower(name)] = true
		}
	}
	if len(exposed) > 0 {
		headers.Set("Access-Control-Expose-Headers", strings.Join(exposed, ", "))
	}
}
