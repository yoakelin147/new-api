package controller

import (
	"errors"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"net/http/httptest"
	"testing"
)

func TestErrorLogRetainsActualRequestConversion(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Log{}))
	oldDB, oldLogDB, oldErrorLog, oldRedis := model.DB, model.LOG_DB, constant.ErrorLogEnabled, common.RedisEnabled
	model.DB, model.LOG_DB, constant.ErrorLogEnabled, common.RedisEnabled = db, db, true, false
	t.Cleanup(func() {
		model.DB, model.LOG_DB, constant.ErrorLogEnabled, common.RedisEnabled = oldDB, oldLogDB, oldErrorLog, oldRedis
		sqlDB, _ := db.DB()
		_ = sqlDB.Close()
	})
	require.NoError(t, db.Create(&model.User{Id: 707, Username: "conversion-log", Password: "fixture", Setting: "{}"}).Error)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
	c.Set("id", 707)
	c.Set("username", "conversion-log")
	c.Set("original_model", "claude-opus-5-5")
	c.Set("channel_id", 24)
	info := &relaycommon.RelayInfo{RequestConversionChain: []types.RelayFormat{types.RelayFormatOpenAIResponses, types.RelayFormatClaude}}
	processChannelError(c, types.ChannelError{ChannelId: 24}, types.NewOpenAIError(errors.New("mock parameter rejection"), types.ErrorCodeBadResponseStatusCode, 400), info)
	var log model.Log
	require.NoError(t, db.First(&log).Error)
	other, err := common.StrToMap(log.Other)
	require.NoError(t, err)
	require.Equal(t, []any{"OpenAI Responses", "Claude Messages"}, other["request_conversion"])
	require.Equal(t, "/v1/responses", other["request_path"])
}
