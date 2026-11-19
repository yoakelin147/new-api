package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGroupPricingOptionPreservesJSONOrder(t *testing.T) {
	oldDB := DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	DB = db
	t.Cleanup(func() {
		DB = oldDB
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, DB.AutoMigrate(&Option{}))
	common.OptionMapRWMutex.Lock()
	oldOptions := common.OptionMap
	common.OptionMap = make(map[string]string)
	common.OptionMapRWMutex.Unlock()
	old := ratio_setting.GroupRatio2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(old))
		common.OptionMapRWMutex.Lock()
		common.OptionMap = oldOptions
		common.OptionMapRWMutex.Unlock()
		require.NoError(t, DB.Where(&Option{Key: "GroupRatio"}).Delete(&Option{}).Error)
	})
	raw := `{"second":0.5,"10":0.8,"2":0.7,"first":1}`
	require.NoError(t, UpdateOption("GroupRatio", raw))
	var option Option
	require.NoError(t, DB.Where(&Option{Key: "GroupRatio"}).First(&option).Error)
	require.Equal(t, raw, option.Value)
	require.NoError(t, updateOptionMap(option.Key, option.Value))
	common.OptionMapRWMutex.RLock()
	value := common.OptionMap["GroupRatio"]
	common.OptionMapRWMutex.RUnlock()
	require.Equal(t, raw, value)
	require.Equal(t, 0.8, ratio_setting.GetGroupRatio("10"))
}
