package model

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrInvalidAgentGroupRatio   = errors.New("代理商分组倍率必须是 0 到 1000 之间的有限数值")
	ErrAgentGroupRatioUnknown   = errors.New("代理商分组倍率包含未授权或未配置的定价分组")
	ErrAgentGroupRatioBelowCost = errors.New("客户分组倍率不能低于代理商对应分组倍率")
)

const agentPricingVersion = 1

type agentPricingStorage struct {
	Version     int                `json:"version"`
	Ratios      map[string]float64 `json:"ratios"`
	ExtraGroups []string           `json:"extra_groups"`
}

func CurrentPlatformGroupRatios() map[string]float64 { return ratio_setting.GetGroupRatioCopy() }

func currentUserSelectableGroupRatios() map[string]float64 {
	platformRatios := CurrentPlatformGroupRatios()
	ratios := make(map[string]float64)
	for group := range setting.GetUserUsableGroupsCopy() {
		if ratio, ok := platformRatios[group]; ok {
			ratios[group] = ratio
		}
	}
	return ratios
}

func encodeAgentGroupRatios(ratios map[string]float64) (string, error) {
	data, err := common.Marshal(ratios)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func encodeAgentPricing(ratios map[string]float64, extraGroups []string) (string, error) {
	data, err := common.Marshal(agentPricingStorage{Version: agentPricingVersion, Ratios: ratios, ExtraGroups: normalizeAgentExtraGroups(extraGroups)})
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func decodeAgentPricing(raw string) (agentPricingStorage, error) {
	storage := agentPricingStorage{Ratios: map[string]float64{}}
	if raw == "" {
		return storage, nil
	}
	if err := common.UnmarshalJsonStr(raw, &storage); err == nil && storage.Version >= agentPricingVersion && storage.Ratios != nil {
		storage.ExtraGroups = normalizeAgentExtraGroups(storage.ExtraGroups)
		return storage, nil
	}
	legacyRatios := map[string]float64{}
	if err := common.UnmarshalJsonStr(raw, &legacyRatios); err != nil {
		return agentPricingStorage{}, err
	}
	storage.Ratios = legacyRatios
	return storage, nil
}

func decodeAgentGroupRatios(raw string) (map[string]float64, error) {
	storage, err := decodeAgentPricing(raw)
	if err != nil {
		return nil, err
	}
	return storage.Ratios, nil
}

func normalizeAgentExtraGroups(groups []string) []string {
	platformRatios := CurrentPlatformGroupRatios()
	userSelectable := currentUserSelectableGroupRatios()
	seen := make(map[string]struct{}, len(groups))
	normalized := make([]string, 0, len(groups))
	for _, group := range groups {
		if _, selectable := userSelectable[group]; selectable {
			continue
		}
		if _, exists := platformRatios[group]; !exists {
			continue
		}
		if _, exists := seen[group]; exists {
			continue
		}
		seen[group] = struct{}{}
		normalized = append(normalized, group)
	}
	sort.Strings(normalized)
	return normalized
}

func validateAgentExtraGroups(groups []string) ([]string, error) {
	platformRatios := CurrentPlatformGroupRatios()
	for _, group := range groups {
		if _, ok := platformRatios[group]; !ok {
			return nil, fmt.Errorf("%w: %s", ErrAgentGroupRatioUnknown, group)
		}
	}
	return normalizeAgentExtraGroups(groups), nil
}

func allowedAgentGroupFallbacks(extraGroups []string) map[string]float64 {
	allowed := currentUserSelectableGroupRatios()
	platformRatios := CurrentPlatformGroupRatios()
	for _, group := range normalizeAgentExtraGroups(extraGroups) {
		allowed[group] = platformRatios[group]
	}
	return allowed
}

func validateAgentGroupRatioValue(ratio float64) error {
	if ratio < 0 || ratio > MaxAgentRatio || math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		return ErrInvalidAgentGroupRatio
	}
	return nil
}

func mergeAgentGroupRatios(base, updates, allowed map[string]float64) (map[string]float64, error) {
	merged := make(map[string]float64, len(allowed))
	for group, fallback := range allowed {
		ratio, ok := base[group]
		if !ok || validateAgentGroupRatioValue(ratio) != nil {
			ratio = fallback
		}
		merged[group] = ratio
	}
	for group, ratio := range updates {
		if _, ok := allowed[group]; !ok {
			return nil, fmt.Errorf("%w: %s", ErrAgentGroupRatioUnknown, group)
		}
		if err := validateAgentGroupRatioValue(ratio); err != nil {
			return nil, fmt.Errorf("%w: %s", err, group)
		}
		merged[group] = ratio
	}
	return merged, nil
}

func effectiveAgentPricing(raw string) (map[string]float64, []string, error) {
	storage, err := decodeAgentPricing(raw)
	if err != nil {
		return nil, nil, err
	}
	extraGroups := normalizeAgentExtraGroups(storage.ExtraGroups)
	ratios, err := mergeAgentGroupRatios(storage.Ratios, nil, allowedAgentGroupFallbacks(extraGroups))
	return ratios, extraGroups, err
}

func effectiveCustomerRatios(raw string, agentRatios map[string]float64) (map[string]float64, error) {
	storage, err := decodeAgentPricing(raw)
	if err != nil {
		return nil, err
	}
	return mergeAgentGroupRatios(storage.Ratios, nil, agentRatios)
}

func GetAgentGroupPricing(agentID int) (map[string]float64, []string, error) {
	agent, err := GetAgentByID(agentID)
	if err != nil {
		return nil, nil, err
	}
	return effectiveAgentPricing(agent.AgentGroupRatios)
}

func GetAgentGroupRatios(agentID int) (map[string]float64, error) {
	ratios, _, err := GetAgentGroupPricing(agentID)
	return ratios, err
}

func getAgentGroupPricingForUpdate(tx *gorm.DB, agentID int) (map[string]float64, []string, error) {
	var agent User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND role = ? AND deleted_at IS NULL", agentID, common.RoleAgentUser).First(&agent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrAgentNotFound
		}
		return nil, nil, err
	}
	return effectiveAgentPricing(agent.AgentGroupRatios)
}

func UpdateAgentGroupRatios(agentID int, updates map[string]float64) error {
	_, extraGroups, err := GetAgentGroupPricing(agentID)
	if err != nil {
		return err
	}
	return UpdateAgentGroupPricing(agentID, updates, extraGroups)
}

func UpdateAgentGroupPricing(agentID int, updates map[string]float64, requestedExtraGroups []string) error {
	extraGroups, err := validateAgentExtraGroups(requestedExtraGroups)
	if err != nil {
		return err
	}
	var customerIDs []int
	err = DB.Transaction(func(tx *gorm.DB) error {
		currentRatios, _, err := getAgentGroupPricingForUpdate(tx, agentID)
		if err != nil {
			return err
		}
		nextRatios, err := mergeAgentGroupRatios(currentRatios, updates, allowedAgentGroupFallbacks(extraGroups))
		if err != nil {
			return err
		}
		raw, err := encodeAgentPricing(nextRatios, extraGroups)
		if err != nil {
			return err
		}
		if err := tx.Model(&User{}).Where("id = ?", agentID).Update("agent_group_ratios", raw).Error; err != nil {
			return err
		}

		var customers []User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "agent_group_ratios").Where("agent_id = ? AND role = ? AND deleted_at IS NULL", agentID, common.RoleCommonUser).Find(&customers).Error; err != nil {
			return err
		}
		for _, customer := range customers {
			customerRatios, err := effectiveCustomerRatios(customer.AgentGroupRatios, currentRatios)
			if err != nil {
				return err
			}
			nextCustomerRatios := make(map[string]float64, len(nextRatios))
			for group, cost := range nextRatios {
				ratio, ok := customerRatios[group]
				if !ok || ratio < cost {
					ratio = cost
				}
				nextCustomerRatios[group] = ratio
			}
			customerRaw, err := encodeAgentPricing(nextCustomerRatios, extraGroups)
			if err != nil {
				return err
			}
			if customerRaw == customer.AgentGroupRatios {
				continue
			}
			if err := tx.Model(&User{}).Where("id = ?", customer.Id).Update("agent_group_ratios", customerRaw).Error; err != nil {
				return err
			}
			customerIDs = append(customerIDs, customer.Id)
		}
		return nil
	})
	if err != nil {
		return err
	}
	_ = InvalidateUserCache(agentID)
	for _, customerID := range customerIDs {
		_ = InvalidateUserCache(customerID)
	}
	return nil
}

func GetAgentCustomerGroupRatios(agentID, customerID int) (map[string]float64, error) {
	customer, err := GetAgentCustomer(agentID, customerID)
	if err != nil {
		return nil, err
	}
	agentRatios, err := GetAgentGroupRatios(agentID)
	if err != nil {
		return nil, err
	}
	return effectiveCustomerRatios(customer.AgentGroupRatios, agentRatios)
}

func UpdateAgentCustomerGroupRatios(agentID, customerID int, updates map[string]float64) error {
	err := DB.Transaction(func(tx *gorm.DB) error {
		agentRatios, extraGroups, err := getAgentGroupPricingForUpdate(tx, agentID)
		if err != nil {
			return err
		}
		var customer User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND agent_id = ? AND role = ? AND deleted_at IS NULL", customerID, agentID, common.RoleCommonUser).First(&customer).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAgentCustomerDenied
			}
			return err
		}
		current, err := effectiveCustomerRatios(customer.AgentGroupRatios, agentRatios)
		if err != nil {
			return err
		}
		next, err := mergeAgentGroupRatios(current, updates, agentRatios)
		if err != nil {
			return err
		}
		for group, ratio := range next {
			if ratio < agentRatios[group] {
				return fmt.Errorf("%w: %s", ErrAgentGroupRatioBelowCost, group)
			}
		}
		raw, err := encodeAgentPricing(next, extraGroups)
		if err != nil {
			return err
		}
		return tx.Model(&User{}).Where("id = ? AND agent_id = ?", customerID, agentID).Update("agent_group_ratios", raw).Error
	})
	if err != nil {
		return err
	}
	return InvalidateUserCache(customerID)
}

func AgentGroupAllowed(raw, group string) bool {
	if group == "auto" {
		return false
	}
	if _, ok := currentUserSelectableGroupRatios()[group]; ok {
		return true
	}
	storage, err := decodeAgentPricing(raw)
	if err != nil || storage.Version < agentPricingVersion {
		return false
	}
	for _, extraGroup := range storage.ExtraGroups {
		if extraGroup == group {
			return ratio_setting.ContainsGroupRatio(group)
		}
	}
	return false
}

func AgentAllowedGroupNames(raw string) []string {
	allowed := currentUserSelectableGroupRatios()
	storage, err := decodeAgentPricing(raw)
	if err == nil && storage.Version >= agentPricingVersion {
		platformRatios := CurrentPlatformGroupRatios()
		for _, group := range storage.ExtraGroups {
			if ratio, ok := platformRatios[group]; ok {
				allowed[group] = ratio
			}
		}
	}
	groups := make([]string, 0, len(allowed))
	for group := range allowed {
		groups = append(groups, group)
	}
	sort.Strings(groups)
	return groups
}

func ResolveAgentCustomerGroupRatio(raw, group string, fallback float64) float64 {
	if !AgentGroupAllowed(raw, group) {
		return fallback
	}
	ratios, err := decodeAgentGroupRatios(raw)
	if err != nil {
		common.SysError("failed to decode agent group ratios: " + err.Error())
		return fallback
	}
	ratio, ok := ratios[group]
	if !ok || validateAgentGroupRatioValue(ratio) != nil {
		return fallback
	}
	return ratio
}

func GetAgentCustomerGroupRatio(userID int, group string, fallback float64) float64 {
	var user User
	if err := DB.Select("agent_id", "agent_group_ratios").First(&user, userID).Error; err != nil || user.AgentId == nil {
		return fallback
	}
	return ResolveAgentCustomerGroupRatio(user.AgentGroupRatios, group, fallback)
}
