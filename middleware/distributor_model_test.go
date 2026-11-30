package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestDistributorDistinguishesMissingModelFromDisabledModelInGroupChain(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	connection, err := db.DB()
	require.NoError(t, err)
	connection.SetMaxOpenConns(1)
	oldDB, oldCache := model.DB, common.MemoryCacheEnabled
	t.Cleanup(func() { model.DB = oldDB; common.MemoryCacheEnabled = oldCache; _ = connection.Close() })
	model.DB, common.MemoryCacheEnabled = db, false
	require.NoError(t, db.AutoMigrate(&model.Ability{}))
	require.NoError(t, db.Create(&model.Ability{Group: "second", Model: "disabled-model", ChannelId: 1}).Error)
	require.NoError(t, db.Create(&model.Ability{Group: "not-eligible", Model: "missing-model", ChannelId: 2}).Error)
	require.NoError(t, i18n.Init())
	for name, status := range map[string]int{"missing-model": http.StatusNotFound, "disabled-model": http.StatusServiceUnavailable} {
		t.Run(name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"`+name+`"}`))
			c.Request.Header.Set("Content-Type", "application/json")
			common.SetContextKey(c, constant.ContextKeyUsingGroup, "first")
			common.SetContextKey(c, constant.ContextKeyTokenGroupChain, []string{"first", "second"})
			Distribute()(c)
			require.Equal(t, status, recorder.Code, recorder.Body.String())
			require.Contains(t, recorder.Body.String(), `"code":"model_not_found"`)
		})
	}
}
