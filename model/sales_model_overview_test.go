package model

import (
	"context"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSalesOverviewPricesAndChanges(t *testing.T) {
	oldDB, oldGroupCol := DB, commonGroupCol
	oldRatios, oldGroups := ratio_setting.GroupRatio2JSONString(), setting.UserUsableGroups2JSONString()
	oldOverrides := ratio_setting.GroupGroupRatio2JSONString()
	oldPrices := ratio_setting.ModelPrice2JSONString()
	common.OptionMapRWMutex.Lock()
	oldOptions := common.OptionMap
	common.OptionMap = map[string]string{}
	common.OptionMapRWMutex.Unlock()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	DB, commonGroupCol = db, "`group`"
	t.Cleanup(func() {
		DB, commonGroupCol = oldDB, oldGroupCol
		InvalidatePricingCache()
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(oldRatios))
		require.NoError(t, ratio_setting.UpdateGroupGroupRatioByJSONString(oldOverrides))
		require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(oldPrices))
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(oldGroups))
		common.OptionMapRWMutex.Lock()
		common.OptionMap = oldOptions
		common.OptionMapRWMutex.Unlock()
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&Option{}, &SalesPriceChange{}, &Channel{}, &Ability{}, &Model{}, &Vendor{}))
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"retail":"Retail"}`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"retail":2,"internal":1.1}`))
	require.NoError(t, ratio_setting.UpdateGroupGroupRatioByJSONString(`{"sales":{"retail":0.25}}`))
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"gpt-4o":0.3}`))
	require.NoError(t, db.Create(&[]Ability{
		{Group: "retail", Model: "gpt-4o", Enabled: true, ChannelId: 1},
		{Group: "internal", Model: "gpt-4o", Enabled: true, ChannelId: 2},
		{Group: "internal", Model: "internal-only", Enabled: true, ChannelId: 2},
	}).Error)
	InvalidatePricingCache()
	catalog := GetSalesModelCatalog()
	require.Equal(t, []SalesModelGroup{{Name: "retail", Description: "Retail", Ratio: 2}}, catalog.Groups)
	require.Len(t, catalog.Models, 1)
	require.Equal(t, "gpt-4o", catalog.Models[0].ModelName)
	require.Equal(t, []string{"retail"}, catalog.Models[0].EnableGroups)
	base := SalesModelPrice{Configured: true, QuotaType: 1, ModelPrice: 0.3}
	require.Equal(t, base, catalog.Models[0].SalesModelPrice)

	require.NoError(t, UpdateSalesTrackedOption("GroupRatio", `{"internal":1.1,"retail":2}`))
	require.NoError(t, UpdateSalesTrackedOption("GroupRatio", `{"retail":3,"internal":1.2}`))
	require.Equal(t, base, GetSalesModelCatalog().Models[0].SalesModelPrice)
	require.NoError(t, UpdateSalesTrackedOption("ModelPrice", `{"gpt-4o":0}`))
	refs, err := ListSalesPriceChangeRefs(context.Background(), 100)
	require.NoError(t, err)
	require.Len(t, refs, 2)
	ids, err := ListSalesPriceChangeIDs(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, []int64{refs[0].ID, refs[1].ID}, ids)
	changes, err := GetSalesPriceChangesByID(context.Background(), ids)
	require.NoError(t, err)
	require.Len(t, changes, 2)
	require.Equal(t, "gpt-4o", changes[0].Name)
	require.Equal(t, &base, changes[0].Before.Price)
	require.Equal(t, &SalesModelPrice{Configured: true, QuotaType: 1, ModelPrice: 0}, changes[0].After.Price)
	require.Equal(t, "retail", changes[1].Name)
	require.Equal(t, 2.0, *changes[1].Before.Ratio)
	require.Equal(t, 3.0, *changes[1].After.Ratio)
}

func TestSalesTaskSummaryUsesAcceptedAndTerminalWindows(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	oldDB, oldGroupCol := DB, commonGroupCol
	DB, commonGroupCol = db, "`group`"
	t.Cleanup(func() {
		DB, commonGroupCol = oldDB, oldGroupCol
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&Task{}))
	p := Properties{OriginModelName: "public-model", UpstreamModelName: "not-for-sales"}
	require.NoError(t, db.Create(&[]Task{
		{Group: "retail", CreatedAt: 90, FinishTime: 115, Status: TaskStatusSuccess, Properties: p},
		{Group: "retail", CreatedAt: 100, FinishTime: 110, Status: TaskStatusFailure, Properties: p},
		{Group: "retail", CreatedAt: 110, Status: TaskStatusInProgress, Properties: p},
		{Group: "retail", CreatedAt: 120, FinishTime: 130, Status: TaskStatusSuccess, Properties: p},
		{Group: "internal", CreatedAt: 100, FinishTime: 105, Status: TaskStatusSuccess, Properties: p},
		{Group: "retail", CreatedAt: 100, FinishTime: 108, Status: TaskStatusSuccess, Properties: Properties{OriginModelName: "not-on-page"}},
	}).Error)
	rows, err := GetSalesTaskSummary(context.Background(), SalesPerformanceScope{Groups: []string{"retail"}, Model: "public-model", Start: 100, End: 120})
	require.NoError(t, err)
	require.Equal(t, []SalesTaskSummary{{ModelName: "public-model", Accepted: 2, Finished: 2, Succeeded: 1, DurationSamples: 1, TotalDuration: 25}}, rows)
	series, err := GetSalesTaskSummary(context.Background(), SalesPerformanceScope{Groups: []string{"retail"}, Model: "public-model", Start: 100, End: 120, BucketSeconds: 10})
	require.NoError(t, err)
	require.ElementsMatch(t, []SalesTaskSummary{
		{ModelName: "public-model", BucketTs: 100, Accepted: 1},
		{ModelName: "public-model", BucketTs: 110, Accepted: 1, Finished: 2, Succeeded: 1, DurationSamples: 1, TotalDuration: 25},
	}, series)
}
