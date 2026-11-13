package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRequestIDMiddlewareRecordsNginxIDWithoutExposingIt(t *testing.T) {
	previousMode, previousWriter, previousErrorWriter := gin.Mode(), gin.DefaultWriter, gin.DefaultErrorWriter
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() {
		gin.SetMode(previousMode)
		gin.DefaultWriter = previousWriter
		gin.DefaultErrorWriter = previousErrorWriter
	})
	for _, id := range []string{"nginx-123", "", "bad|injected"} {
		var output bytes.Buffer
		gin.DefaultWriter, gin.DefaultErrorWriter = &output, &output
		router := gin.New()
		router.Use(RequestId())
		SetUpLogger(router)
		router.GET("/test", func(c *gin.Context) {
			want := common.NormalizeNginxRequestID(id)
			require.Equal(t, want, c.GetString(common.NginxRequestIdKey))
			require.Equal(t, want, c.Request.Context().Value(common.NginxRequestIdKey))
			require.NotEqual(t, id, c.GetString(common.RequestIdKey))
			logger.LogInfo(c.Request.Context(), "request info")
			logger.LogError(c, "request error")
			c.Status(http.StatusOK)
		})
		request := httptest.NewRequest(http.MethodGet, "/test", nil)
		request.Header.Set("WJ-Request-ID", id)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code)
		require.NotEmpty(t, response.Header().Get(common.RequestIdKey))
		require.Empty(t, response.Header().Get(common.NginxRequestIdKey))
		require.Contains(t, output.String(), "[GIN]")
		require.Equal(t, 3, bytes.Count(output.Bytes(), []byte("wj-request-id="+common.NormalizeNginxRequestID(id))))
	}
}
