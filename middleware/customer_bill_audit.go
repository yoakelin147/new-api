package middleware

import (
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// CustomerBillAudit runs before auth so failed auth and 429 are also visible.
// Only allowlisted query fields are captured; no headers or token are persisted.
func CustomerBillAudit() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		filters := map[string]interface{}{}
		for _, key := range []string{"period", "granularity", "type", "start_timestamp", "end_timestamp", "p", "page_size", "ps", "size", "export", "model_name", "token_name", "group", "user_id", "username", "channel"} {
			if value, ok := c.GetQuery(key); ok {
				if len(value) > 256 {
					value = value[:256]
				}
				filters[key] = value
			}
		}
		status := c.Writer.Status()
		success := status < 400 && c.GetBool("customer_bill_success")
		content := fmt.Sprintf("查询费用账单 API：用户 %s（ID %d），状态 %d，成功 %t，耗时 %dms，筛选 %s", c.GetString("username"), c.GetInt("id"), status, success, time.Since(start).Milliseconds(), common.MapToJsonStr(filters))
		model.RecordOperationAuditLog(c.GetInt("id"), content, c.ClientIP(), "cost_statistics.query", map[string]interface{}{},
			map[string]interface{}{"admin_id": c.GetInt("id"), "admin_username": c.GetString("username"), "admin_role": c.GetInt("role"), "auth_method": "access_token"},
			map[string]interface{}{"method": c.Request.Method, "route": c.FullPath(), "status": status, "success": success, "duration_ms": time.Since(start).Milliseconds(), "filters": filters, "request_id": c.GetString(common.RequestIdKey)})
	}
}
