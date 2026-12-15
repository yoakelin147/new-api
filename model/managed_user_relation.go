package model

import (
	"errors"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ManagedUserRelation records the customers whose read-only data scope is
// assigned to a sales user, directly or through a reseller.
type ManagedUserRelation struct {
	Id             int   `json:"id" gorm:"primaryKey"`
	ManagerUserId  int   `json:"manager_user_id" gorm:"not null;index;uniqueIndex:idx_manager_customer"`
	CustomerUserId int   `json:"customer_user_id" gorm:"not null;index:idx_managed_customer_user;uniqueIndex:idx_manager_customer"`
	CreatedBy      int   `json:"created_by" gorm:"not null;default:0"`
	CreatedAt      int64 `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt      int64 `json:"updated_at" gorm:"autoUpdateTime"`
}

type SalesUserSummary struct {
	Id            int    `json:"id"`
	Username      string `json:"username"`
	DisplayName   string `json:"display_name"`
	Status        int    `json:"status"`
	CustomerCount int64  `json:"customer_count"`
}

type ManagedCustomerSummary struct {
	Id          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Status      int    `json:"status"`
	AgentName   string `json:"agent_name,omitempty"`
	Role        int    `json:"role,omitempty"`
}

func ListSalesUsers(keyword string, startIdx int, num int) ([]SalesUserSummary, int64, error) {
	baseQuery := DB.Model(&User{}).
		Where("role = ?", common.RoleSalesUser).
		Where("deleted_at IS NULL")
	keyword = strings.TrimSpace(keyword)
	if keyword != "" {
		like := "%" + keyword + "%"
		baseQuery = baseQuery.Where("username LIKE ? OR display_name LIKE ? OR email LIKE ?", like, like, like)
	}

	var total int64
	if err := baseQuery.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var salesUsers []SalesUserSummary
	err := baseQuery.
		Select("users.id, users.username, users.display_name, users.status, COUNT(managed_user_relations.id) AS customer_count").
		Joins("LEFT JOIN managed_user_relations ON managed_user_relations.manager_user_id = users.id").
		Group("users.id, users.username, users.display_name, users.status").
		Order("users.id DESC").
		Limit(num).
		Offset(startIdx).
		Scan(&salesUsers).Error
	return salesUsers, total, err
}

func ListManagedCustomers(managerUserId int) ([]ManagedCustomerSummary, error) {
	var customers []ManagedCustomerSummary
	err := managedCustomersQuery(managerUserId).
		Select("users.id, users.username, users.display_name, users.status, COALESCE(NULLIF(agent.display_name, ''), agent.username, '') AS agent_name").
		Order("users.id DESC").Scan(&customers).Error
	return customers, err
}

// Sales log subjects include directly assigned resellers, not the parents of individually assigned customers.
func ListManagedLogSubjects(managerUserID int) ([]ManagedCustomerSummary, error) {
	var subjects []ManagedCustomerSummary
	err := managedLogSubjectsQuery(managerUserID).
		Select("users.id, users.username, users.display_name, users.status, users.role, COALESCE(NULLIF(agent.display_name, ''), agent.username, '') AS agent_name").
		Order("users.role DESC, users.id DESC").Scan(&subjects).Error
	return subjects, err
}

func ListAgentCustomerSubjects(agentID int) ([]ManagedCustomerSummary, error) {
	var customers []ManagedCustomerSummary
	query := managedReportUsers().Where("users.role = ? AND agent.id IS NOT NULL", common.RoleCommonUser)
	if agentID > 0 {
		query = query.Where("agent.id = ?", agentID)
	}
	err := query.Select("users.id, users.username, users.display_name, users.status, COALESCE(NULLIF(agent.display_name, ''), agent.username, '') AS agent_name").
		Order("users.id DESC").Scan(&customers).Error
	return customers, err
}

func managedReportUsers() *gorm.DB {
	return DB.Table("users").
		Joins("LEFT JOIN users AS agent ON users.role = ? AND agent.id = users.agent_id AND agent.role = ? AND agent.deleted_at IS NULL", common.RoleCommonUser, common.RoleAgentUser).
		Where("users.deleted_at IS NULL")
}

func managedLogSubjectsQuery(managerUserId int) *gorm.DB {
	return managedReportUsers().Where("users.role IN ?", []int{common.RoleCommonUser, common.RoleAgentUser}).
		Where(`EXISTS (SELECT 1 FROM managed_user_relations AS assignment
		WHERE assignment.manager_user_id = ? AND (assignment.customer_user_id = users.id OR assignment.customer_user_id = agent.id))`, managerUserId)
}

func managedCustomersQuery(managerUserId int) *gorm.DB {
	return managedLogSubjectsQuery(managerUserId).Where("users.role = ?", common.RoleCommonUser)
}

// ManagedLogSubjectIDs uses the same authorization predicate for the picker, log rows and stats.
func ManagedLogSubjectIDs(managerUserID, requestedID int) ([]int, error) {
	query := managedLogSubjectsQuery(managerUserID)
	if requestedID > 0 {
		query = query.Where("users.id = ?", requestedID)
	}
	var ids []int
	err := query.Pluck("users.id", &ids).Error
	return ids, err
}

// The assignment editor lists only direct bindings so unbinding a reseller stays explicit.
func ListManagedCustomersPage(managerUserId int, startIdx int, num int) ([]ManagedCustomerSummary, int64, error) {
	baseQuery := DB.Table("users").
		Joins("JOIN managed_user_relations ON managed_user_relations.customer_user_id = users.id").
		Where("managed_user_relations.manager_user_id = ? AND users.deleted_at IS NULL AND users.role IN ?", managerUserId, []int{common.RoleCommonUser, common.RoleAgentUser})
	var total int64
	if err := baseQuery.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var customers []ManagedCustomerSummary
	err := baseQuery.Select("users.id, users.username, users.display_name, users.status, users.role").
		Order("users.id DESC").Limit(num).Offset(startIdx).Scan(&customers).Error
	return customers, total, err
}

func SearchAvailableManagedCustomers(managerUserId int, keyword string, startIdx int, num int) ([]ManagedCustomerSummary, int64, error) {
	assignedCustomers := DB.Model(&ManagedUserRelation{}).
		Select("customer_user_id").
		Where("manager_user_id = ?", managerUserId)
	baseQuery := DB.Model(&User{}).
		Where("role IN ?", []int{common.RoleCommonUser, common.RoleAgentUser}).
		Where("deleted_at IS NULL").
		Where("id NOT IN (?)", assignedCustomers)
	keyword = strings.TrimSpace(keyword)
	if keyword != "" {
		like := "%" + keyword + "%"
		baseQuery = baseQuery.Where("username LIKE ? OR display_name LIKE ? OR email LIKE ?", like, like, like)
	}

	var total int64
	if err := baseQuery.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var customers []ManagedCustomerSummary
	err := baseQuery.
		Select("id, username, display_name, status, role").
		Order("id DESC").
		Limit(num).
		Offset(startIdx).
		Scan(&customers).Error
	return customers, total, err
}

func AssignManagedCustomers(managerUserId int, customerUserIds []int, createdBy int) error {
	if len(customerUserIds) == 0 {
		return errors.New("请选择至少一个客户")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var manager User
		if err := tx.Where("id = ? AND role = ? AND deleted_at IS NULL", managerUserId, common.RoleSalesUser).First(&manager).Error; err != nil {
			return errors.New("销售账号不存在或角色不正确")
		}

		var customerCount int64
		if err := tx.Model(&User{}).
			Where("id IN ? AND role IN ? AND deleted_at IS NULL", customerUserIds, []int{common.RoleCommonUser, common.RoleAgentUser}).
			Count(&customerCount).Error; err != nil {
			return err
		}
		if customerCount != int64(len(customerUserIds)) {
			return errors.New("只能关联普通客户或代理商账号")
		}

		var assignedCount int64
		if err := tx.Model(&ManagedUserRelation{}).
			Where("manager_user_id = ? AND customer_user_id IN ?", managerUserId, customerUserIds).
			Count(&assignedCount).Error; err != nil {
			return err
		}
		if assignedCount > 0 {
			return errors.New("部分客户已分配给当前销售，请勿重复分配")
		}

		relations := make([]ManagedUserRelation, 0, len(customerUserIds))
		for _, customerUserId := range customerUserIds {
			relations = append(relations, ManagedUserRelation{
				ManagerUserId:  managerUserId,
				CustomerUserId: customerUserId,
				CreatedBy:      createdBy,
			})
		}
		return tx.Create(&relations).Error
	})
}

func RemoveManagedCustomer(managerUserId int, customerUserId int) error {
	return RemoveManagedCustomers(managerUserId, []int{customerUserId})
}

func RemoveManagedCustomers(managerUserId int, customerUserIds []int) error {
	if len(customerUserIds) == 0 {
		return errors.New("请选择至少一个客户")
	}
	uniqueCustomerUserIds := make([]int, 0, len(customerUserIds))
	seenCustomerUserIds := make(map[int]struct{}, len(customerUserIds))
	for _, customerUserId := range customerUserIds {
		if _, seen := seenCustomerUserIds[customerUserId]; seen {
			continue
		}
		seenCustomerUserIds[customerUserId] = struct{}{}
		uniqueCustomerUserIds = append(uniqueCustomerUserIds, customerUserId)
	}

	return DB.Transaction(func(tx *gorm.DB) error {
		var relationCount int64
		if err := tx.Model(&ManagedUserRelation{}).
			Where("manager_user_id = ? AND customer_user_id IN ?", managerUserId, uniqueCustomerUserIds).
			Count(&relationCount).Error; err != nil {
			return err
		}
		if relationCount != int64(len(uniqueCustomerUserIds)) {
			return errors.New("未找到该客户归属关系")
		}
		return tx.Where("manager_user_id = ? AND customer_user_id IN ?", managerUserId, uniqueCustomerUserIds).
			Delete(&ManagedUserRelation{}).Error
	})
}

func GetManagedCustomerIds(managerUserId int) ([]int, error) {
	var customerUserIds []int
	err := managedCustomersQuery(managerUserId).Pluck("users.id", &customerUserIds).Error
	return customerUserIds, err
}

func CanAccessManagedCustomer(managerUserId int, customerUserId int) (bool, error) {
	var count int64
	err := managedCustomersQuery(managerUserId).Where("users.id = ?", customerUserId).Count(&count).Error
	return count > 0, err
}

func GetCustomerSalesUserIds(customerUserId int) ([]int, error) {
	salesUserIds := []int{}
	err := DB.Model(&ManagedUserRelation{}).
		Joins("JOIN users ON users.id = managed_user_relations.manager_user_id").
		Where("customer_user_id = ? AND users.role = ? AND users.deleted_at IS NULL", customerUserId, common.RoleSalesUser).
		Order("manager_user_id").Pluck("manager_user_id", &salesUserIds).Error
	return salesUserIds, err
}

// SetCustomerSales replaces assignments within the caller's user-save transaction.
// Unchanged relations retain their original creator and timestamps.
func SetCustomerSales(tx *gorm.DB, customerUserId int, salesUserIds []int, createdBy int) error {
	var customer User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "role").First(&customer, customerUserId).Error; err != nil {
		return err
	}
	if len(salesUserIds) > 0 && customer.Role != common.RoleCommonUser && customer.Role != common.RoleAgentUser {
		return errors.New("只有普通用户和代理商可以关联销售")
	}
	selected := make(map[int]bool, len(salesUserIds))
	for _, id := range salesUserIds {
		if id <= 0 || selected[id] {
			return errors.New("销售列表包含无效或重复的账号 ID")
		}
		selected[id] = true
	}
	if len(salesUserIds) > 0 {
		var sales []User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
			Where("id IN ? AND role = ?", salesUserIds, common.RoleSalesUser).Order("id").Find(&sales).Error; err != nil {
			return err
		}
		if len(sales) != len(salesUserIds) {
			return errors.New("销售账号不存在或角色不正确，请刷新销售列表")
		}
	}
	var existing []int
	if err := tx.Model(&ManagedUserRelation{}).Where("customer_user_id = ?", customerUserId).
		Pluck("manager_user_id", &existing).Error; err != nil {
		return err
	}
	newRelations := make([]ManagedUserRelation, 0, len(salesUserIds))
	for _, id := range existing {
		delete(selected, id)
	}
	for _, id := range salesUserIds {
		if selected[id] {
			newRelations = append(newRelations, ManagedUserRelation{
				ManagerUserId: id, CustomerUserId: customerUserId, CreatedBy: createdBy,
			})
		}
	}
	remove := tx.Where("customer_user_id = ?", customerUserId)
	if len(salesUserIds) > 0 {
		remove = remove.Where("manager_user_id NOT IN ?", salesUserIds)
	}
	if err := remove.Delete(&ManagedUserRelation{}).Error; err != nil {
		return err
	}
	if len(newRelations) > 0 {
		return tx.Create(&newRelations).Error
	}
	return nil
}

func DeleteManagedUserRelations(tx *gorm.DB, userId int) error {
	if userId <= 0 {
		return fmt.Errorf("invalid user id: %d", userId)
	}
	return tx.Where("manager_user_id = ? OR customer_user_id = ?", userId, userId).
		Delete(&ManagedUserRelation{}).Error
}
