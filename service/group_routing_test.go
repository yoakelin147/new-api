package service

import (
	"fmt"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func withRoutingChannels(t *testing.T, memory bool) *gin.Context {
	t.Helper()
	oldDB, oldMemory, oldRetries := model.DB, common.MemoryCacheEnabled, common.RetryTimes
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{})
	require.NoError(t, err)
	model.DB, common.MemoryCacheEnabled, common.RetryTimes = db, memory, 1
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}))
	for index, group := range []string{"route-a", "route-a", "route-b"} {
		priority, weight := int64(100-index*10), uint(100)
		channel := model.Channel{Id: index + 1, Name: fmt.Sprintf("channel-%d", index+1), Key: "fixture-only", Group: group, Models: "routing-model", Status: common.ChannelStatusEnabled, Priority: &priority, Weight: &weight}
		require.NoError(t, db.Create(&channel).Error)
		require.NoError(t, db.Create(&model.Ability{Group: group, Model: "routing-model", ChannelId: channel.Id, Enabled: true, Priority: &priority, Weight: weight}).Error)
	}
	model.InitChannelCache()
	t.Cleanup(func() {
		model.DB, common.MemoryCacheEnabled, common.RetryTimes = oldDB, oldMemory, oldRetries
		model.InitChannelCache()
		sqlDB, _ := db.DB()
		_ = sqlDB.Close()
	})
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	return c
}

func TestUserPreferredChannelOverridesPriorityAndFallsBack(t *testing.T) {
	for _, memory := range []bool{false, true} {
		t.Run(fmt.Sprint(memory), func(t *testing.T) {
			c := withRoutingChannels(t, memory)
			p := &RetryParam{Ctx: c, TokenGroup: "route-a", ModelName: "routing-model", Retry: common.GetPointer(0)}
			channel, _, err := CacheGetRandomSatisfiedChannel(p)
			require.NoError(t, err)
			require.Equal(t, 1, channel.Id, "unconfigured user retains normal priority")
			common.SetContextKey(c, constant.ContextKeyUserGroupChannelPreferences, `{"route-a":2}`)
			channel, _, err = CacheGetRandomSatisfiedChannel(p)
			require.NoError(t, err)
			require.Equal(t, 2, channel.Id)
			p.SetRetry(1)
			p.ChannelFilter = func(channel *model.Channel) bool { return channel.Id != 2 }
			channel, _, err = CacheGetRandomSatisfiedChannel(p)
			require.NoError(t, err)
			require.Equal(t, 1, channel.Id, "failed preference falls back to normal highest priority")
			p.SetRetry(0)
			common.SetContextKey(c, constant.ContextKeyUserGroupChannelPreferences, `{"route-a":3}`)
			channel, _, err = CacheGetRandomSatisfiedChannel(p)
			require.NoError(t, err)
			require.Equal(t, 1, channel.Id, "a preference cannot cross a group boundary")
			common.SetContextKey(c, constant.ContextKeyUserGroupChannelPreferences, `{"route-a":2}`)
			require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", 2).Update("status", common.ChannelStatusAutoDisabled).Error)
			model.InitChannelCache()
			channel, _, err = CacheGetRandomSatisfiedChannel(p)
			require.NoError(t, err)
			require.Equal(t, 1, channel.Id)
		})
	}
}

func TestGroupChainOrdersGroupsAndBoundsRetries(t *testing.T) {
	for _, memory := range []bool{false, true} {
		t.Run(fmt.Sprint(memory), func(t *testing.T) {
			c := withRoutingChannels(t, memory)
			common.SetContextKey(c, constant.ContextKeyTokenGroupChain, []string{"route-a", "route-b"})
			common.SetContextKey(c, constant.ContextKeyUserGroupChannelPreferences, `{"route-a":2}`)
			p := &RetryParam{Ctx: c, ModelName: "routing-model", Retry: common.GetPointer(0)}
			require.Equal(t, 4, p.MaxRetries())
			p.ChannelFilter = func(channel *model.Channel) bool {
				return !slices.Contains(c.GetStringSlice("use_channel"), fmt.Sprint(channel.Id))
			}
			for retry, wantID := range []int{2, 1, 3} {
				p.SetRetry(retry)
				channel, group, err := CacheGetRandomSatisfiedChannel(p)
				require.NoError(t, err)
				require.NotNil(t, channel)
				require.Equal(t, wantID, channel.Id)
				require.Equal(t, group, common.GetContextKeyString(c, constant.ContextKeyUsingGroup))
				require.Equal(t, group, common.GetContextKeyString(c, constant.ContextKeyAutoGroup))
				c.Set("use_channel", append(c.GetStringSlice("use_channel"), fmt.Sprint(channel.Id)))
			}
			p.SetRetry(3)
			channel, _, err := CacheGetRandomSatisfiedChannel(p)
			require.NoError(t, err)
			require.Nil(t, channel)
		})
	}
}

func TestGroupChainSkipsEmptyGroupAndHonorsOrder(t *testing.T) {
	c := withRoutingChannels(t, true)
	common.SetContextKey(c, constant.ContextKeyTokenGroupChain, []string{"empty", "route-b", "route-a"})
	p := &RetryParam{Ctx: c, ModelName: "routing-model"}
	channel, group, err := CacheGetRandomSatisfiedChannel(p)
	require.NoError(t, err)
	require.Equal(t, 3, channel.Id)
	require.Equal(t, "route-b", group)
}

func TestGroupChainDoesNotSkipUntriedChannelPriority(t *testing.T) {
	c := withRoutingChannels(t, true)
	priority, weight := int64(1), uint(100)
	require.NoError(t, model.DB.Create(&model.Channel{Id: 4, Name: "last-priority", Key: "fixture", Models: "routing-model", Group: "route-a", Status: common.ChannelStatusEnabled, Priority: &priority, Weight: &weight}).Error)
	require.NoError(t, model.DB.Create(&model.Ability{ChannelId: 4, Model: "routing-model", Group: "route-a", Enabled: true, Priority: &priority, Weight: weight}).Error)
	model.InitChannelCache()
	common.SetContextKey(c, constant.ContextKeyTokenGroupChain, []string{"route-a", "route-b"})
	c.Set("use_channel", []string{"1"})
	p := &RetryParam{Ctx: c, ModelName: "routing-model", Retry: common.GetPointer(1), ChannelFilter: func(channel *model.Channel) bool { return channel.Id != 1 }}
	channel, _, err := CacheGetRandomSatisfiedChannel(p)
	require.NoError(t, err)
	require.Equal(t, 2, channel.Id, "retry uses the highest remaining channel instead of skipping to channel 4")
}

func TestGroupChainValidatesAuthorizationAndStructure(t *testing.T) {
	ratio := ratio_setting.GetGroupRatioSetting()
	oldRatios, oldUsable := ratio.GroupRatio.ReadAll(), ratio.GroupSpecialUsableGroup.ReadAll()
	ratio.GroupRatio.Set("routing-test-group", 0.5)
	ratio.GroupSpecialUsableGroup.Set("routing-test-user", map[string]string{"routing-test-group": "test"})
	t.Cleanup(func() {
		ratio.GroupRatio.Clear()
		ratio.GroupRatio.AddAll(oldRatios)
		ratio.GroupSpecialUsableGroup.Clear()
		ratio.GroupSpecialUsableGroup.AddAll(oldUsable)
	})
	require.NoError(t, ValidateTokenGroupChain("routing-test-user", "", []string{"routing-test-group"}))
	for _, chain := range [][]string{{""}, {"auto"}, {"unknown"}, {"routing-test-group", "routing-test-group"}, {" routing-test-group"}, make([]string, 21)} {
		require.Error(t, ValidateTokenGroupChain("routing-test-user", "", chain))
	}
	require.Error(t, ValidateTokenGroupChain("routing-test-user", "default", []string{"routing-test-group"}))
	require.Error(t, ValidateTokenGroupChain("default", "", []string{"routing-test-group"}))
}

func TestGroupChainReservesMoreBeforeExpensiveFallback(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(c, constant.ContextKeyTokenGroupChain, []string{"route-a", "route-b"})
	recorder := &tieredBillingRecorder{preConsumed: 50}
	info := &relaycommon.RelayInfo{Billing: recorder, PriceData: types.PriceData{}}
	require.Nil(t, PrepareGroupChainReservation(c, info, 500))
	require.Equal(t, []int{500}, recorder.reserved)
	require.Equal(t, 500, info.FinalPreConsumedQuota)
	require.NotNil(t, PrepareGroupChainReservation(c, info, -1))
	require.Equal(t, []int{500}, recorder.reserved, "negative input must never reach billing")
}
