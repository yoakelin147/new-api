package model

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestDeepSeekRoutingWithoutMemoryCache(t *testing.T) {
	truncateTables(t)
	old := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = false
	t.Cleanup(func() { common.MemoryCacheEnabled = old })
	priority := int64(10)
	weight := uint(100)
	require.NoError(t, DB.Create(&Channel{Id: 401, Key: "test", Name: "deepseek", Status: common.ChannelStatusEnabled, Priority: &priority, Weight: &weight}).Error)
	require.NoError(t, DB.Create(&Ability{Group: "default", Model: "deepseek-flash", ChannelId: 401, Enabled: true, Priority: &priority, Weight: weight}).Error)
	for _, filter := range []ChannelFilter{nil, func(c *Channel) bool { return c.Id == 401 }} {
		for _, retry := range []int{0, 1} {
			channel, err := GetRandomSatisfiedChannelWithFilter("default", "deepseek-flash-low@thinking:on", retry, filter)
			require.NoError(t, err)
			require.NotNil(t, channel)
			require.Equal(t, 401, channel.Id)
		}
	}
}
