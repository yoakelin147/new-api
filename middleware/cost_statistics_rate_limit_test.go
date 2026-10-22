package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
)

// Run against an isolated Redis: TEST_COST_STATISTICS_REDIS=127.0.0.1:4199.
func TestCostStatisticsRedisLimitAtomicAndExpiry(t *testing.T) {
	address := os.Getenv("TEST_COST_STATISTICS_REDIS")
	if address == "" {
		t.Skip("isolated Redis not configured")
	}
	client := redis.NewClient(&redis.Options{Addr: address})
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()
	require.NoError(t, client.Ping(ctx).Err())
	key := "test:cost_statistics:" + common.GetUUID()
	t.Cleanup(func() { client.Del(ctx, key) })
	var wg sync.WaitGroup
	results := make(chan bool, 30)
	errors := make(chan error, 30)
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := costStatisticsRateScript.Run(ctx, client, []string{key}, 10, 60, common.GetUUID()).Int64Slice()
			if err != nil {
				errors <- err
				return
			}
			results <- result[0] == 1
		}()
	}
	wg.Wait()
	close(results)
	close(errors)
	for err := range errors {
		require.NoError(t, err)
	}
	allowed := 0
	for ok := range results {
		if ok {
			allowed++
		}
	}
	require.Equal(t, 10, allowed)
	ttl, err := client.TTL(ctx, key).Result()
	require.NoError(t, err)
	require.Greater(t, ttl, time.Duration(0))
	// Advance the stored timestamps beyond the window, without a test sleep.
	_, err = client.Eval(ctx, `local items=redis.call('ZRANGE',KEYS[1],0,-1,'WITHSCORES'); for i=1,#items,2 do redis.call('ZADD',KEYS[1],tonumber(items[i+1])-61000,items[i]); end; return 1`, []string{key}).Result()
	require.NoError(t, err)
	result, err := costStatisticsRateScript.Run(ctx, client, []string{key}, 10, 60, common.GetUUID()).Int64Slice()
	require.NoError(t, err)
	require.Equal(t, []int64{1, 0}, result)
	oldRedis, oldClient := common.RedisEnabled, common.RDB
	common.RedisEnabled, common.RDB = true, client
	t.Cleanup(func() { common.RedisEnabled, common.RDB = oldRedis, oldClient })
	engine := gin.New()
	engine.GET("/test", func(c *gin.Context) { c.Set("id", 989898) }, CostStatisticsAPIRateLimit(), func(c *gin.Context) { c.Status(http.StatusOK) })
	userKey := "rateLimit:cost_statistics_api:user:989898"
	client.Del(ctx, userKey)
	t.Cleanup(func() { client.Del(ctx, userKey) })
	for i := 0; i < 11; i++ {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest("GET", "/test", nil))
		if i < 10 {
			require.Equal(t, http.StatusOK, w.Code)
		} else {
			require.Equal(t, http.StatusTooManyRequests, w.Code)
			require.NotEmpty(t, w.Header().Get("Retry-After"))
		}
	}
	common.RDB = nil
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest("GET", "/test", nil))
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
}
