package model

import (
	"encoding/hex"
	"errors"
	"math"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ChannelProfitRatio struct {
	Id            int     `json:"id"`
	ChannelId     int     `json:"channel_id" gorm:"not null;uniqueIndex:idx_channel_profit_ratio_scope"`
	ModelName     string  `json:"model_name" gorm:"type:varchar(255);default:'';uniqueIndex:idx_channel_profit_ratio_scope"`
	Group         string  `json:"group" gorm:"type:varchar(64);default:'';uniqueIndex:idx_channel_profit_ratio_scope"`
	UpstreamRatio float64 `json:"upstream_ratio" gorm:"not null;default:0"`
	Enabled       bool    `json:"enabled" gorm:"not null;default:true"`
	Remark        string  `json:"remark" gorm:"type:varchar(255);default:''"`
	CreatedAt     int64   `json:"created_at" gorm:"bigint"`
	UpdatedAt     int64   `json:"updated_at" gorm:"bigint"`
	ChannelName   string  `json:"channel_name" gorm:"-"`
	Revision      string  `json:"revision,omitempty" gorm:"-"`
}

// Only management responses need an optimistic check. UpdatedAt alone is in
// seconds, so two edits in one second must still yield different revisions.
func (r ChannelProfitRatio) revision() string {
	r.ChannelName, r.Revision = "", ""
	data, err := common.Marshal(r)
	if err != nil {
		return ""
	}
	return hex.EncodeToString(common.Sha256Raw(data))
}

type ChannelProfitRatioInput struct {
	Id            int     `json:"id"`
	ChannelId     int     `json:"channel_id"`
	ModelName     string  `json:"model_name"`
	Group         string  `json:"group"`
	UpstreamRatio float64 `json:"upstream_ratio"`
	Enabled       bool    `json:"enabled"`
	Remark        string  `json:"remark"`
}

func ListChannelProfitRatios() ([]*ChannelProfitRatio, error) {
	var ratios []*ChannelProfitRatio
	if err := DB.Order("channel_id asc, model_name asc, " + commonGroupCol + " asc").Find(&ratios).Error; err != nil {
		common.SysError("failed to list channel profit ratios: " + err.Error())
		return nil, errors.New("查询渠道上游倍率失败")
	}
	channelIds := make(map[int]struct{})
	for _, ratio := range ratios {
		if ratio.ChannelId != 0 {
			channelIds[ratio.ChannelId] = struct{}{}
		}
	}
	names, err := getChannelNameMap(channelIds)
	if err != nil {
		return nil, err
	}
	for _, ratio := range ratios {
		ratio.ChannelName = names[ratio.ChannelId]
		ratio.Revision = ratio.revision()
	}
	return ratios, nil
}

func SaveChannelProfitRatio(input ChannelProfitRatioInput) (*ChannelProfitRatio, error) {
	if strings.TrimSpace(input.Group) != "" {
		return nil, errors.New("上游倍率仅支持渠道和模型，历史分组规则请通过合并或删除处理")
	}
	if input.Id < 0 {
		return nil, errors.New("无效的渠道上游倍率配置")
	}
	if input.ChannelId <= 0 {
		return nil, errors.New("渠道 ID 不能为空")
	}
	if input.UpstreamRatio < 0 || math.IsNaN(input.UpstreamRatio) || math.IsInf(input.UpstreamRatio, 0) {
		return nil, errors.New("上游倍率不能小于 0")
	}
	now := common.GetTimestamp()
	ratio := &ChannelProfitRatio{
		Id:            input.Id,
		ChannelId:     input.ChannelId,
		ModelName:     strings.TrimSpace(input.ModelName),
		Group:         "",
		UpstreamRatio: input.UpstreamRatio,
		Enabled:       input.Enabled,
		Remark:        strings.TrimSpace(input.Remark),
		UpdatedAt:     now,
	}
	if ratio.Id == 0 {
		ratio.CreatedAt = now
		err := DB.Where("channel_id = ? AND model_name = ? AND "+commonGroupCol+" = ?", ratio.ChannelId, ratio.ModelName, ratio.Group).
			Assign(map[string]interface{}{
				"upstream_ratio": ratio.UpstreamRatio,
				"enabled":        ratio.Enabled,
				"remark":         ratio.Remark,
				"updated_at":     ratio.UpdatedAt,
			}).
			FirstOrCreate(ratio).Error
		if err != nil {
			common.SysError("failed to create channel profit ratio: " + err.Error())
			return nil, errors.New("保存渠道上游倍率失败")
		}
	} else {
		// Missing group in an old client's update must never promote a legacy rule.
		err := DB.Model(&ChannelProfitRatio{}).Where("id = ? AND "+commonGroupCol+" = ?", ratio.Id, "").Updates(map[string]interface{}{
			"channel_id":     ratio.ChannelId,
			"model_name":     ratio.ModelName,
			"upstream_ratio": ratio.UpstreamRatio,
			"enabled":        ratio.Enabled,
			"remark":         ratio.Remark,
			"updated_at":     ratio.UpdatedAt,
		}).Error
		if err != nil {
			common.SysError("failed to update channel profit ratio: " + err.Error())
			return nil, errors.New("保存渠道上游倍率失败")
		}
		if err := DB.Where(commonGroupCol+" = ?", "").First(ratio, ratio.Id).Error; err != nil {
			return nil, errors.New("规则不存在或属于历史分组规则，请刷新后重试")
		}
	}
	names, err := getChannelNameMap(map[int]struct{}{ratio.ChannelId: struct{}{}})
	if err != nil {
		return nil, err
	}
	ratio.ChannelName = names[ratio.ChannelId]
	ratio.Revision = ratio.revision()
	return ratio, nil
}

var errRatioChanged = errors.New("上游倍率规则已变化，请刷新后重新确认")

type ChannelProfitRatioMerge struct {
	Revision       string `json:"revision"`
	TargetRevision string `json:"target_revision"`
	Keep           string `json:"keep"`
}

// Lock and compare the exact rule shown to the administrator. No schema or
// data migration is needed, and legacy rules retain their original priority.
func changeProfitRatio(id int, revision string, change func(*gorm.DB, ChannelProfitRatio) error) error {
	if id <= 0 {
		return errors.New("无效的渠道上游倍率配置")
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		var source ChannelProfitRatio
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&source, id).Error; err != nil {
			return err
		}
		// Older clients may still delete ordinary channel rules by ID alone.
		if (source.Group != "" && revision == "") || (revision != "" && revision != source.revision()) {
			return errRatioChanged
		}
		return change(tx, source)
	})
	if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, errRatioChanged) {
		return errRatioChanged
	}
	if err != nil {
		common.SysError("failed to change channel profit ratio: " + err.Error())
		return errors.New("操作失败，请刷新上游倍率配置后重试")
	}
	return nil
}

func DeleteChannelProfitRatio(id int, revision string) error {
	return changeProfitRatio(id, revision, func(tx *gorm.DB, source ChannelProfitRatio) error {
		return tx.Delete(&source).Error
	})
}

func MergeChannelProfitRatio(id int, input ChannelProfitRatioMerge) error {
	if input.Revision == "" || (input.Keep != "legacy" && input.Keep != "current") {
		return errors.New("请确认要保留的倍率规则")
	}
	return changeProfitRatio(id, input.Revision, func(tx *gorm.DB, source ChannelProfitRatio) error {
		if source.Group == "" {
			return errRatioChanged
		}
		// Derive the target from the stored scope, never from a client-supplied ID.
		var target ChannelProfitRatio
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("channel_id = ? AND model_name = ? AND "+commonGroupCol+" = ?", source.ChannelId, source.ModelName, "").
			Take(&target).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if input.TargetRevision != "" || input.Keep != "legacy" {
				return errRatioChanged
			}
			return tx.Model(&source).Updates(map[string]any{"group": "", "updated_at": common.GetTimestamp()}).Error
		}
		if err != nil {
			return err
		}
		if input.TargetRevision == "" || target.revision() != input.TargetRevision || target.ModelName != source.ModelName {
			return errRatioChanged
		}
		if input.Keep == "legacy" {
			if err := tx.Model(&target).Updates(map[string]any{
				"upstream_ratio": source.UpstreamRatio, "enabled": source.Enabled,
				"remark": source.Remark, "updated_at": common.GetTimestamp(),
			}).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&source).Error
	})
}

func getEnabledChannelProfitRatios(channelIds map[int]struct{}) (map[int][]ChannelProfitRatio, error) {
	result := make(map[int][]ChannelProfitRatio)
	if len(channelIds) == 0 {
		return result, nil
	}
	ids := make([]int, 0, len(channelIds))
	for id := range channelIds {
		ids = append(ids, id)
	}
	var ratios []ChannelProfitRatio
	if err := DB.Where("enabled = ? AND channel_id IN ?", true, ids).Find(&ratios).Error; err != nil {
		common.SysError("failed to query channel profit ratios: " + err.Error())
		return nil, errors.New("查询渠道上游倍率失败")
	}
	for _, ratio := range ratios {
		result[ratio.ChannelId] = append(result[ratio.ChannelId], ratio)
	}
	for channelId := range result {
		sort.Slice(result[channelId], func(i, j int) bool {
			left := channelProfitRatioScore(result[channelId][i])
			right := channelProfitRatioScore(result[channelId][j])
			if left != right {
				return left > right
			}
			return result[channelId][i].Id < result[channelId][j].Id
		})
	}
	return result, nil
}

func channelProfitRatioScore(ratio ChannelProfitRatio) int {
	score := 0
	if ratio.ModelName != "" {
		score += 2
	}
	if ratio.Group != "" {
		score++
	}
	return score
}

func matchChannelProfitRatio(ratios []ChannelProfitRatio, modelName string, group string) (*ChannelProfitRatio, bool) {
	for i := range ratios {
		ratio := &ratios[i]
		if ratio.ModelName != "" && ratio.ModelName != modelName {
			continue
		}
		if ratio.Group != "" && ratio.Group != group {
			continue
		}
		return ratio, true
	}
	return nil, false
}
