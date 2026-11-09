package model

import (
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
)

func cacheSetToken(token Token) error {
	// Update callers can hold partial/client objects; sign the persisted row only.
	var authoritative Token
	if err := DB.First(&authoritative, token.Id).Error; err != nil {
		return err
	}
	return writeTokenAuthCache(authoritative, common.RedisHSetAuthObj)
}

func repairTokenAuthCache(token Token) error {
	return writeTokenAuthCache(token, common.RedisHRepairAuthObj)
}

func writeTokenAuthCache(token Token, write func(string, interface{}, time.Duration, ...string) error) error {
	key := common.GenerateHMAC(token.Key)
	token.Clean()
	err := write(fmt.Sprintf("token:%s", key), &token, time.Duration(common.RedisKeyCacheSeconds())*time.Second,
		"RemainQuota", "UsedQuota", "AccessedTime")
	if err != nil {
		return err
	}
	return nil
}

func cacheDeleteToken(key string) error {
	key = common.GenerateHMAC(key)
	err := common.RedisDelKey(fmt.Sprintf("token:%s", key))
	if err != nil {
		return err
	}
	return nil
}

func cacheIncrTokenQuota(key string, increment int64) error {
	key = common.GenerateHMAC(key)
	err := common.RedisHIncrBy(fmt.Sprintf("token:%s", key), constant.TokenFiledRemainQuota, increment)
	if err != nil {
		return err
	}
	return nil
}

func cacheDecrTokenQuota(key string, decrement int64) error {
	return cacheIncrTokenQuota(key, -decrement)
}

func cacheSetTokenField(key string, field string, value string) error {
	key = common.GenerateHMAC(key)
	err := common.RedisHSetField(fmt.Sprintf("token:%s", key), field, value)
	if err != nil {
		return err
	}
	return nil
}

// CacheGetTokenByKey 从缓存中获取 token，如果缓存中不存在，则从数据库中获取
func cacheGetTokenByKey(key string) (*Token, error) {
	hmacKey := common.GenerateHMAC(key)
	if !common.RedisEnabled {
		return nil, fmt.Errorf("redis is not enabled")
	}
	var token Token
	err := common.RedisHGetAuthObj(fmt.Sprintf("token:%s", hmacKey), &token, "RemainQuota", "UsedQuota", "AccessedTime")
	if err != nil {
		return nil, err
	}
	if token.Id <= 0 || token.UserId <= 0 || token.DeletedAt.Valid {
		return nil, fmt.Errorf("invalid token cache identity")
	}
	token.Key = key
	return &token, nil
}
