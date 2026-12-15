package model

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
)

const maxAgentUserGroups = 100

var agentGroupKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)

type AgentUserGroup struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Ratios      map[string]float64 `json:"ratios"`
}

// AgentPublicPricingGroups is the set a reseller can reprice for an organization group.
func AgentPublicPricingGroups(policies map[string]AgentGroupPolicy) map[string]AgentGroupPolicy {
	public := setting.GetUserUsableGroupsCopy()
	groups := make(map[string]AgentGroupPolicy)
	for name, policy := range policies {
		if _, ok := public[name]; ok && name != "auto" && ratio_setting.ContainsGroupRatio(name) && validAgentRatio(policy.Cost) {
			groups[name] = policy
		}
	}
	return groups
}

func ListAgentUserGroups(agent *User) (map[string]AgentUserGroup, error) {
	return decodeAgentMap[AgentUserGroup](agent.AgentUserGroups)
}

// SaveAgentUserGroup serializes group changes with customer assignment and quota operations.
func SaveAgentUserGroup(agentID int, key string, input *AgentUserGroup, create bool) error {
	if key == "default" || key == "auto" || !agentGroupKeyPattern.MatchString(key) {
		return errors.New("用户组标识无效或为保留标识")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		agent, err := lockAgent(tx, agentID)
		if err != nil {
			return err
		}
		if agent.Status != common.UserStatusEnabled {
			return ErrAgentAccess
		}
		groups, err := ListAgentUserGroups(agent)
		if err != nil {
			return err
		}
		if groups == nil {
			groups = make(map[string]AgentUserGroup)
		}
		_, exists := groups[key]
		switch {
		case create && exists:
			return errors.New("用户组标识已存在")
		case !create && !exists:
			return errors.New("用户组不存在")
		case create && len(groups) >= maxAgentUserGroups:
			return errors.New("自定义用户组数量已达上限")
		case input == nil:
			var members int64
			if err := tx.Model(&User{}).Where("agent_id = ? AND agent_customer_group = ?", agentID, key).Count(&members).Error; err != nil {
				return err
			}
			if members > 0 {
				return errors.New("该用户组仍有客户，请先重新分配客户")
			}
			delete(groups, key)
		default:
			group := *input
			group.Name = strings.TrimSpace(group.Name)
			group.Description = strings.TrimSpace(group.Description)
			if group.Name == "" || utf8.RuneCountInString(group.Name) > 40 || utf8.RuneCountInString(group.Description) > 200 {
				return errors.New("用户组名称须为 1–40 字符，说明最多 200 字符")
			}
			policies, err := decodeAgentMap[AgentGroupPolicy](agent.AgentPricing)
			if err != nil {
				return err
			}
			public := AgentPublicPricingGroups(policies)
			for name, rate := range group.Ratios {
				policy, ok := public[name]
				if !ok || !validAgentRatio(rate) || rate < policy.Cost {
					return fmt.Errorf("%w: %s 未开放或客户倍率低于合同倍率", ErrAgentPricing, name)
				}
			}
			groups[key] = group
		}
		encoded, err := common.Marshal(groups)
		if err != nil {
			return err
		}
		return tx.Model(&User{}).Where("id = ?", agentID).UpdateColumn("agent_user_groups", string(encoded)).Error
	})
}

func validateAgentCustomerGroup(agent *User, platformGroup, key string) error {
	if platformGroup != "" && platformGroup != agent.Group {
		return errors.New("只能选代理商的默认分组或本组织自建用户组")
	}
	if key == "" {
		return nil
	}
	groups, err := ListAgentUserGroups(agent)
	if err != nil {
		return err
	}
	if _, ok := groups[key]; !ok {
		return errors.New("该用户组不属于当前代理商或已不存在")
	}
	return nil
}
