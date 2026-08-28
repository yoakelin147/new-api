package common

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGetPageQueryNormalizesNegativePageSize(t *testing.T) {
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest("GET", "/?p=1&page_size=-1", nil)

	page := GetPageQuery(context)

	require.Equal(t, ItemsPerPage, page.PageSize)
}
