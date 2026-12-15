package service

import (
	"fmt"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

const MaxTokenGroupChain = 20

func ValidateTokenGroupChain(userGroup, tokenGroup string, groups []string) error {
	if len(groups) == 0 {
		return nil
	}
	if tokenGroup != "" || len(groups) > MaxTokenGroupChain {
		return fmt.Errorf("多分组需留空 group，且最多选择 %d 个分组", MaxTokenGroupChain)
	}
	usable := GetUserUsableGroups(userGroup)
	seen := make(map[string]bool, len(groups))
	for _, group := range groups {
		if group == "" || group == "auto" || len(group) > 64 || strings.TrimSpace(group) != group || seen[group] {
			return fmt.Errorf("分组链包含空值、重复或无效分组")
		}
		if _, ok := usable[group]; !ok || !ratio_setting.ContainsGroupRatio(group) {
			return fmt.Errorf("分组 %s 不存在或未授权", group)
		}
		seen[group] = true
	}
	return nil
}

func GetTokenGroupChain(c *gin.Context) []string {
	value, _ := common.GetContextKey(c, constant.ContextKeyTokenGroupChain)
	groups, _ := value.([]string)
	return groups
}

func GetUserGroupPreferredChannelIDs(c *gin.Context, group string) []int {
	encoded := common.GetContextKeyString(c, constant.ContextKeyUserGroupChannelPreferences)
	if cached, ok := c.Get("user_preferred_groups"); ok && c.GetString("user_preferred_groups_source") == encoded {
		return cached.(map[string][]int)[group]
	}
	preferences, err := model.ParseUserGroupChannelPreferences(encoded)
	if err != nil {
		return nil
	}
	c.Set("user_preferred_groups", preferences)
	c.Set("user_preferred_groups_source", encoded)
	return preferences[group]
}

// A user preference never grants access to a channel outside the selected group/model.
func getGroupChannel(param *RetryParam, group string, retry int) (*model.Channel, error) {
	preferredIDs := GetUserGroupPreferredChannelIDs(param.Ctx, group)
	used := param.Ctx.GetStringSlice("use_channel")
	preferredAttempts := 0
	for _, preferredID := range preferredIDs {
		if slices.Contains(used, fmt.Sprint(preferredID)) {
			preferredAttempts++
			continue
		}
		if !model.IsChannelEnabledForGroupModel(group, param.ModelName, preferredID) {
			continue
		}
		preferred, err := model.CacheGetChannel(preferredID)
		if err == nil && preferred != nil && preferred.Status == common.ChannelStatusEnabled && (param.ChannelFilter == nil || param.ChannelFilter(preferred)) {
			return preferred, nil
		}
	}
	retry = max(0, retry-preferredAttempts)
	filter := param.ChannelFilter
	if len(preferredIDs) > 0 {
		baseFilter := filter
		filter = func(channel *model.Channel) bool {
			return !slices.Contains(preferredIDs, channel.Id) && (baseFilter == nil || baseFilter(channel))
		}
	}
	if (len(GetTokenGroupChain(param.Ctx)) > 0 || len(preferredIDs) > 0) && param.ChannelFilter != nil && len(param.Ctx.GetStringSlice("use_channel")) > 0 {
		// Used channels were removed by the caller; start at the highest remaining priority.
		retry = 0
	}
	return model.GetRandomSatisfiedChannelWithFilter(group, param.ModelName, retry, filter)
}

// Every group has a bounded budget; moving forward never resets the total attempt counter.
func selectGroupChainChannel(param *RetryParam, groups []string) (*model.Channel, string, error) {
	index := param.Ctx.GetInt("group_chain_index")
	startRetry := param.Ctx.GetInt("group_chain_start_retry")
	for ; index < len(groups); index++ {
		group := groups[index]
		localRetry := param.GetRetry() - startRetry
		if localRetry <= param.groupMaxRetries(group) {
			channel, err := getGroupChannel(param, group, localRetry)
			if err != nil {
				return nil, group, err
			}
			if channel != nil {
				param.Ctx.Set("group_chain_index", index)
				param.Ctx.Set("group_chain_start_retry", startRetry)
				common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroup, group)
				common.SetContextKey(param.Ctx, constant.ContextKeyUsingGroup, group)
				return channel, group, nil
			}
		}
		startRetry = param.GetRetry()
	}
	return nil, "", nil
}

func (p *RetryParam) MaxRetries() int {
	if groups := GetTokenGroupChain(p.Ctx); len(groups) > 0 {
		attempts := 0
		for _, group := range groups {
			attempts += p.groupMaxRetries(group) + 1
		}
		return attempts - 1
	}
	group := p.TokenGroup
	if group == "auto" {
		group = common.GetContextKeyString(p.Ctx, constant.ContextKeyAutoGroup)
	}
	if group == "" {
		group = common.GetContextKeyString(p.Ctx, constant.ContextKeyUsingGroup)
	}
	return p.groupMaxRetries(group)
}

func (p *RetryParam) groupMaxRetries(group string) int {
	return common.RetryTimes + len(GetUserGroupPreferredChannelIDs(p.Ctx, group))
}

func ValidateAgentTokenGroups(prices map[string]types.AgentPrice, userGroup, tokenGroup string, chain []string) error {
	if len(chain) == 0 {
		if tokenGroup != "" {
			userGroup = tokenGroup
		}
		if _, ok := prices[userGroup]; !ok {
			return model.ErrAgentPricing
		}
		return nil
	}
	if tokenGroup != "" || len(chain) > MaxTokenGroupChain {
		return model.ErrAgentPricing
	}
	seen := make(map[string]bool, len(chain))
	for _, group := range chain {
		if _, ok := prices[group]; !ok || seen[group] {
			return model.ErrAgentPricing
		}
		seen[group] = true
	}
	return nil
}
