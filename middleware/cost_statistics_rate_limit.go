package middleware

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
)

const CostStatisticsAPIMaxRequests = 10
const CostStatisticsAPIWindowSeconds = 60

// Redis TIME and one script keep the rolling window atomic across all nodes.
var costStatisticsRateScript = redis.NewScript(`
local clock = redis.call('TIME')
local now = tonumber(clock[1]) * 1000 + math.floor(tonumber(clock[2]) / 1000)
local window = tonumber(ARGV[2]) * 1000
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - window)
if redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[1]) then
    local oldest = redis.call('ZRANGE', KEYS[1], 0, 0, 'WITHSCORES')
    return {0, math.max(1, math.ceil((tonumber(oldest[2]) + window - now) / 1000))}
end
redis.call('ZADD', KEYS[1], now, ARGV[3])
redis.call('EXPIRE', KEYS[1], ARGV[2])
return {1, 0}
`)

func CostStatisticsAPIRateLimit() gin.HandlerFunc {
	var memory common.InMemoryRateLimiter
	memory.Init(time.Minute)
	return func(c *gin.Context) {
		id := c.GetInt("id")
		if id <= 0 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"success": false, "message": "unauthorized"})
			return
		}
		c.Header("X-RateLimit-Limit", strconv.Itoa(CostStatisticsAPIMaxRequests))
		c.Header("X-RateLimit-Window", strconv.Itoa(CostStatisticsAPIWindowSeconds))
		key := fmt.Sprintf("rateLimit:cost_statistics_api:user:%d", id)
		allowed := false
		wait := int64(CostStatisticsAPIWindowSeconds)
		if common.RedisEnabled {
			if common.RDB == nil {
				c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "rate limit is temporarily unavailable"})
				return
			}
			result, err := costStatisticsRateScript.Run(c.Request.Context(), common.RDB, []string{key}, CostStatisticsAPIMaxRequests, CostStatisticsAPIWindowSeconds, common.GetUUID()).Int64Slice()
			if err != nil || len(result) != 2 {
				common.SysError(fmt.Sprintf("cost statistics API rate limit failed: %v", err))
				c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "rate limit is temporarily unavailable"})
				return
			}
			allowed, wait = result[0] == 1, result[1]
		} else {
			allowed = memory.Request(key, CostStatisticsAPIMaxRequests, CostStatisticsAPIWindowSeconds)
		}
		if !allowed {
			c.Header("Retry-After", strconv.FormatInt(wait, 10))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"success": false, "message": "cost statistics API limit exceeded: 10 requests per 60 seconds"})
			return
		}
		c.Next()
	}
}
