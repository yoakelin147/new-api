package model

import (
	"encoding/json"
	"fmt"

	"github.com/QuantumNous/new-api/common"
)

func (token *Token) GetGroupChain() ([]string, error) {
	groups := []string{}
	if token.GroupChain != "" {
		if err := common.UnmarshalJsonStr(token.GroupChain, &groups); err != nil {
			return nil, err
		}
		if len(groups) == 0 {
			return nil, fmt.Errorf("stored group chain must not be empty")
		}
	}
	return groups, nil
}

// Accept existing single-channel values while returning an ordered list for every group.
func ParseUserGroupChannelPreferences(encoded string) (map[string][]int, error) {
	preferences := map[string][]int{}
	if encoded == "" {
		return preferences, nil
	}
	var values map[string]json.RawMessage
	if err := common.UnmarshalJsonStr(encoded, &values); err != nil {
		return nil, err
	}
	for group, raw := range values {
		var ids []int
		if err := common.Unmarshal(raw, &ids); err != nil {
			var id int
			if err := common.Unmarshal(raw, &id); err != nil {
				return nil, fmt.Errorf("分组 %s 的优先渠道需为渠道 ID 或有序 ID 数组", group)
			}
			ids = []int{id}
		}
		if len(ids) > 0 {
			preferences[group] = ids
		}
	}
	return preferences, nil
}

func UpdateUserGroupChannelPreferences(userID int, preferences map[string][]int) error {
	encoded, err := common.Marshal(preferences)
	if err != nil {
		return err
	}
	if err := DB.Model(&User{}).Where("id = ?", userID).Update("group_channel_preferences", string(encoded)).Error; err != nil {
		return err
	}
	return InvalidateUserCache(userID)
}
