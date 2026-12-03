package model

import (
	"context"
	"database/sql/driver"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
)

type SalesModelPrice struct {
	Configured           bool     `json:"configured"`
	QuotaType            int      `json:"quota_type"`
	ModelRatio           float64  `json:"model_ratio"`
	ModelPrice           float64  `json:"model_price"`
	CompletionRatio      float64  `json:"completion_ratio"`
	CacheRatio           *float64 `json:"cache_ratio,omitempty"`
	CreateCacheRatio     *float64 `json:"create_cache_ratio,omitempty"`
	ImageRatio           *float64 `json:"image_ratio,omitempty"`
	AudioRatio           *float64 `json:"audio_ratio,omitempty"`
	AudioCompletionRatio *float64 `json:"audio_completion_ratio,omitempty"`
	BillingMode          string   `json:"billing_mode,omitempty"`
	BillingExpr          string   `json:"billing_expr,omitempty"`
}

type SalesModelQuote struct {
	ModelName    string   `json:"model_name"`
	EnableGroups []string `json:"enable_groups"`
	Video        bool     `json:"video"`
	SalesModelPrice
}

type SalesModelGroup struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Ratio       float64 `json:"ratio"`
}

type SalesModelCatalog struct {
	Models []SalesModelQuote `json:"models"`
	Groups []SalesModelGroup `json:"groups"`
}

type SalesCatalogItem struct {
	ModelName    string
	EnableGroups []string
	pricing      Pricing
}

// GetSalesCatalogIndex keeps first paint and pagination independent from quote rendering.
func GetSalesCatalogIndex() ([]SalesCatalogItem, []SalesModelGroup) {
	usable, ratios := setting.GetUserUsableGroupsCopy(), ratio_setting.GetGroupRatioCopy()
	groups := make([]SalesModelGroup, 0, len(usable))
	public := make(map[string]bool, len(usable))
	for name, description := range usable {
		if ratio, ok := ratios[name]; ok && name != "auto" {
			groups = append(groups, SalesModelGroup{Name: name, Description: description, Ratio: ratio})
			public[name] = true
		}
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Name < groups[j].Name })
	pricing := GetPricing()
	items := make([]SalesCatalogItem, 0, len(pricing))
	for _, row := range pricing {
		item := SalesCatalogItem{ModelName: row.ModelName, pricing: row}
		for _, group := range row.EnableGroup {
			if public[group] {
				item.EnableGroups = append(item.EnableGroups, group)
			}
		}
		if len(item.EnableGroups) > 0 {
			slices.Sort(item.EnableGroups)
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ModelName < items[j].ModelName })
	return items, groups
}

func (item SalesCatalogItem) IsVideo() bool {
	if slices.Contains(item.pricing.SupportedEndpointTypes, constant.EndpointTypeOpenAIVideo) {
		return true
	}
	if item.pricing.BillingExpr == "" {
		return false
	}
	cfg, _ := billingexpr.ParseVideoConfig(item.pricing.BillingExpr)
	return cfg != nil
}

func (item SalesCatalogItem) Quote() SalesModelQuote {
	pricing := item.pricing
	quote := SalesModelQuote{ModelName: item.ModelName, EnableGroups: item.EnableGroups, Video: item.IsVideo()}
	switch {
	case pricing.BillingMode != "" && pricing.BillingExpr != "":
		quote.SalesModelPrice = SalesModelPrice{Configured: true, BillingMode: pricing.BillingMode, BillingExpr: pricing.BillingExpr}
	case pricing.QuotaType == 1:
		quote.SalesModelPrice = SalesModelPrice{Configured: true, QuotaType: pricing.QuotaType, ModelPrice: pricing.ModelPrice}
	default:
		if quote.Video {
			if fixed, ok := ratio_setting.GetDefaultModelPriceMap()[pricing.ModelName]; ok {
				quote.SalesModelPrice = SalesModelPrice{Configured: true, QuotaType: 1, ModelPrice: fixed}
				break
			}
		}
		if _, configured, _ := ratio_setting.GetModelRatio(pricing.ModelName); configured {
			quote.SalesModelPrice = SalesModelPrice{
				Configured: true, ModelRatio: pricing.ModelRatio, CompletionRatio: pricing.CompletionRatio,
				CacheRatio: pricing.CacheRatio, CreateCacheRatio: pricing.CreateCacheRatio, ImageRatio: pricing.ImageRatio,
				AudioRatio: pricing.AudioRatio, AudioCompletionRatio: pricing.AudioCompletionRatio,
			}
		}
	}
	return quote
}

func GetSalesModelCatalog() SalesModelCatalog {
	items, groups := GetSalesCatalogIndex()
	catalog := SalesModelCatalog{Models: make([]SalesModelQuote, 0, len(items)), Groups: groups}
	for _, item := range items {
		catalog.Models = append(catalog.Models, item.Quote())
	}
	return catalog
}

type SalesPriceValue struct {
	Price *SalesModelPrice `json:"price,omitempty"`
	Ratio *float64         `json:"ratio,omitempty"`
}

func (v SalesPriceValue) Value() (driver.Value, error) {
	data, err := common.Marshal(v)
	return string(data), err
}

func (v *SalesPriceValue) Scan(value any) error {
	switch data := value.(type) {
	case string:
		return common.UnmarshalJsonStr(data, v)
	case []byte:
		return common.Unmarshal(data, v)
	default:
		return fmt.Errorf("unexpected sales price snapshot type: %T", value)
	}
}

type SalesPriceChange struct {
	ID        int64           `json:"id" gorm:"primaryKey"`
	Kind      string          `json:"kind" gorm:"size:16;index:idx_sales_price_lookup,priority:1"`
	Name      string          `json:"name" gorm:"size:191;index:idx_sales_price_lookup,priority:2"`
	CreatedAt int64           `json:"created_at"`
	Before    SalesPriceValue `json:"before" gorm:"type:text"`
	After     SalesPriceValue `json:"after" gorm:"type:text"`
}

var salesPriceWriteMu sync.Mutex

// UpdateSalesTrackedOption captures effective displayed changes from the operator's save, not reloads on each node.
func UpdateSalesTrackedOption(key, value string) error {
	switch key {
	case "ModelPrice", "ModelRatio", "CompletionRatio", "CacheRatio", "CreateCacheRatio", "ImageRatio", "AudioRatio", "AudioCompletionRatio",
		"billing_setting.billing_mode", "billing_setting.billing_expr", "GroupRatio", "UserUsableGroups", "SelfUseModeEnabled":
	default:
		return UpdateOption(key, value)
	}
	salesPriceWriteMu.Lock()
	defer salesPriceWriteMu.Unlock()
	before := GetSalesModelCatalog()
	if err := UpdateOption(key, value); err != nil {
		return err
	}
	InvalidatePricingCache()
	changes := diffSalesModelCatalog(before, GetSalesModelCatalog(), time.Now().Unix())
	if len(changes) != 0 {
		if err := DB.CreateInBatches(&changes, 100).Error; err != nil {
			// The option is already saved; do not report the billing update as rolled back.
			common.SysError("failed to record sales price changes: " + err.Error())
		}
	}
	return nil
}

func diffSalesModelCatalog(before, after SalesModelCatalog, timestamp int64) []SalesPriceChange {
	var changes []SalesPriceChange
	oldGroups := make(map[string]float64, len(before.Groups))
	for _, g := range before.Groups {
		oldGroups[g.Name] = g.Ratio
	}
	for _, g := range after.Groups {
		old, found := oldGroups[g.Name]
		if found && old != g.Ratio {
			changes = append(changes, SalesPriceChange{Kind: "group", Name: g.Name, CreatedAt: timestamp,
				Before: SalesPriceValue{Ratio: &old}, After: SalesPriceValue{Ratio: &g.Ratio}})
		}
	}
	oldPrices := make(map[string]SalesModelPrice, len(before.Models))
	for _, m := range before.Models {
		oldPrices[m.ModelName] = m.SalesModelPrice
	}
	for _, m := range after.Models {
		old, found := oldPrices[m.ModelName]
		if found && !reflect.DeepEqual(old, m.SalesModelPrice) {
			changes = append(changes, SalesPriceChange{Kind: "model", Name: m.ModelName, CreatedAt: timestamp,
				Before: SalesPriceValue{Price: &old}, After: SalesPriceValue{Price: &m.SalesModelPrice}})
		}
	}
	return changes
}

type SalesPriceChangeRef struct {
	ID   int64
	Name string
}

func ListSalesPriceChangeRefs(ctx context.Context, limit int) ([]SalesPriceChangeRef, error) {
	rows := []SalesPriceChangeRef{}
	err := salesPriceChanges(ctx).Limit(limit).Select("id", "name").Find(&rows).Error
	return rows, err
}

func ListSalesPriceChangeIDs(ctx context.Context, limit int) ([]int64, error) {
	ids := []int64{}
	err := salesPriceChanges(ctx).Limit(limit).Pluck("id", &ids).Error
	return ids, err
}

func GetSalesPriceChangesByID(ctx context.Context, ids []int64) ([]SalesPriceChange, error) {
	rows := []SalesPriceChange{}
	if len(ids) == 0 {
		return rows, nil
	}
	// IDs come only from ListSalesPriceChangeRefs in the same request.
	err := DB.WithContext(ctx).Where("id IN ?", ids).Order("id DESC").Find(&rows).Error
	return rows, err
}

// salesPriceChanges scopes history queries to the currently visible catalog.
func salesPriceChanges(ctx context.Context) *gorm.DB {
	items, groups := GetSalesCatalogIndex()
	modelNames := make([]string, 0, len(items))
	groupNames := make([]string, 0, len(groups))
	for _, item := range items {
		modelNames = append(modelNames, item.ModelName)
	}
	for _, group := range groups {
		groupNames = append(groupNames, group.Name)
	}
	return DB.WithContext(ctx).Model(&SalesPriceChange{}).
		Where("(kind = ? AND name IN ?) OR (kind = ? AND name IN ?)", "model", modelNames, "group", groupNames).
		Order("id DESC")
}
