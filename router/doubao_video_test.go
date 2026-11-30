package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestDoubaoNativeRoutesRequireToken(t *testing.T) {
	router := gin.New()
	SetVideoRouter(router)
	for _, method := range []string{http.MethodPost, http.MethodGet} {
		path := "/api/v3/contents/generations/tasks"
		if method == http.MethodGet {
			path += "/task_public"
		}
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
		require.Equal(t, http.StatusUnauthorized, recorder.Code)
	}
}

func TestSeedanceAssetRoutesRequireToken(t *testing.T) {
	router := gin.New()
	SetVideoRouter(router)
	for _, path := range []string{"/v1/seedance/assets?Action=GetAsset", "/v1/seedance/assets/CreateAsset"} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, path, nil))
		require.Equal(t, http.StatusUnauthorized, recorder.Code)
	}
}
