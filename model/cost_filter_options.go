package model

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

// CostFilterOptions contains only values present in the already scoped bill.
// Never derive these from the platform catalog for a non-admin account.
type CostFilterOptions struct {
	Models []string `json:"model"`
	Groups []string `json:"group"`
	Tokens []string `json:"token"`
}

func (o *CostFilterOptions) collect(rows []*CostStatisticsRow) {
	const limit = 500
	models, groups, tokens := map[string]bool{}, map[string]bool{}, map[string]bool{}
	add := func(seen map[string]bool, values *[]string, s string) {
		if len(seen) >= limit || s == "" || seen[s] {
			return
		}
		seen[s] = true
		*values = append(*values, s)
	}
	for _, row := range rows {
		add(models, &o.Models, row.ModelName)
		add(groups, &o.Groups, row.Group)
		add(tokens, &o.Tokens, row.TokenName)
	}
	sort.Strings(o.Models)
	sort.Strings(o.Groups)
	sort.Strings(o.Tokens)
}

type CostFilterOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// AdminCostOptions returns display fields only. Large directories are searched
// server-side so opening a filter never loads the complete user/channel list.
func AdminCostOptions(ctx context.Context, field, term string, channelID, agentID int) ([]CostFilterOption, error) {
	const limit = 50
	options := make([]CostFilterOption, 0, limit)
	db := DB.WithContext(ctx)
	term = strings.ToLower(strings.TrimSpace(term))
	pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(term) + "%"
	switch field {
	case "agent_id", "username", "channel":
		id, _ := strconv.Atoi(strings.TrimPrefix(term, "#"))
		if field == "channel" {
			db = db.Model(&Channel{}).Select("id, name")
			if term != "" {
				db = db.Where("id = ? OR LOWER(name) LIKE ? ESCAPE '!'", id, pattern)
			}
		} else {
			db = db.Model(&User{}).Select("id, username AS name, display_name")
			if field == "agent_id" {
				db = db.Where("role = ?", common.RoleAgentUser)
			} else if agentID > 0 {
				db = db.Where("(agent_id = ? AND role = ?) OR id = ?", agentID, common.RoleCommonUser, agentID)
			}
			if term != "" {
				db = db.Where("id = ? OR LOWER(username) LIKE ? ESCAPE '!' OR LOWER(display_name) LIKE ? ESCAPE '!'", id, pattern, pattern)
			}
		}
		var rows []struct {
			Id                int
			Name, DisplayName string
		}
		if err := db.Order("id DESC").Limit(limit).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			value, label := row.Name, row.Name
			if row.DisplayName != "" && row.DisplayName != row.Name {
				label += " (" + row.DisplayName + ")"
			}
			if field != "username" {
				value = strconv.Itoa(row.Id)
				label = "#" + value + " " + label
			}
			options = append(options, CostFilterOption{Value: value, Label: label})
		}
	case "model", "group":
		column := "model"
		if field == "group" {
			column = commonGroupCol
		}
		q := db.Model(&Ability{}).Distinct(column)
		if channelID > 0 {
			q = q.Where("channel_id = ?", channelID)
		}
		if term != "" {
			q = q.Where("LOWER("+column+") LIKE ? ESCAPE '!'", pattern)
		}
		var values []string
		if err := q.Order(column).Limit(limit).Pluck(column, &values).Error; err != nil {
			return nil, err
		}
		if field == "group" && channelID == 0 {
			for name := range ratio_setting.GetGroupRatioCopy() {
				if strings.Contains(strings.ToLower(name), term) {
					values = append(values, name)
				}
			}
			sort.Strings(values)
		}
		for _, value := range values {
			if value == "" || len(options) > 0 && options[len(options)-1].Value == value {
				continue
			}
			options = append(options, CostFilterOption{Value: value, Label: value})
			if len(options) == limit {
				break
			}
		}
	default:
		return nil, errors.New("无效的费用统计筛选字段")
	}
	return options, nil
}
