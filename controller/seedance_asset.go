package controller

import (
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

type seedanceAssetRequest struct {
	Model       string  `json:"model"`
	ID          string  `json:"Id"`
	GroupID     string  `json:"GroupId"`
	Name        *string `json:"Name"`
	Description *string `json:"Description"`
	URL         string  `json:"URL"`
	AssetType   string  `json:"AssetType"`
	GroupType   string  `json:"GroupType"`
	ProjectName string  `json:"ProjectName"`
	Page        int     `json:"PageNumber"`
	Size        int     `json:"PageSize"`
	Filter      struct {
		GroupType string   `json:"GroupType"`
		GroupIDs  []string `json:"GroupIds"`
	} `json:"Filter"`
}

func seedanceAssetError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"type": "seedance_asset_error", "code": code, "message": message}})
}

func seedanceAssetOK(c *gin.Context, action string, result any) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"ResponseMetadata": gin.H{"RequestId": c.GetString(common.RequestIdKey), "Action": action, "Version": dto.SeedanceAssetsVersion}, "Result": result})
}

// SeedanceAssetLibrary exposes virtual-asset operations without exposing a shared supplier's library.
func SeedanceAssetLibrary(c *gin.Context) {
	action := c.Param("action")
	if action == "" {
		action = c.Query("Action")
	}
	if action == "" || (c.Query("Action") != "" && c.Query("Action") != action) || (c.Query("Version") != "" && c.Query("Version") != dto.SeedanceAssetsVersion) {
		seedanceAssetError(c, http.StatusBadRequest, "invalid_action", "请指定受支持的 Action；Version 必须为 2024-01-01")
		return
	}
	var kind string
	switch action {
	case "CreateAssetGroup", "GetAssetGroup", "UpdateAssetGroup", "DeleteAssetGroup", "ListAssetGroups":
		kind = model.SeedanceAssetGroupKind
	case "CreateAsset", "GetAsset", "UpdateAsset", "DeleteAsset", "ListAssets":
		kind = model.SeedanceAssetKind
	default:
		seedanceAssetError(c, http.StatusBadRequest, "unsupported_action", "只支持虚拟人像素材库操作")
		return
	}
	const bodyLimit = 16 << 10
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, bodyLimit+1))
	var req seedanceAssetRequest
	if len(raw) > bodyLimit {
		seedanceAssetError(c, http.StatusRequestEntityTooLarge, "invalid_request", "素材库请求体最大 16 KiB")
		return
	}
	raw = []byte(strings.TrimSpace(string(raw)))
	if err != nil || (len(raw) != 0 && (raw[0] != '{' || common.Unmarshal(raw, &req) != nil)) || c.GetInt("id") <= 0 {
		seedanceAssetError(c, http.StatusBadRequest, "invalid_request", "请求体必须为 JSON 对象")
		return
	}
	req.Model, req.ID, req.GroupID = strings.TrimSpace(req.Model), strings.TrimSpace(req.ID), strings.TrimSpace(req.GroupID)
	if len(req.Model) > 255 {
		seedanceAssetError(c, 400, "invalid_request", "model 长度不能超过 255 字节")
		return
	}
	if req.GroupType != "" && req.GroupType != "AIGC" || req.ProjectName != "" && req.ProjectName != "default" || req.Filter.GroupType != "" && req.Filter.GroupType != "AIGC" {
		seedanceAssetError(c, http.StatusBadRequest, "invalid_request", "仅支持 AIGC 虚拟人像素材和 default 项目")
		return
	}
	if strings.HasPrefix(action, "List") {
		listSeedanceAssets(c, action, kind, req)
		return
	}
	if (req.Name != nil && (strings.TrimSpace(*req.Name) == "" || utf8.RuneCountInString(*req.Name) > 64)) || (req.Description != nil && utf8.RuneCountInString(*req.Description) > 300) {
		seedanceAssetError(c, http.StatusBadRequest, "invalid_request", "Name 须为 1–64 字符，Description 须不超过 300 字符")
		return
	}
	supplierBody := map[string]any{"ProjectName": "default"}
	if req.Name != nil {
		supplierBody["Name"] = *req.Name
	}
	if req.Description != nil && kind == model.SeedanceAssetGroupKind {
		supplierBody["Description"] = *req.Description
	}
	var item *model.SeedanceAsset
	var ch *model.Channel
	creating := strings.HasPrefix(action, "Create")
	switch action {
	case "CreateAssetGroup":
		if req.Name == nil || req.Model == "" {
			seedanceAssetError(c, 400, "invalid_request", "创建素材组必须填写 model 和 Name")
			return
		}
		if !service.SeedanceAssetModelAllowed(c, req.Model) {
			seedanceAssetError(c, 403, "model_forbidden", "当前 API Key 无权访问该模型")
			return
		}
		ch, _, err = service.CacheGetRandomSatisfiedChannel(&service.RetryParam{Ctx: c, ModelName: req.Model, TokenGroup: common.GetContextKeyString(c, constant.ContextKeyUsingGroup), ChannelFilter: service.SeedanceAssetChannelEnabled})
		if err != nil || ch == nil {
			seedanceAssetError(c, 503, "asset_library_unavailable", "该模型的素材库暂不可用")
			return
		}
		item = &model.SeedanceAsset{UserID: c.GetInt("id"), Kind: kind, Model: req.Model, ChannelID: ch.Id, AccountHash: service.SeedanceAssetAccountHash(ch.GetBaseURL(), ch.GetSetting().SeedanceAssetSupplierPath(), ch.Key)}
		supplierBody["GroupType"] = "AIGC"
	case "CreateAsset":
		if !validSeedanceAssetMediaURL(req.URL) || (req.AssetType != "Image" && req.AssetType != "Video" && req.AssetType != "Audio") {
			seedanceAssetError(c, 400, "invalid_request", "URL 必须为公网 HTTP(S) 媒体地址，AssetType 必须为 Image、Video 或 Audio")
			return
		}
		group, provider := loadOwnedSeedanceAsset(c, model.SeedanceAssetGroupKind, req.GroupID)
		if group == nil {
			return
		}
		ch = provider
		item = &model.SeedanceAsset{UserID: group.UserID, Kind: kind, Model: group.Model, ChannelID: group.ChannelID, AccountHash: group.AccountHash, GroupID: group.ID, AssetType: req.AssetType, Status: "Processing"}
		supplierBody["GroupId"], supplierBody["URL"], supplierBody["AssetType"] = group.UpstreamID, req.URL, req.AssetType
	default:
		item, ch = loadOwnedSeedanceAsset(c, kind, req.ID)
		if item == nil {
			return
		}
		supplierBody["Id"] = item.UpstreamID
		if strings.HasPrefix(action, "Update") {
			patch := map[string]any{}
			if req.Name != nil {
				patch["name"] = *req.Name
			}
			if req.Description != nil && kind == model.SeedanceAssetGroupKind {
				patch["description"] = *req.Description
			}
			if len(patch) == 0 {
				seedanceAssetError(c, 400, "invalid_request", "请选择要更新的字段")
				return
			}
			if err := model.DB.Model(item).Where("user_id = ?", item.UserID).Updates(patch).Error; err != nil {
				seedanceAssetError(c, 500, "asset_storage_error", "无法更新素材记录")
				return
			}
			seedanceAssetOK(c, action, gin.H{"Id": item.ID})
			return
		}
		if action == "DeleteAssetGroup" {
			hasAssets, err := item.HasAssets()
			if err != nil {
				seedanceAssetError(c, 500, "asset_storage_error", "无法检查素材组")
				return
			}
			if hasAssets {
				seedanceAssetError(c, 409, "asset_group_not_empty", "请先删除组内素材")
				return
			}
		}
	}
	if creating {
		prefix := model.SeedanceAssetIDPrefix
		if kind == model.SeedanceAssetGroupKind {
			prefix = model.SeedanceGroupIDPrefix
		}
		id, err := common.GenerateRandomCharsKey(32)
		if err != nil {
			seedanceAssetError(c, 500, "asset_storage_error", "无法生成素材 ID")
			return
		}
		item.ID = prefix + id
	}
	if req.Name != nil && creating {
		item.Name = *req.Name
	}
	if req.Description != nil && kind == model.SeedanceAssetGroupKind && creating {
		item.Description = *req.Description
	}
	result, status, err := service.CallSeedanceAssetSupplier(c.Request.Context(), ch, action, supplierBody)
	if err != nil {
		switch status {
		case 400, 422:
			seedanceAssetError(c, 400, "asset_request_rejected", "素材操作未通过，请检查地址和参数")
		case 404:
			seedanceAssetError(c, 404, "asset_not_found", "素材不存在或已删除")
		case 409:
			seedanceAssetError(c, 409, "asset_conflict", "素材或素材组当前不可删除")
		case 429:
			seedanceAssetError(c, 429, "asset_rate_limited", "请求过于频繁，请稍后再试")
		default:
			seedanceAssetError(c, 502, "asset_service_error", "素材服务暂不可用；创建结果未知时请先查询，不要自动重试")
		}
		return
	}
	if creating {
		if !validSeedanceUpstreamID(result.ID) {
			seedanceAssetError(c, 502, "asset_service_error", "素材服务未返回有效的记录，请稍后查看列表")
			return
		}
		item.UpstreamID = result.ID
		if err := model.DB.Create(item).Error; err != nil {
			seedanceAssetError(c, 500, "asset_storage_error", "平台未能保存素材记录；请联系平台支持，不要重复提交")
			return
		}
		seedanceAssetOK(c, action, gin.H{"Id": item.ID})
		return
	}
	if result.ID != "" && result.ID != item.UpstreamID || strings.HasPrefix(action, "Get") && result.ID == "" {
		seedanceAssetError(c, 502, "asset_service_error", "素材记录暂无法确认，请稍后查询")
		return
	}
	if strings.HasPrefix(action, "Delete") {
		if err := item.Delete(); err != nil {
			seedanceAssetError(c, 500, "asset_storage_error", "无法更新已删除素材的记录")
			return
		}
		seedanceAssetOK(c, action, gin.H{"Id": item.ID})
		return
	}
	if action == "GetAsset" {
		if result.Status != "Processing" && result.Status != "Active" && result.Status != "Failed" {
			seedanceAssetError(c, 502, "asset_service_error", "审核状态暂不可用，请稍后查询")
			return
		}
		if err := item.SaveStatus(result.Status); err != nil {
			seedanceAssetError(c, 500, "asset_storage_error", "无法保存素材状态")
			return
		}
		item.Status = result.Status
	}
	seedanceAssetOK(c, action, item)
}

func loadOwnedSeedanceAsset(c *gin.Context, kind, id string) (*model.SeedanceAsset, *model.Channel) {
	prefix := model.SeedanceAssetIDPrefix
	if kind == model.SeedanceAssetGroupKind {
		prefix = model.SeedanceGroupIDPrefix
	}
	if !strings.HasPrefix(id, prefix) || len(id) != len(prefix)+32 {
		seedanceAssetError(c, 400, "invalid_asset_id", "请使用平台返回的素材或素材组 ID")
		return nil, nil
	}
	item, err := model.FindSeedanceAsset(c.GetInt("id"), kind, id)
	if err != nil {
		if model.IsSeedanceAssetMissing(err) {
			seedanceAssetError(c, 404, "asset_not_found", "素材不存在或不属于当前账号")
		} else {
			seedanceAssetError(c, 500, "asset_storage_error", "无法查询素材记录")
		}
		return nil, nil
	}
	ch, err := service.LoadSeedanceAssetChannel(c, item)
	if err != nil {
		seedanceAssetError(c, 403, "asset_library_unavailable", "当前 API Key 无权使用此素材，或素材服务暂不可用")
		return nil, nil
	}
	return item, ch
}

func listSeedanceAssets(c *gin.Context, action, kind string, req seedanceAssetRequest) {
	if req.Page == 0 {
		req.Page = 1
	}
	if req.Size == 0 {
		req.Size = 20
	}
	if req.Page < 1 || req.Page > 10000 || req.Size < 1 || req.Size > 100 || len(req.Filter.GroupIDs) > 1 {
		seedanceAssetError(c, 400, "invalid_request", "PageNumber 范围 1–10000，PageSize 范围 1–100；一次最多按一个素材组筛选")
		return
	}
	if req.GroupID == "" && len(req.Filter.GroupIDs) == 1 {
		req.GroupID = req.Filter.GroupIDs[0]
	}
	if req.GroupID != "" {
		if kind != model.SeedanceAssetKind {
			seedanceAssetError(c, 400, "invalid_request", "GroupId 仅用于列举素材")
			return
		}
		if item, _ := loadOwnedSeedanceAsset(c, model.SeedanceAssetGroupKind, req.GroupID); item == nil {
			return
		}
	}
	var allowed []string
	if common.GetContextKeyBool(c, constant.ContextKeyTokenModelLimitEnabled) {
		allowed = []string{}
		limits, _ := common.GetContextKeyType[map[string]bool](c, constant.ContextKeyTokenModelLimit)
		for name, enabled := range limits {
			if enabled {
				allowed = append(allowed, name)
			}
		}
	}
	items, total, err := model.ListSeedanceAssets(model.SeedanceAsset{UserID: c.GetInt("id"), Kind: kind, Model: req.Model, GroupID: req.GroupID}, allowed, req.Page, req.Size)
	if err != nil {
		seedanceAssetError(c, 500, "asset_storage_error", "无法列举素材记录")
		return
	}
	seedanceAssetOK(c, action, gin.H{"Items": items, "TotalCount": total, "PageNumber": req.Page, "PageSize": req.Size})
}

func validSeedanceAssetMediaURL(raw string) bool {
	if len(raw) == 0 || len(raw) > 8192 {
		return false
	}
	parsed, err := url.ParseRequestURI(raw)
	if err != nil || parsed.User != nil || parsed.Fragment != "" || !parsed.IsAbs() || parsed.Hostname() == "" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || !strings.ContainsAny(host, ".:") || strings.Contains(host, "%") {
		return false
	}
	if net.ParseIP(host) == nil && !strings.ContainsAny(host, "abcdefghijklmnopqrstuvwxyz") {
		return false
	}
	return common.ValidateURLWithFetchSetting(raw, true, false, false, false, nil, nil, []string{"80", "443"}, false) == nil
}

func validSeedanceUpstreamID(id string) bool {
	if len(id) == 0 || len(id) > 255 {
		return false
	}
	for _, r := range id {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
