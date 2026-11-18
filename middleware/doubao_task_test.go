package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestDoubaoNativePathSelectsVideoRelayMode(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodGet} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		path := "/api/v3/contents/generations/tasks"
		if method == http.MethodGet {
			path += "/task_public"
		}
		c.Request = httptest.NewRequest(method, path, strings.NewReader(`{"model":"dreamina-seedance-2-5-260628","content":[{"type":"text","text":"ok"}]}`))
		c.Request.Header.Set("Content-Type", "application/json")
		request, selectChannel, err := getModelRequest(c)
		require.NoError(t, err)
		if method == http.MethodPost {
			require.Equal(t, "dreamina-seedance-2-5-260628", request.Model)
			require.True(t, selectChannel)
			require.Equal(t, relayconstant.RelayModeVideoSubmit, c.GetInt("relay_mode"))
		} else {
			require.False(t, selectChannel)
			require.Equal(t, relayconstant.RelayModeVideoFetchByID, c.GetInt("relay_mode"))
		}
	}
}
