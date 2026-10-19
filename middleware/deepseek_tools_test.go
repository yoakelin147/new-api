package middleware

import (
	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeepSeekToolsOwnRoutingModel(t *testing.T) {
	for _, tc := range []struct{ path, model string }{{"/v1/tools/search", constant.DeepSeekSearchModel}, {"/v1/tools/fetch", constant.DeepSeekFetchModel}} {
		for _, body := range []string{`{"query":"test","url":"https://example.com"}`, `{"model":"deepseek-flash","query":"test","url":"https://example.com"}`} {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			request, selectChannel, err := getModelRequest(c)
			require.NoError(t, err)
			require.True(t, selectChannel)
			require.Equal(t, tc.model, request.Model)
		}
	}
}
