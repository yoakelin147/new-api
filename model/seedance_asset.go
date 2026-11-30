package model

import (
	"errors"

	"gorm.io/gorm"
)

const (
	SeedanceAssetGroupKind = "group"
	SeedanceAssetKind      = "asset"
	SeedanceGroupIDPrefix  = "seedgroup_"
	SeedanceAssetIDPrefix  = "seedasset_"
)

// SeedanceAsset records ownership of a supplier resource. IDs returned to callers
// are platform IDs; secrets and source media are never stored here.
type SeedanceAsset struct {
	ID          string `json:"Id" gorm:"size:64;primaryKey"`
	UserID      int    `json:"-" gorm:"index:idx_seedance_asset_owner,priority:1"`
	Kind        string `json:"-" gorm:"size:8;index:idx_seedance_asset_owner,priority:2"`
	Model       string `json:"Model" gorm:"size:255"`
	ChannelID   int    `json:"-"`
	AccountHash string `json:"-" gorm:"size:64"`
	UpstreamID  string `json:"-" gorm:"size:255"`
	GroupID     string `json:"GroupId,omitempty" gorm:"size:64;index"`
	Name        string `json:"Name" gorm:"size:64"`
	Description string `json:"Description,omitempty" gorm:"size:300"`
	AssetType   string `json:"AssetType,omitempty" gorm:"size:10"`
	Status      string `json:"Status,omitempty" gorm:"size:16"`
	CreatedAt   int64  `json:"CreatedAt"`
	UpdatedAt   int64  `json:"UpdatedAt"`
}

func FindSeedanceAsset(userID int, kind, id string) (*SeedanceAsset, error) {
	var item SeedanceAsset
	err := DB.Where("id = ? AND user_id = ? AND kind = ?", id, userID, kind).Take(&item).Error
	return &item, err
}

func ListSeedanceAssets(filter SeedanceAsset, allowedModels []string, page, size int) ([]SeedanceAsset, int64, error) {
	query := DB.Model(&SeedanceAsset{}).Where("user_id = ? AND kind = ?", filter.UserID, filter.Kind).Where(&SeedanceAsset{Model: filter.Model, GroupID: filter.GroupID})
	if allowedModels != nil {
		query = query.Where("model IN ?", allowedModels)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := make([]SeedanceAsset, 0)
	err := query.Order("created_at DESC, id DESC").Limit(size).Offset((page - 1) * size).Find(&items).Error
	return items, total, err
}

func (item *SeedanceAsset) SaveStatus(status string) error {
	if item.Status == status {
		return nil
	}
	return DB.Model(item).Where("user_id = ? AND status = ?", item.UserID, item.Status).Update("status", status).Error
}

func (item *SeedanceAsset) Delete() error {
	return DB.Where("user_id = ?", item.UserID).Delete(item).Error
}

func (item *SeedanceAsset) HasAssets() (bool, error) {
	var count int64
	err := DB.Model(&SeedanceAsset{}).Where("group_id = ? AND user_id = ?", item.ID, item.UserID).Count(&count).Error
	return count != 0, err
}

// IsSeedanceAssetMissing avoids leaking whether another customer owns a resource.
func IsSeedanceAssetMissing(err error) bool { return errors.Is(err, gorm.ErrRecordNotFound) }
