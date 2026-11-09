package model

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestAuthCacheKeepsRC48KeyNames(t *testing.T) {
	require.Equal(t, "user:5", getUserCacheKey(5))
	require.Equal(t, "token:"+common.GenerateHMAC("test-token"), getTokenCacheKey("test-token"))
}

func TestAuthCacheIntegrityFallbackAndQuotaRepair(t *testing.T) {
	address := os.Getenv("TEST_AUTH_CACHE_REDIS")
	if address == "" {
		t.Skip("isolated Redis protocol service not configured")
	}
	withUserUpdateTestDatabase(t)
	require.NoError(t, DB.AutoMigrate(&Token{}))
	client := redis.NewClient(&redis.Options{Addr: address})
	ctx := context.Background()
	require.NoError(t, client.Ping(ctx).Err())
	oldEnabled, oldClient := common.RedisEnabled, common.RDB
	oldSync := common.SyncFrequency
	common.SyncFrequency = 60
	common.RedisEnabled, common.RDB = true, client
	t.Cleanup(func() {
		common.RedisEnabled, common.RDB = oldEnabled, oldClient
		common.SyncFrequency = oldSync
		_ = client.Close()
	})
	user := User{Id: 48901, Username: "rc48-test", Status: common.UserStatusEnabled, Group: "default", Quota: 100}
	allowIPs := "192.0.2.0/24"
	token := Token{UserId: user.Id, Key: common.GetUUID(), Status: common.TokenStatusEnabled,
		RemainQuota: 100, ExpiredTime: -1, ModelLimitsEnabled: true, ModelLimits: "allowed-model", AllowIps: &allowIPs}
	require.NoError(t, DB.Create(&user).Error)
	require.NoError(t, DB.Create(&token).Error)
	userKey, tokenKey := getUserCacheKey(user.Id), getTokenCacheKey(token.Key)
	t.Cleanup(func() { client.Del(ctx, userKey, tokenKey) })
	require.NoError(t, updateUserCache(User{Id: user.Id, Group: "untrusted", Status: common.UserStatusDisabled}))
	require.NoError(t, cacheSetToken(Token{Id: token.Id, Key: "untrusted", UserId: user.Id + 1, UnlimitedQuota: true}))
	initial, err := cacheGetTokenByKey(token.Key)
	require.NoError(t, err)
	require.Equal(t, token.UserId, initial.UserId)
	require.False(t, initial.UnlimitedQuota, "a partial caller object must not be signed")
	require.NoError(t, client.HIncrBy(ctx, userKey, "Quota", -70).Err())
	require.NoError(t, client.HIncrBy(ctx, tokenKey, "RemainQuota", -70).Err())

	for name, value := range map[string]interface{}{"UserId": user.Id + 1, "UnlimitedQuota": "true", "ModelLimitsEnabled": "false",
		"ModelLimits": "all", "AllowIps": "", "Group": "privileged", "Status": common.TokenStatusDisabled,
		"ExpiredTime": 1, "CrossGroupRetry": "true", "DeletedAt": "invalid", "UnlimitedQuotaBad": "extra-field"} {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, client.HSet(ctx, tokenKey, name, value).Err())
			_, err := cacheGetTokenByKey(token.Key)
			require.Error(t, err)
			got, err := GetTokenByKey(token.Key, false)
			require.NoError(t, err)
			require.Equal(t, token.UserId, got.UserId)
			require.False(t, got.UnlimitedQuota)
			require.Equal(t, 30, got.RemainQuota, "a repaired request must see live quota, not the delayed DB snapshot")
			require.Eventually(t, func() bool { _, e := cacheGetTokenByKey(token.Key); return e == nil }, time.Second, time.Millisecond)
			cached, err := cacheGetTokenByKey(token.Key)
			require.NoError(t, err)
			require.Equal(t, 30, cached.RemainQuota, "repair must preserve live deductions")
			require.Equal(t, token.AllowIps, cached.AllowIps)
			require.Equal(t, token.ModelLimits, cached.ModelLimits)
		})
	}

	require.NoError(t, client.HSet(ctx, userKey, "Group", "privileged", "Status", common.UserStatusDisabled).Err())
	gotUser, err := GetUserCache(user.Id)
	require.NoError(t, err)
	require.Equal(t, user.Group, gotUser.Group)
	require.Equal(t, user.Status, gotUser.Status)
	require.Equal(t, 30, gotUser.Quota, "user cache repair must return the live shared balance")
	require.Eventually(t, func() bool { _, e := cacheGetUserBase(user.Id); return e == nil }, time.Second, time.Millisecond)
	cachedUser, err := cacheGetUserBase(user.Id)
	require.NoError(t, err)
	require.Equal(t, 30, cachedUser.Quota)
	require.NoError(t, client.HSet(ctx, userKey, "Status", common.UserStatusDisabled).Err())
	require.NoError(t, DB.Model(&user).Update("group", "allowed").Error)
	require.NoError(t, UpdateUserGroupCache(user.Id, "allowed"))
	gotUser, err = GetUserCache(user.Id)
	require.NoError(t, err)
	require.Equal(t, "allowed", gotUser.Group)
	require.Equal(t, common.UserStatusEnabled, gotUser.Status, "partial refresh must not sign an attacker-modified hash")
	for _, key := range []string{userKey, tokenKey} {
		require.NoError(t, client.HDel(ctx, key, "CacheMAC", "CacheExpiresAt").Err())
	}
	_, err = GetUserCache(user.Id)
	require.NoError(t, err)
	_, err = GetTokenByKey(token.Key, false)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		_, e := cacheGetTokenByKey(token.Key)
		_, u := cacheGetUserBase(user.Id)
		return e == nil && u == nil
	}, time.Second, time.Millisecond)
	require.NoError(t, client.HSet(ctx, tokenKey, "RemainQuota", "not-an-integer").Err())
	_, err = GetTokenByKey(token.Key, false)
	require.NoError(t, err)
	require.Eventually(t, func() bool { _, e := cacheGetTokenByKey(token.Key); return e == nil }, time.Second, time.Millisecond)
	require.NoError(t, client.HSet(ctx, tokenKey, "RemainQuota", 30).Err())

	// A quota reservation after the DB snapshot is read must survive cache repair.
	require.NoError(t, client.HSet(ctx, tokenKey, "CacheMAC", "invalid").Err())
	snapshotRead, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	require.NoError(t, DB.Callback().Query().After("gorm:query").Register("test:rc48:repair", func(tx *gorm.DB) {
		if tx.Statement.Table == "tokens" {
			once.Do(func() { close(snapshotRead); <-release })
		}
	}))
	done := make(chan error, 1)
	go func() { _, err := GetTokenByKey(token.Key, false); done <- err }()
	<-snapshotRead
	require.NoError(t, client.HIncrBy(ctx, tokenKey, "RemainQuota", -10).Err())
	close(release)
	require.NoError(t, <-done)
	require.NoError(t, DB.Callback().Query().Remove("test:rc48:repair"))
	require.Eventually(t, func() bool { cached, e := cacheGetTokenByKey(token.Key); return e == nil && cached.RemainQuota == 20 }, time.Second, time.Millisecond)

	// Valid signed hits use no DB query; invalid hits never authenticate when DB fails.
	require.NoError(t, DB.Callback().Query().Before("gorm:query").Register("test:rc48:db-failure", func(tx *gorm.DB) { tx.AddError(errors.New("forced database failure")) }))
	t.Cleanup(func() { DB.Callback().Query().Remove("test:rc48:db-failure") })
	_, err = GetTokenByKey(token.Key, false)
	require.NoError(t, err)
	_, err = GetUserCache(user.Id)
	require.NoError(t, err)
	require.NoError(t, client.HSet(ctx, userKey, "Status", common.UserStatusDisabled).Err())
	_, err = GetUserCache(user.Id)
	require.Error(t, err)
	require.NoError(t, client.HSet(ctx, tokenKey, "UnlimitedQuota", "true").Err())
	_, err = GetTokenByKey(token.Key, false)
	require.Error(t, err)
	t.Log(fmt.Sprintf("isolated signed cache checks completed for user %d", user.Id))
}

func TestTwoFAFailureWindowAfterLockoutExpires(t *testing.T) {
	withUserUpdateTestDatabase(t)
	require.NoError(t, DB.AutoMigrate(&TwoFA{}))
	for i, tc := range []struct {
		name                     string
		duration                 time.Duration
		attempts, failures, want int
		locked                   bool
	}{
		{"expired first failure", -time.Minute, common.MaxFailAttempts, 1, 1, false},
		{"expired repeated failures", -time.Minute, common.MaxFailAttempts, common.MaxFailAttempts, common.MaxFailAttempts, true},
		{"active lock not extended", time.Minute, common.MaxFailAttempts, 1, common.MaxFailAttempts, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deadline := time.Now().Add(tc.duration)
			row := TwoFA{UserId: i + 1, Secret: "test-secret", IsEnabled: true, FailedAttempts: tc.attempts, LockedUntil: &deadline}
			require.NoError(t, DB.Create(&row).Error)
			for range tc.failures {
				require.NoError(t, (&TwoFA{Id: row.Id}).IncrementFailedAttempts())
			}
			var got TwoFA
			require.NoError(t, DB.First(&got, row.Id).Error)
			require.Equal(t, tc.want, got.FailedAttempts)
			require.Equal(t, tc.locked, got.IsLocked())
			if tc.duration > 0 {
				require.True(t, got.LockedUntil.Equal(deadline))
			}
		})
	}
}

func TestTwoFAConcurrentFailuresPreserveCounter(t *testing.T) {
	withUserUpdateTestDatabase(t)
	require.NoError(t, DB.AutoMigrate(&TwoFA{}))
	sqlDB, err := DB.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	row := TwoFA{UserId: 1, Secret: "unchanged-test-secret", IsEnabled: true}
	require.NoError(t, DB.Create(&row).Error)
	start := make(chan struct{})
	results := make(chan error, 3)
	for range 3 {
		go func() { <-start; results <- (&TwoFA{Id: row.Id}).IncrementFailedAttempts() }()
	}
	close(start)
	for range 3 {
		require.NoError(t, <-results)
	}
	var got TwoFA
	require.NoError(t, DB.First(&got, row.Id).Error)
	require.Equal(t, 3, got.FailedAttempts)
	require.Equal(t, row.Secret, got.Secret)
	require.True(t, got.IsEnabled)
}
