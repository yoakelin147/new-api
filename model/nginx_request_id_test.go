package model

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"net/http/httptest"
	"testing"
)

func TestRequestAuditPreservesOtherFieldsAndHidesNginxID(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set(common.NginxRequestIdKey, "nginx-id")
	c.Set("token_key", "fixture-key-for-mask")
	other := map[string]interface{}{"model_ratio": 1.0, "admin_info": map[string]interface{}{"use_channel": []string{"61", "62"}}}
	other = attachRequestAuditFromContext(c, other, 7)
	require.Equal(t, "nginx-id", other["admin_info"].(map[string]interface{})["wj_request_id"])
	require.Equal(t, []string{"61", "62"}, other["admin_info"].(map[string]interface{})["use_channel"])
	require.Contains(t, other, "token_audit")
	log := &Log{Other: common.MapToJsonStr(other)}
	formatUserLogs([]*Log{log}, 0)
	filtered, err := common.StrToMap(log.Other)
	require.NoError(t, err)
	require.NotContains(t, filtered, "admin_info")
	require.Contains(t, filtered, "token_audit")
	c.Set(common.NginxRequestIdKey, "")
	empty := attachRequestAuditFromContext(c, nil, 0)
	require.Equal(t, "", empty["admin_info"].(map[string]interface{})["wj_request_id"])
}

func TestNginxRequestIDPersistsInConsumeAndErrorLogs(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&User{}, &Log{}))
	oldDB, oldLogDB, oldCH := DB, LOG_DB, clickHouseLogs
	oldConsume, oldExport, oldRedis := common.LogConsumeEnabled, common.DataExportEnabled, common.RedisEnabled
	DB, LOG_DB, clickHouseLogs = db, db, nil
	common.LogConsumeEnabled, common.DataExportEnabled, common.RedisEnabled = true, false, false
	t.Cleanup(func() {
		DB, LOG_DB, clickHouseLogs = oldDB, oldLogDB, oldCH
		common.LogConsumeEnabled, common.DataExportEnabled, common.RedisEnabled = oldConsume, oldExport, oldRedis
		sqlDB, _ := db.DB()
		_ = sqlDB.Close()
	})
	require.NoError(t, db.Create(&User{Id: 7, Username: "fixture", Password: "fixture", Setting: "{}"}).Error)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set(common.NginxRequestIdKey, "gateway-456")
	c.Set(common.RequestIdKey, "local-request")
	c.Set("username", "fixture")
	RecordConsumeLog(c, 7, RecordConsumeLogParams{ModelName: "fixture-model", Quota: 10})
	RecordErrorLog(c, 7, 0, "fixture-model", "", "fixture-error", 0, 1, false, "default", nil)
	var logs []*Log
	require.NoError(t, db.Order("id").Find(&logs).Error)
	require.Len(t, logs, 2)
	for _, log := range logs {
		other, err := common.StrToMap(log.Other)
		require.NoError(t, err)
		require.Equal(t, "gateway-456", other["admin_info"].(map[string]interface{})["wj_request_id"])
		require.Equal(t, "local-request", log.RequestId)
	}
	formatUserLogs(logs, 0)
	for _, log := range logs {
		require.NotContains(t, log.Other, "gateway-456")
	}
}
