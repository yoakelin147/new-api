package service

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const seedanceAssetBindingKey = "seedance_asset_binding"

var ErrSeedanceAssetUnavailable = errors.New("素材不可用、未审核通过或不属于当前账号")

func SeedanceAssetChannelEnabled(ch *model.Channel) bool {
	return ch != nil && ch.Type == constant.ChannelTypeDoubaoVideo && ch.Status == common.ChannelStatusEnabled && !ch.ChannelInfo.IsMultiKey && strings.TrimSpace(ch.Key) != "" && !strings.ContainsAny(ch.Key, "\r\n") && ch.GetBaseURL() != "" && ch.GetSetting().SeedanceAssetSupplierPath() != ""
}

func SeedanceAssetAccountHash(base, path, key string) string {
	digest := sha256.Sum256([]byte(strings.TrimRight(base, "/") + "\x00" + path + "\x00" + strings.TrimSpace(key)))
	return hex.EncodeToString(digest[:])
}

func SeedanceAssetChannelMatches(ch *model.Channel, id int, account string) bool {
	return SeedanceAssetChannelEnabled(ch) && ch.Id == id && SeedanceAssetAccountHash(ch.GetBaseURL(), ch.GetSetting().SeedanceAssetSupplierPath(), ch.Key) == account
}

func SeedanceAssetModelAllowed(c *gin.Context, name string) bool {
	if !common.GetContextKeyBool(c, constant.ContextKeyTokenModelLimitEnabled) {
		return true
	}
	models, _ := common.GetContextKeyType[map[string]bool](c, constant.ContextKeyTokenModelLimit)
	return models[ratio_setting.FormatMatchingModelName(name)]
}

func LoadSeedanceAssetChannel(c *gin.Context, item *model.SeedanceAsset) (*model.Channel, error) {
	ch, err := model.CacheGetChannel(item.ChannelID)
	if err != nil || !SeedanceAssetChannelMatches(ch, item.ChannelID, item.AccountHash) || !SeedanceAssetModelAllowed(c, item.Model) {
		return nil, ErrSeedanceAssetUnavailable
	}
	groups := GetTokenGroupChain(c)
	if len(groups) == 0 {
		using := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
		groups = []string{using}
		if using == "auto" {
			groups = GetUserAutoGroup(common.GetContextKeyString(c, constant.ContextKeyUserGroup))
		}
	}
	if !model.IsChannelEnabledForAnyGroupModel(groups, item.Model, ch.Id) {
		return nil, ErrSeedanceAssetUnavailable
	}
	return ch, nil
}

type seedanceAssetBinding struct {
	channelID int
	account   string
	assets    map[string]*model.SeedanceAsset
}

// PrepareSeedanceAssetReferences pins managed asset URLs before picking a video channel.
func PrepareSeedanceAssetReferences(c *gin.Context) error {
	if c.Request.Method != http.MethodPost || c.Request.URL.Path != constant.DoubaoVideoTaskPath || c.GetInt("id") <= 0 {
		return nil
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return err
	}
	raw, err := storage.Bytes()
	if err != nil {
		return err
	}
	binding := seedanceAssetBinding{assets: map[string]*model.SeedanceAsset{}}
	for _, item := range gjson.GetBytes(raw, "content").Array() {
		kind := item.Get("type").String()
		if kind != "image_url" && kind != "video_url" && kind != "audio_url" {
			continue
		}
		id, ok := seedanceAssetReferenceID(item.Get(kind + ".url").String())
		if !ok {
			continue
		}
		if !strings.HasPrefix(id, model.SeedanceAssetIDPrefix) {
			continue
		}
		if _, ok := binding.assets[id]; ok {
			continue
		}
		if len(binding.assets) >= 32 || len(id) != len(model.SeedanceAssetIDPrefix)+32 {
			return fmt.Errorf("平台素材引用数量或 ID 超出限制")
		}
		if model.DB == nil {
			return ErrSeedanceAssetUnavailable
		}
		asset, err := model.FindSeedanceAsset(c.GetInt("id"), model.SeedanceAssetKind, id)
		if err != nil || asset.Status != "Active" {
			return ErrSeedanceAssetUnavailable
		}
		if _, err := LoadSeedanceAssetChannel(c, asset); err != nil {
			return err
		}
		if binding.channelID != 0 && (binding.channelID != asset.ChannelID || binding.account != asset.AccountHash) {
			return fmt.Errorf("同一视频任务不能混用不同素材库的素材")
		}
		binding.channelID, binding.account = asset.ChannelID, asset.AccountHash
		binding.assets[id] = asset
	}
	if binding.channelID != 0 {
		c.Set(seedanceAssetBindingKey, &binding)
	}
	return nil
}

// RewriteSeedanceAssetReferences validates the final video body before replacing
// public IDs. Legacy references remain available on channels not opted in.
func RewriteSeedanceAssetReferences(c *gin.Context, info *relaycommon.RelayInfo, body map[string]any) (map[string]any, error) {
	value, _ := c.Get(seedanceAssetBindingKey)
	binding, _ := value.(*seedanceAssetBinding)
	supplier := info.ChannelSetting.SeedanceAssetSupplierPath()
	if binding != nil && (binding.channelID != info.ChannelId || binding.account != SeedanceAssetAccountHash(info.ChannelBaseUrl, supplier, info.ApiKey)) {
		return nil, ErrSeedanceAssetUnavailable
	}
	content, isArray := body["content"].([]any)
	if supplier != "" {
		if !isArray {
			return nil, fmt.Errorf("content 必须为数组")
		}
		for key, value := range body {
			if key != "content" && key != "prompt" && containsSeedanceAssetURL(value) {
				return nil, fmt.Errorf("平台素材必须在 content 的媒体 URL 中引用")
			}
		}
	}
	var rewritten []any
	used := map[string]bool{}
	for i, item := range content {
		object, _ := item.(map[string]any)
		kind, _ := object["type"].(string)
		media, _ := object[kind].(map[string]any)
		source, _ := media["url"].(string)
		if supplier != "" {
			for key, value := range object {
				if (kind == "image_url" || kind == "video_url" || kind == "audio_url") && key == kind {
					for mediaKey, mediaValue := range media {
						if mediaKey != "url" && containsSeedanceAssetURL(mediaValue) {
							return nil, ErrSeedanceAssetUnavailable
						}
					}
				} else if !(kind == "text" && key == "text") && containsSeedanceAssetURL(value) {
					return nil, ErrSeedanceAssetUnavailable
				}
			}
		}
		id, ok := seedanceAssetReferenceID(source)
		if !ok {
			continue
		}
		if binding == nil {
			if supplier != "" || strings.HasPrefix(id, model.SeedanceAssetIDPrefix) {
				return nil, ErrSeedanceAssetUnavailable
			}
			continue
		}
		asset := binding.assets[id]
		if asset == nil || strings.ToLower(asset.AssetType)+"_url" != kind {
			return nil, ErrSeedanceAssetUnavailable
		}
		if rewritten == nil {
			rewritten = append([]any(nil), content...)
		}
		replacement := make(map[string]any, len(object))
		for key, v := range object {
			replacement[key] = v
		}
		newMedia := make(map[string]any, len(media))
		for key, v := range media {
			newMedia[key] = v
		}
		newMedia["url"] = "asset://" + asset.UpstreamID
		replacement[kind] = newMedia
		used[id] = true
		rewritten[i] = replacement
	}
	if binding != nil && len(used) != len(binding.assets) {
		return nil, fmt.Errorf("当前模型配置无法处理所选素材")
	}
	if rewritten != nil {
		copy := make(map[string]any, len(body))
		for key, v := range body {
			copy[key] = v
		}
		copy["content"] = rewritten
		return copy, nil
	}
	return body, nil
}

func SeedanceAssetBindingAccount(c *gin.Context) string {
	value, _ := c.Get(seedanceAssetBindingKey)
	if binding, ok := value.(*seedanceAssetBinding); ok {
		return binding.account
	}
	return ""
}

func seedanceAssetReferenceID(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if len(value) < 6 || !strings.EqualFold(value[:6], "asset:") {
		return "", false
	}
	return strings.TrimPrefix(value[6:], "//"), true
}

func containsSeedanceAssetURL(value any) bool {
	switch v := value.(type) {
	case string:
		_, ok := seedanceAssetReferenceID(v)
		return ok
	case []any:
		for _, item := range v {
			if containsSeedanceAssetURL(item) {
				return true
			}
		}
	case map[string]any:
		for _, item := range v {
			if containsSeedanceAssetURL(item) {
				return true
			}
		}
	}
	return false
}
