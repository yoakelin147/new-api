package service

import (
	"fmt"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
	"slices"
	"testing"
)

func TestUserOrderedChannelsPrecedeNormalPriorityAndSkipUsedChannels(t *testing.T) {
	for _, memory := range []bool{false, true} {
		t.Run(fmt.Sprint(memory), func(t *testing.T) {
			c := withRoutingChannels(t, memory)
			priority, weight := int64(5), uint(100)
			require.NoError(t, model.DB.Create(&model.Channel{Id: 4, Name: "normal-fallback", Key: "fixture", Group: "route-a", Models: "routing-model", Status: common.ChannelStatusEnabled, Priority: &priority, Weight: &weight}).Error)
			require.NoError(t, model.DB.Create(&model.Ability{Group: "route-a", Model: "routing-model", ChannelId: 4, Enabled: true, Priority: &priority, Weight: weight}).Error)
			model.InitChannelCache()
			common.SetContextKey(c, constant.ContextKeyUserGroupChannelPreferences, `{"route-a":[2,1]}`)
			p := &RetryParam{Ctx: c, TokenGroup: "route-a", ModelName: "routing-model", Retry: common.GetPointer(0)}
			require.Equal(t, 3, p.MaxRetries())
			p.ChannelFilter = func(channel *model.Channel) bool {
				return !slices.Contains(c.GetStringSlice("use_channel"), fmt.Sprint(channel.Id))
			}
			for retry, wantID := range []int{2, 1, 4} {
				p.SetRetry(retry)
				channel, _, err := CacheGetRandomSatisfiedChannel(p)
				require.NoError(t, err)
				require.Equal(t, wantID, channel.Id)
				if retry == 0 {
					again, _, err := CacheGetRandomSatisfiedChannel(p)
					require.NoError(t, err)
					require.Equal(t, wantID, again.Id, "selection alone must not consume the first preferred channel")
				}
				c.Set("use_channel", append(c.GetStringSlice("use_channel"), fmt.Sprint(channel.Id)))
			}
		})
	}
}
