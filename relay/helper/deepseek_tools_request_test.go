package helper

import (
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeepSeekToolsPreservesPayload(t *testing.T) {
	for _, body := range []string{`{"query":"New API","count":1,"need_content":false,"extra":{"value":0}}`, `null`, `[]`, `{`, ``} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/tools/search", strings.NewReader(body))
		request, err := GetAndValidateDeepSeekToolsRequest(c)
		if strings.HasPrefix(body, `{"query"`) {
			require.NoError(t, err)
			require.Equal(t, body, string(request.RawBody))
		} else {
			require.Error(t, err, body)
		}
	}
}
