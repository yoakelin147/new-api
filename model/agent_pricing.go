package model

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"gorm.io/gorm"
)

const MaxAgentRatio = 1000

var ErrAgentPricing = errors.New("代理商分组未授权或定价无效")

// AgentGroupPolicy stores the agreed rate at the time the group was granted or edited.
type AgentGroupPolicy struct {
	Cost float64 `json:"cost"`
}

func validAgentRatio(r float64) bool {
	return r >= 0 && r <= MaxAgentRatio && !math.IsNaN(r) && !math.IsInf(r, 0)
}

func decodeAgentMap[T any](raw string) (map[string]T, error) {
	values := make(map[string]T)
	if raw != "" {
		if err := common.UnmarshalJsonStr(raw, &values); err != nil {
			return nil, err
		}
	}
	return values, nil
}

func AgentGroupPolicies(agentID int) (map[string]AgentGroupPolicy, error) {
	var agent User
	if err := DB.Select("agent_pricing").Where("id = ? AND role = ?", agentID, common.RoleAgentUser).Take(&agent).Error; err != nil {
		return nil, err
	}
	return decodeAgentMap[AgentGroupPolicy](agent.AgentPricing)
}

type AgentGroupPolicyInput struct {
	Cost *float64 `json:"cost"`
}

func UpdateAgentGroupPolicies(agentID int, groups map[string]AgentGroupPolicyInput) error {
	if groups == nil || len(groups) > 1000 {
		return ErrAgentPricing
	}
	platformRates := ratio_setting.GetGroupRatioCopy()
	return DB.Transaction(func(tx *gorm.DB) error {
		agent, err := lockAgent(tx, agentID)
		if err != nil {
			return err
		}
		existing, err := decodeAgentMap[AgentGroupPolicy](agent.AgentPricing)
		if err != nil {
			return err
		}
		policies := make(map[string]AgentGroupPolicy, len(groups))
		for group, input := range groups {
			cost, ok := platformRates[group]
			if !ok || group == "auto" || group == "" || len(group) > 64 {
				return fmt.Errorf("%w: %s", ErrAgentPricing, group)
			}
			if input.Cost != nil {
				cost = *input.Cost
			} else if agreed, ok := existing[group]; ok {
				cost = agreed.Cost
			}
			if !validAgentRatio(cost) {
				return fmt.Errorf("%w: %s 的合同倍率无效", ErrAgentPricing, group)
			}
			policies[group] = AgentGroupPolicy{Cost: cost}
		}
		data, err := common.Marshal(policies)
		if err != nil {
			return err
		}
		if agent.AgentPricing == string(data) {
			return nil
		}
		return tx.Model(&User{}).Where("id = ?", agentID).UpdateColumn("agent_pricing", string(data)).Error
	})
}

// LoadAgentCustomerPrices reads the current policy from the primary SQL store.
// Contract edits and revocations must apply across replicas without a cached policy.
func LoadAgentCustomerPrices(customerID, agentID int) (map[string]types.AgentPrice, string, error) {
	var row struct {
		AgentPricing    string
		CustomerPricing string
		CustomerGroup   string
		AgentUserGroups string
		AgentGroup      string
	}
	result := DB.Table("users AS buyer").Select("seller.agent_pricing AS agent_pricing, buyer.agent_pricing AS customer_pricing, buyer.agent_customer_group AS customer_group, seller.agent_user_groups, seller."+commonGroupCol+" AS agent_group").
		Joins("JOIN users AS seller ON seller.id = buyer.agent_id AND seller.deleted_at IS NULL").
		Where("buyer.id = ? AND buyer.agent_id = ? AND buyer.role = ? AND buyer.status = ? AND buyer.deleted_at IS NULL AND seller.role = ? AND seller.status = ?", customerID, agentID, common.RoleCommonUser, common.UserStatusEnabled, common.RoleAgentUser, common.UserStatusEnabled).
		Take(&row)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return nil, "", ErrAgentAccess
	}
	if result.Error != nil {
		return nil, "", result.Error
	}
	policies, err := decodeAgentMap[AgentGroupPolicy](row.AgentPricing)
	if err != nil {
		return nil, "", err
	}
	ratios, err := decodeAgentMap[float64](row.CustomerPricing)
	if err != nil {
		return nil, "", err
	}
	var groupRatios map[string]float64
	if row.CustomerGroup != "" {
		groups, err := decodeAgentMap[AgentUserGroup](row.AgentUserGroups)
		if err != nil {
			return nil, "", err
		}
		group, ok := groups[row.CustomerGroup]
		if !ok {
			return nil, "", ErrAgentPricing
		}
		groupRatios = group.Ratios
	}
	public := AgentPublicPricingGroups(policies)
	prices := make(map[string]types.AgentPrice, len(policies))
	for group, p := range policies {
		if !ratio_setting.ContainsGroupRatio(group) || !validAgentRatio(p.Cost) {
			continue
		}
		retail, ok := ratios[group]
		if !ok || !validAgentRatio(retail) {
			retail = p.Cost
			if custom, ok := groupRatios[group]; ok && validAgentRatio(custom) {
				if _, ok := public[group]; ok {
					retail = custom
				}
			}
		}
		prices[group] = types.AgentPrice{AgentID: agentID, CostRatio: p.Cost, CustomerRatio: max(p.Cost, retail)}
	}
	return prices, row.AgentGroup, nil
}

type AgentCustomerPatch struct {
	DisplayName   *string            `json:"display_name"`
	Status        *int               `json:"status"`
	Confirmed     bool               `json:"confirmed"`
	Group         *string            `json:"group"`
	UserGroup     *string            `json:"user_group"`
	Ratios        map[string]float64 `json:"group_ratios"`
	ReplaceRatios bool               `json:"replace_group_ratios"`
}

func CreateAgentCustomer(agentID int, username, password, group, userGroup string) (*User, error) {
	username = strings.TrimSpace(username)
	if username == "" || len([]rune(username)) > UserNameMaxLength || len(password) < 8 || len(password) > 20 {
		return nil, errors.New("用户名或密码不符合长度要求")
	}
	hash, err := common.Password2Hash(password)
	if err != nil {
		return nil, err
	}
	customer := &User{AgentId: agentID, Username: username, DisplayName: username, Password: hash, AgentCustomerGroup: userGroup, Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: common.GetRandomString(24)}
	exists, err := CheckUserExistOrDeleted(username, "")
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, errors.New("用户名已存在")
	}
	err = DB.Transaction(func(tx *gorm.DB) error {
		agent, err := lockAgent(tx, agentID)
		if err != nil {
			return err
		}
		if agent.Status != common.UserStatusEnabled {
			return ErrAgentAccess
		}
		policies, err := decodeAgentMap[AgentGroupPolicy](agent.AgentPricing)
		if err != nil {
			return err
		}
		if err := validateAgentCustomerGroup(agent, group, userGroup); err != nil {
			return err
		}
		if _, ok := policies[agent.Group]; !ok || !ratio_setting.ContainsGroupRatio(agent.Group) {
			return fmt.Errorf("%w: %s", ErrAgentPricing, agent.Group)
		}
		customer.Group = agent.Group
		return tx.Create(customer).Error
	})
	if err != nil {
		return nil, err
	}
	customer.Password = ""
	return customer, nil
}

func PatchAgentCustomer(agentID, customerID int, patch AgentCustomerPatch) error {
	err := DB.Transaction(func(tx *gorm.DB) error {
		agent, err := lockAgent(tx, agentID)
		if err != nil {
			return err
		}
		if agent.Status != common.UserStatusEnabled {
			return ErrAgentAccess
		}
		customer, err := lockedAgentCustomer(tx, agentID, customerID)
		if err != nil {
			return err
		}
		if patch.Status != nil {
			if !patch.Confirmed || patch.Group != nil || patch.UserGroup != nil || patch.Ratios != nil || patch.ReplaceRatios || patch.DisplayName != nil {
				return errors.New("请单独确认客户状态变更")
			}
			disabledBy := 0
			switch *patch.Status {
			case common.UserStatusDisabled:
				if customer.Status != common.UserStatusEnabled {
					return errors.New("客户已停用，请刷新列表")
				}
				disabledBy = agentID
			case common.UserStatusEnabled:
				if customer.Status != common.UserStatusDisabled || customer.AgentDisabledBy != agentID {
					return errors.New("仅可启用由本代理商禁用的客户，请刷新列表或联系管理员")
				}
			default:
				return errors.New("客户状态无效")
			}
			return tx.Model(customer).Updates(map[string]any{"status": *patch.Status, "agent_disabled_by": disabledBy}).Error
		}
		if patch.DisplayName == nil && patch.Group == nil && patch.UserGroup == nil && patch.Ratios == nil {
			return errors.New("没有可保存的修改")
		}
		policies, err := decodeAgentMap[AgentGroupPolicy](agent.AgentPricing)
		if err != nil {
			return err
		}
		updates := map[string]any{}
		if patch.DisplayName != nil {
			name := strings.TrimSpace(*patch.DisplayName)
			if name == "" || len([]rune(name)) > 20 {
				return errors.New("显示名称无效")
			}
			updates["display_name"] = name
		}
		if patch.Group != nil || patch.UserGroup != nil {
			var platformGroup, userGroup string
			if patch.Group != nil {
				platformGroup = *patch.Group
			}
			if patch.UserGroup != nil {
				userGroup = *patch.UserGroup
			}
			if err := validateAgentCustomerGroup(agent, platformGroup, userGroup); err != nil {
				return err
			}
			updates["group"] = agent.Group
			updates["agent_customer_group"] = userGroup
		}
		if patch.Ratios != nil {
			values := patch.Ratios
			if !patch.ReplaceRatios {
				values, err = decodeAgentMap[float64](customer.AgentPricing)
				if err != nil {
					return err
				}
				if values == nil {
					values = make(map[string]float64)
				}
			}
			for group, ratio := range patch.Ratios {
				p, ok := policies[group]
				if !ok || !ratio_setting.ContainsGroupRatio(group) || !validAgentRatio(p.Cost) || !validAgentRatio(ratio) {
					return fmt.Errorf("%w: %s", ErrAgentPricing, group)
				}
				if ratio < p.Cost {
					return fmt.Errorf("%w: %s 的客户倍率不能低于合同倍率 %g×", ErrAgentPricing, group, p.Cost)
				}
				values[group] = ratio
			}
			encoded, err := common.Marshal(values)
			if err != nil {
				return err
			}
			updates["agent_pricing"] = string(encoded)
		}
		return tx.Model(customer).Updates(updates).Error
	})
	if err == nil {
		invalidateAgentBalances(customerID)
		if patch.Status != nil {
			if cacheErr := InvalidateUserTokensCache(customerID); cacheErr != nil {
				common.SysError(fmt.Sprintf("invalidate customer token cache (user=%d): %v", customerID, cacheErr))
			}
		}
	}
	return err
}

func AgentCustomerScope(agentID, customerID int) ([]int, error) {
	if agentID <= 0 {
		return nil, ErrAgentAccess
	}
	ids := []int{}
	q := DB.Model(&User{}).Where("agent_id = ? AND role = ?", agentID, common.RoleCommonUser)
	if customerID > 0 {
		q = q.Where("id = ?", customerID)
	}
	if err := q.Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	if customerID > 0 && len(ids) != 1 {
		return nil, ErrAgentAccess
	}
	return ids, nil
}
