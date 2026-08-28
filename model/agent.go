package model

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrAgentNotFound         = errors.New("代理商不存在")
	ErrAgentCustomerDenied   = errors.New("无权访问该代理商客户")
	ErrAgentHasCustomers     = errors.New("代理商仍有客户归属，请先迁移或删除客户")
	ErrAgentHasQuota         = errors.New("代理商仍有余额，请先处理全部额度")
	ErrAgentCustomerHasQuota = errors.New("客户仍有余额，请先回收全部额度")
	ErrAgentCustomerRole     = errors.New("代理商客户不能通过通用用户管理修改角色")
	ErrInvalidAgentRatio     = errors.New("代理商倍率必须是大于 0 的有限数值")
	ErrAgentGroupDenied      = errors.New("代理商无权使用该分组")
)

// MaxAgentRatio bounds the user-controlled pricing layer before it reaches
// quota calculations and the decimal database columns.
const MaxAgentRatio = 1000.0

type AgentSummary struct {
	Id                  int                `json:"id"`
	Username            string             `json:"username"`
	DisplayName         string             `json:"display_name"`
	Status              int                `json:"status"`
	Quota               int                `json:"quota"`
	AgentGroupRatiosRaw string             `json:"-" gorm:"column:agent_group_ratios"`
	AgentGroupRatios    map[string]float64 `json:"group_ratios" gorm:"-"`
	ExtraGroups         []string           `json:"extra_groups" gorm:"-"`
	CustomerCount       int64              `json:"customer_count"`
}

type AgentCustomerSummary struct {
	Id                  int                `json:"id"`
	Username            string             `json:"username"`
	DisplayName         string             `json:"display_name"`
	Status              int                `json:"status"`
	Quota               int                `json:"quota"`
	UsedQuota           int                `json:"used_quota"`
	Group               string             `json:"group"`
	AgentGroupRatiosRaw string             `json:"-" gorm:"column:agent_group_ratios"`
	GroupRatios         map[string]float64 `json:"group_ratios" gorm:"-"`
	CreatedAt           int64              `json:"created_at"`
}

// AgentCustomerOption is the minimal customer identity exposed to an agent's
// reporting filters. It intentionally excludes quota, pricing and credentials.
type AgentCustomerOption struct {
	Id          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Status      int    `json:"status"`
}

type AgentCustomerListFilter struct {
	Keyword string
	Status  int
	Group   string
}

func normalizeAgentRatio(ratio float64) (float64, error) {
	if ratio == 0 {
		return 1, nil
	}
	if ratio <= 0 || ratio > MaxAgentRatio || math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		return 0, ErrInvalidAgentRatio
	}
	return ratio, nil
}

func ListAgents(keyword string, startIdx int, pageSize int) ([]AgentSummary, int64, error) {
	query := DB.Model(&User{}).Where("users.role = ? AND users.deleted_at IS NULL", common.RoleAgentUser)
	keyword = strings.TrimSpace(keyword)
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("users.username LIKE ? OR users.display_name LIKE ? OR users.email LIKE ?", like, like, like)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var agents []AgentSummary
	err := query.Select("users.id, users.username, users.display_name, users.status, users.quota, users.agent_group_ratios, COUNT(customers.id) AS customer_count").
		Joins("LEFT JOIN users AS customers ON customers.agent_id = users.id AND customers.role = ? AND customers.deleted_at IS NULL", common.RoleCommonUser).
		Group("users.id, users.username, users.display_name, users.status, users.quota, users.agent_group_ratios").
		Order("users.id DESC").Limit(pageSize).Offset(startIdx).Scan(&agents).Error
	if err != nil {
		return nil, 0, err
	}
	for i := range agents {
		agents[i].AgentGroupRatios, agents[i].ExtraGroups, err = effectiveAgentPricing(agents[i].AgentGroupRatiosRaw)
		if err != nil {
			return nil, 0, err
		}
	}
	return agents, total, err
}

func GetAgentByID(id int) (*User, error) {
	if id <= 0 {
		return nil, ErrAgentNotFound
	}
	var agent User
	if err := DB.Where("id = ? AND role = ? AND deleted_at IS NULL", id, common.RoleAgentUser).First(&agent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAgentNotFound
		}
		return nil, err
	}
	return &agent, nil
}

func CreateAgent(user *User) error {
	groupRatios, err := encodeAgentPricing(currentUserSelectableGroupRatios(), nil)
	if err != nil {
		return err
	}
	if strings.TrimSpace(user.Username) == "" || user.Password == "" {
		return errors.New("代理商账号和密码不能为空")
	}
	hashed, err := common.Password2Hash(user.Password)
	if err != nil {
		return err
	}
	user.Password = hashed
	user.Role = common.RoleAgentUser
	user.AgentMinRatio = 1
	user.AgentRatio = 1
	user.AgentGroupRatios = groupRatios
	user.Quota = 0
	user.AffCode = common.GetRandomString(4)
	if user.DisplayName == "" {
		user.DisplayName = user.Username
	}
	prepareAgentSidebar(user)
	return DB.Create(user).Error
}

func prepareAgentSidebar(user *User) {
	setting := user.GetSetting()
	setting.SidebarModules = generateDefaultSidebarConfigForRole(user.Role)
	user.SetSetting(setting)
}

func CreateAgentCustomer(agentID int, customer *User) error {
	if strings.TrimSpace(customer.Username) == "" || customer.Password == "" {
		return errors.New("客户账号和密码不能为空")
	}
	hashed, err := common.Password2Hash(customer.Password)
	if err != nil {
		return err
	}
	customer.Password = hashed
	customer.Role = common.RoleCommonUser
	customer.AgentId = &agentID
	customer.AgentRatio = 1
	customer.AgentMinRatio = 1
	if customer.Group == "" {
		customer.Group = "default"
	}
	customer.Quota = 0
	customer.AffCode = common.GetRandomString(4)
	if customer.DisplayName == "" {
		customer.DisplayName = customer.Username
	}
	prepareAgentSidebar(customer)
	return DB.Transaction(func(tx *gorm.DB) error {
		agentRatios, extraGroups, err := getAgentGroupPricingForUpdate(tx, agentID)
		if err != nil {
			return err
		}
		if _, allowed := agentRatios[customer.Group]; !allowed {
			return fmt.Errorf("%w: %s", ErrAgentGroupDenied, customer.Group)
		}
		groupRatios, err := encodeAgentPricing(agentRatios, extraGroups)
		if err != nil {
			return err
		}
		customer.AgentGroupRatios = groupRatios
		return tx.Create(customer).Error
	})
}

func ListAgentCustomers(agentID int, startIdx int, pageSize int, filter AgentCustomerListFilter) ([]AgentCustomerSummary, int64, error) {
	query := DB.Model(&User{}).Where("users.agent_id = ? AND users.role = ? AND users.deleted_at IS NULL", agentID, common.RoleCommonUser)
	keyword := strings.TrimSpace(filter.Keyword)
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("users.username LIKE ? OR users.display_name LIKE ? OR users.email LIKE ?", like, like, like)
	}
	if filter.Status == common.UserStatusEnabled || filter.Status == common.UserStatusDisabled {
		query = query.Where("users.status = ?", filter.Status)
	}
	if group := strings.TrimSpace(filter.Group); group != "" {
		query = query.Where(commonGroupCol+" = ?", group)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var customers []AgentCustomerSummary
	err := query.Select("id, username, display_name, status, quota, used_quota, " + commonGroupCol + ", agent_group_ratios, created_at").
		Order("id DESC").Limit(pageSize).Offset(startIdx).Find(&customers).Error
	if err != nil {
		return nil, 0, err
	}
	agentRatios, err := GetAgentGroupRatios(agentID)
	if err != nil {
		return nil, 0, err
	}
	for i := range customers {
		customers[i].GroupRatios, err = effectiveCustomerRatios(customers[i].AgentGroupRatiosRaw, agentRatios)
		if err != nil {
			return nil, 0, err
		}
	}
	return customers, total, err
}

func ListAgentCustomerIDs(agentID int) ([]int, error) {
	var ids []int
	err := DB.Model(&User{}).Where("agent_id = ? AND role = ? AND deleted_at IS NULL", agentID, common.RoleCommonUser).Pluck("id", &ids).Error
	return ids, err
}

// ListAgentCustomerOptions returns only customers owned by agentID. Keeping
// this query scoped in the model layer prevents reporting callers from
// accidentally falling back to the global users table.
func ListAgentCustomerOptions(agentID int) ([]AgentCustomerOption, error) {
	var customers []AgentCustomerOption
	err := DB.Model(&User{}).
		Select("id, username, display_name, status").
		Where("agent_id = ? AND role = ? AND deleted_at IS NULL", agentID, common.RoleCommonUser).
		Order("id DESC").
		Find(&customers).Error
	return customers, err
}

func GetAgentCustomer(agentID int, customerID int) (*User, error) {
	var customer User
	err := DB.Omit("password").Where("id = ? AND agent_id = ? AND role = ? AND deleted_at IS NULL", customerID, agentID, common.RoleCommonUser).First(&customer).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAgentCustomerDenied
	}
	return &customer, err
}

func UpdateAgentCustomer(agentID int, customer *User, updatePassword bool) error {
	return updateAgentCustomer(agentID, customer, updatePassword, nil)
}

// UpdateAgentCustomerWithGroupRatios 在同一个事务内更新客户资料和分组定价，
// 避免倍率校验失败时只保存了部分客户资料。
func UpdateAgentCustomerWithGroupRatios(agentID int, customer *User, updatePassword bool, groupRatios map[string]float64) error {
	return updateAgentCustomer(agentID, customer, updatePassword, groupRatios)
}

func updateAgentCustomer(agentID int, customer *User, updatePassword bool, groupRatios map[string]float64) error {
	err := DB.Transaction(func(tx *gorm.DB) error {
		var current User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Omit("password").Where("id = ? AND agent_id = ? AND role = ? AND deleted_at IS NULL", customer.Id, agentID, common.RoleCommonUser).First(&current).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAgentCustomerDenied
			}
			return err
		}
		agentRatios, extraGroups, err := getAgentGroupPricingForUpdate(tx, agentID)
		if err != nil {
			return err
		}
		group := customer.Group
		if group == "" {
			group = current.Group
			if group == "" {
				group = "default"
			}
		}
		if _, ok := agentRatios[group]; !ok {
			return fmt.Errorf("%w: %s", ErrAgentGroupDenied, group)
		}
		updates := map[string]interface{}{"display_name": customer.DisplayName, "status": customer.Status, "group": group}
		if customer.Status != common.UserStatusEnabled && customer.Status != common.UserStatusDisabled {
			updates["status"] = current.Status
		}
		if updatePassword {
			hashed, err := common.Password2Hash(customer.Password)
			if err != nil {
				return err
			}
			updates["password"] = hashed
		}
		if groupRatios != nil {
			currentRatios, err := effectiveCustomerRatios(current.AgentGroupRatios, agentRatios)
			if err != nil {
				return err
			}
			nextRatios, err := mergeAgentGroupRatios(currentRatios, groupRatios, agentRatios)
			if err != nil {
				return err
			}
			for pricingGroup, ratio := range nextRatios {
				if ratio < agentRatios[pricingGroup] {
					return fmt.Errorf("%w: %s", ErrAgentGroupRatioBelowCost, pricingGroup)
				}
			}
			raw, err := encodeAgentPricing(nextRatios, extraGroups)
			if err != nil {
				return err
			}
			updates["agent_group_ratios"] = raw
		}
		if err := tx.Model(&User{}).Where("id = ? AND agent_id = ?", current.Id, agentID).Updates(updates).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	return InvalidateUserCache(customer.Id)
}

func DeleteAgentCustomer(agentID int, customerID int) error {
	customer, err := GetAgentCustomer(agentID, customerID)
	if err != nil {
		return err
	}
	if customer.Quota != 0 {
		return ErrAgentCustomerHasQuota
	}
	return HardDeleteUserById(customerID)
}

func validateAgentUserDeletion(tx *gorm.DB, userID int) error {
	var user User
	if err := tx.Unscoped().Select("role", "agent_id", "quota").First(&user, userID).Error; err != nil {
		return err
	}
	if user.Role == common.RoleAgentUser {
		var customerCount int64
		if err := tx.Unscoped().Model(&User{}).Where("agent_id = ?", userID).Count(&customerCount).Error; err != nil {
			return err
		}
		if customerCount > 0 {
			return ErrAgentHasCustomers
		}
		if user.Quota != 0 {
			return ErrAgentHasQuota
		}
	}
	if user.AgentId != nil && user.Quota != 0 {
		return ErrAgentCustomerHasQuota
	}
	return nil
}

func validateAgentRoleChange(tx *gorm.DB, user *User, role int) error {
	if role == user.Role {
		return nil
	}
	if user.AgentId != nil {
		return ErrAgentCustomerRole
	}
	if user.Role != common.RoleAgentUser {
		return nil
	}
	var customerCount int64
	if err := tx.Unscoped().Model(&User{}).Where("agent_id = ?", user.Id).Count(&customerCount).Error; err != nil {
		return err
	}
	if customerCount > 0 {
		return ErrAgentHasCustomers
	}
	if user.Quota != 0 {
		return ErrAgentHasQuota
	}
	return nil
}

// GetAgentCustomerRatio returns a positive customer multiplier, or 1 for legacy users.
func GetAgentCustomerRatio(userID int) float64 {
	var ratio float64
	if err := DB.Model(&User{}).Where("id = ? AND agent_id IS NOT NULL", userID).Pluck("agent_ratio", &ratio).Error; err != nil || ratio <= 0 || ratio > MaxAgentRatio || math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		return 1
	}
	return ratio
}

func UpdateAgentProfile(id int, displayName string, status int, minRatio float64) error {
	if status != common.UserStatusEnabled && status != common.UserStatusDisabled {
		return errors.New("代理商状态无效")
	}
	ratio, err := normalizeAgentRatio(minRatio)
	if err != nil {
		return err
	}
	var belowMinimum int64
	if err := DB.Model(&User{}).
		Where("agent_id = ? AND role = ? AND deleted_at IS NULL AND agent_ratio < ?", id, common.RoleCommonUser, ratio).
		Count(&belowMinimum).Error; err != nil {
		return err
	}
	if belowMinimum > 0 {
		return errors.New("新的最低倍率高于现有客户倍率，请先调整客户倍率")
	}
	result := DB.Model(&User{}).Where("id = ? AND role = ?", id, common.RoleAgentUser).Updates(map[string]interface{}{
		"display_name":    displayName,
		"status":          status,
		"agent_min_ratio": ratio,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrAgentNotFound
	}
	return InvalidateUserCache(id)
}
