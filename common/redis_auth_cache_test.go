package common

import (
	"context"
	"errors"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
)

func TestAuthHashRejectsTamperingReplayAndExpiry(t *testing.T) {
	key := "test:auth:owner"
	fields := map[string]string{"Id": "42", "UserId": "7", "UnlimitedQuota": "false", "Group": "default",
		"RemainQuota": "100", "CacheExpiresAt": strconv.FormatInt(time.Now().Add(time.Minute).UnixMilli(), 10)}
	mac, err := authHashMAC(key, fields, []string{"RemainQuota"})
	require.NoError(t, err)
	fields["CacheMAC"] = mac
	require.NoError(t, verifyAuthHash(key, fields, []string{"RemainQuota"}))
	for name, value := range map[string]string{"Id": "43", "UserId": "8", "UnlimitedQuota": "true", "Group": "privileged",
		"CacheExpiresAt": strconv.FormatInt(time.Now().Add(time.Hour).UnixMilli(), 10), "DeletedAt": "fake", "CacheMAC": ""} {
		t.Run(name, func(t *testing.T) {
			changed := make(map[string]string)
			for k, v := range fields {
				changed[k] = v
			}
			changed[name] = value
			require.Error(t, verifyAuthHash(key, changed, []string{"RemainQuota"}))
		})
	}
	require.Error(t, verifyAuthHash("test:auth:other-owner", fields, []string{"RemainQuota"}))
	fields["RemainQuota"] = "30"
	require.NoError(t, verifyAuthHash(key, fields, []string{"RemainQuota"}), "atomic quota changes are not metadata tampering")
	fields["CacheExpiresAt"] = strconv.FormatInt(time.Now().Add(-time.Second).UnixMilli(), 10)
	fields["CacheMAC"], err = authHashMAC(key, fields, []string{"RemainQuota"})
	require.NoError(t, err)
	require.Error(t, verifyAuthHash(key, fields, []string{"RemainQuota"}), "a valid but expired signed snapshot cannot be replayed")
}

func TestAuthCacheOutageIsNotARepairableHash(t *testing.T) {
	previousClient := RDB
	client := redis.NewClient(&redis.Options{Addr: "isolated-test.invalid:6379", MaxRetries: -1,
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			return nil, errors.New("simulated Redis outage")
		}})
	RDB = client
	t.Cleanup(func() { RDB = previousClient; _ = client.Close() })
	err := RedisHGetAuthObj("test:outage", &struct{ Id int }{})
	require.Error(t, err)
	require.False(t, errors.Is(err, ErrAuthCacheInvalid), "an outage must not trigger foreground repair")
}
