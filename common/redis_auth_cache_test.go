package common

import (
	"context"
	"errors"
	"fmt"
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

func TestAuthCacheGroupRoutingRoundTripAndTamperProtection(t *testing.T) {
	type routingMetadata struct {
		Id                      int
		GroupChain              string
		GroupChannelPreferences string
	}
	want := routingMetadata{Id: 7, GroupChain: `["kimi","default"]`, GroupChannelPreferences: `{"kimi":2}`}
	fields := map[string]string{}
	for key, value := range redisHashFields(&want) {
		fields[key] = fmt.Sprint(value)
	}
	var got routingMetadata
	require.NoError(t, redisHashIntoObject(fields, &got))
	require.Equal(t, want, got)
	fields["CacheExpiresAt"] = strconv.FormatInt(time.Now().Add(time.Minute).UnixMilli(), 10)
	mac, err := authHashMAC("routing:test", fields, nil)
	require.NoError(t, err)
	fields["CacheMAC"] = mac
	require.NoError(t, verifyAuthHash("routing:test", fields, nil))
	for _, key := range []string{"GroupChain", "GroupChannelPreferences"} {
		original := fields[key]
		fields[key] = "tampered"
		require.Error(t, verifyAuthHash("routing:test", fields, nil))
		fields[key] = original
	}
}

type authCacheCommandCapture struct {
	commands [][]interface{}
	stop     error
}

func (h *authCacheCommandCapture) BeforeProcess(ctx context.Context, cmd redis.Cmder) (context.Context, error) {
	h.commands = append(h.commands, cmd.Args())
	return ctx, h.stop
}
func (h *authCacheCommandCapture) AfterProcess(context.Context, redis.Cmder) error { return nil }
func (h *authCacheCommandCapture) BeforeProcessPipeline(ctx context.Context, _ []redis.Cmder) (context.Context, error) {
	return ctx, h.stop
}
func (h *authCacheCommandCapture) AfterProcessPipeline(context.Context, []redis.Cmder) error {
	return nil
}

// Unlike a single-node Redis emulator, inspecting the emitted Lua key count
// protects against reintroducing multi-slot auth cache transactions.
func TestAuthCacheLuaUsesOneRedisKey(t *testing.T) {
	previousClient := RDB
	client := redis.NewClient(&redis.Options{Addr: "capture-only.invalid:6379"})
	hook := &authCacheCommandCapture{stop: errors.New("capture-only")}
	client.AddHook(hook)
	RDB = client
	t.Cleanup(func() { RDB = previousClient; _ = client.Close() })
	for _, key := range []string{"user:5", "token:test-hash"} {
		for _, write := range []func(string, interface{}, time.Duration, ...string) error{RedisHSetAuthObj, RedisHRepairAuthObj} {
			err := write(key, &struct {
				Id    int
				Quota int
			}{Id: 5, Quota: 100}, time.Minute, "Quota")
			require.ErrorIs(t, err, hook.stop)
			args := hook.commands[len(hook.commands)-1]
			require.Equal(t, "evalsha", args[0])
			require.Equal(t, "1", fmt.Sprint(args[2]))
			require.Equal(t, key, args[3])
		}
	}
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
