package common

import (
	"context"
	"crypto/hmac"
	"errors"
	"strconv"
	"time"

	"github.com/go-redis/redis/v8"
)

// ErrAuthCacheInvalid distinguishes repairable hashes from Redis outages.
var ErrAuthCacheInvalid = errors.New("authentication cache is untrusted")

// Auth cache signatures cover metadata, its Redis key and an absolute deadline.
// Atomic accounting counters remain mutable, as in upstream rc.48.
func authHashMAC(key string, fields map[string]string, counters []string) (string, error) {
	if CryptoSecret == "" {
		return "", errors.New("authentication cache signing key is empty")
	}
	metadata := make(map[string]string, len(fields))
	for name, value := range fields {
		if name != "CacheMAC" {
			metadata[name] = value
		}
	}
	for _, name := range counters {
		delete(metadata, name)
	}
	payload, err := Marshal(metadata)
	if err != nil {
		return "", err
	}
	return GenerateHMACWithKey([]byte("auth-cache-v1:"+CryptoSecret), key+"\x00"+string(payload)), nil
}

func verifyAuthHash(key string, fields map[string]string, counters []string) error {
	expiresAt, err := strconv.ParseInt(fields["CacheExpiresAt"], 10, 64)
	if err != nil || expiresAt <= time.Now().UnixMilli() {
		return errors.New("authentication cache deadline is missing or expired")
	}
	mac, err := authHashMAC(key, fields, counters)
	if err != nil {
		return err
	}
	if !hmac.Equal([]byte(mac), []byte(fields["CacheMAC"])) {
		return errors.New("authentication cache integrity check failed")
	}
	return nil
}

// RedisHGetAuthObj verifies the same hash snapshot it decodes. Callers must
// fall back to the database on failure, never to unverified cache metadata.
func RedisHGetAuthObj(key string, obj interface{}, counters ...string) error {
	if RDB == nil {
		return errors.New("authentication cache client is unavailable")
	}
	fields, err := RDB.HGetAll(context.Background(), key).Result()
	if err != nil {
		return err
	}
	if err := verifyAuthHash(key, fields, counters); err != nil {
		return errors.Join(ErrAuthCacheInvalid, err)
	}
	if err := redisHashIntoObject(fields, obj); err != nil {
		return errors.Join(ErrAuthCacheInvalid, err)
	}
	return nil
}

// RedisHSetAuthObj signs only database snapshots, never client-provided objects.
func RedisHSetAuthObj(key string, obj interface{}, expiration time.Duration, counters ...string) error {
	return writeAuthHash(key, obj, expiration, nil, counters)
}

// RedisHRepairAuthObj atomically replaces invalid metadata but preserves valid
// live quota counters so a delayed database read cannot undo a reservation.
func RedisHRepairAuthObj(key string, obj interface{}, expiration time.Duration, counters ...string) error {
	return writeAuthHash(key, obj, expiration, counters, counters)
}

var writeAuthHashScript = redis.NewScript(`
local saved = {}
local count = tonumber(ARGV[1])
for i = 1, count do
  local field = ARGV[i + 1]
  local value = redis.call('HGET', KEYS[1], field)
  local number = tonumber(value)
  local limit = field == 'AccessedTime' and 9007199254740991 or 2147483647
  if value and string.match(value, '^%-?%d+$') and number and math.abs(number) <= limit then
    saved[field] = value
  end
end
redis.call('DEL', KEYS[1])
for i = count + 2, #ARGV, 2 do
  redis.call('HSET', KEYS[1], ARGV[i], saved[ARGV[i]] or ARGV[i + 1])
end
redis.call('PEXPIREAT', KEYS[1], redis.call('HGET', KEYS[1], 'CacheExpiresAt'))
return 1`)

func writeAuthHash(key string, obj interface{}, expiration time.Duration, preserve, counters []string) error {
	if RDB == nil {
		return errors.New("authentication cache client is unavailable")
	}
	if expiration <= 0 {
		return errors.New("authentication cache requires a positive lifetime")
	}
	values := redisHashFields(obj)
	fields := make(map[string]string, len(values)+2)
	for name, value := range values {
		fields[name] = value.(string)
	}
	fields["CacheExpiresAt"] = strconv.FormatInt(time.Now().Add(expiration).UnixMilli(), 10)
	mac, err := authHashMAC(key, fields, counters)
	if err != nil {
		return err
	}
	fields["CacheMAC"] = mac
	args := make([]interface{}, 0, 1+len(preserve)+2*len(fields))
	args = append(args, len(preserve))
	for _, name := range preserve {
		args = append(args, name)
	}
	for name, value := range fields {
		args = append(args, name, value)
	}
	return writeAuthHashScript.Run(context.Background(), RDB, []string{key}, args...).Err()
}
