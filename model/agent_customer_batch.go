package model

import (
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const MaxAgentCustomerBatchIDs = 500

type AgentCustomerFilter struct {
	Keyword       string `json:"q"`
	Status        int    `json:"status"`
	UserGroup     string `json:"user_group"`
	PlatformGroup string `json:"-"`
}

func AgentCustomerQuery(db *gorm.DB, agentID int, filter AgentCustomerFilter) (*gorm.DB, error) {
	if agentID <= 0 {
		return nil, ErrAgentAccess
	}
	db = db.Model(&User{}).Where("agent_id = ? AND role = ?", agentID, common.RoleCommonUser)
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		if len([]rune(keyword)) > 80 {
			return nil, errors.New("搜索词过长")
		}
		pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(keyword)) + "%"
		db = db.Where("(LOWER(username) LIKE ? ESCAPE '!' OR LOWER(display_name) LIKE ? ESCAPE '!')", pattern, pattern)
	}
	if filter.Status != 0 {
		if filter.Status != common.UserStatusEnabled && filter.Status != common.UserStatusDisabled {
			return nil, errors.New("客户状态筛选无效")
		}
		db = db.Where("status = ?", filter.Status)
	}
	if filter.UserGroup != "" {
		group := filter.UserGroup
		if group == "default" {
			group = ""
		}
		db = db.Where("agent_customer_group = ?", group)
	} else if filter.PlatformGroup != "" {
		db = db.Where(clause.Eq{Column: clause.Column{Name: "group"}, Value: filter.PlatformGroup})
	}
	return db, nil
}

type AgentCustomerBatchGroup struct {
	CustomerIDs   []int                `json:"customer_ids"`
	Filter        *AgentCustomerFilter `json:"filter"`
	ExpectedCount int64                `json:"expected_count"`
	UserGroup     *string              `json:"user_group"`
}

// MoveAgentCustomers changes only organization membership, not platform routes or personal prices.
func MoveAgentCustomers(agentID int, batch AgentCustomerBatchGroup) (int64, error) {
	byID := batch.Filter == nil && len(batch.CustomerIDs) > 0 && len(batch.CustomerIDs) <= MaxAgentCustomerBatchIDs
	byFilter := batch.Filter != nil && len(batch.CustomerIDs) == 0 && batch.ExpectedCount > 0
	if batch.UserGroup == nil || (!byID && !byFilter) {
		return 0, errors.New("请选择有效的客户和目标用户组（手动选择最多 500 个客户）")
	}
	ids := make(map[int]struct{}, len(batch.CustomerIDs))
	for _, id := range batch.CustomerIDs {
		if _, exists := ids[id]; id <= 0 || exists {
			return 0, errors.New("客户标识无效或重复")
		}
		ids[id] = struct{}{}
	}
	var changed int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		agent, err := lockAgent(tx, agentID)
		if err != nil {
			return err
		}
		if agent.Status != common.UserStatusEnabled {
			return ErrAgentAccess
		}
		if err := validateAgentCustomerGroup(agent, "", *batch.UserGroup); err != nil {
			return err
		}
		filter := AgentCustomerFilter{}
		if batch.Filter != nil {
			filter = *batch.Filter
		}
		query, err := AgentCustomerQuery(tx, agentID, filter)
		if err != nil {
			return err
		}
		if byID {
			query = query.Where("id IN ?", batch.CustomerIDs)
		}
		// Both group deletion and customer assignment lock the reseller before writing.
		var count int64
		if err := query.Session(&gorm.Session{}).Count(&count).Error; err != nil {
			return err
		}
		if byID && count != int64(len(batch.CustomerIDs)) {
			return ErrAgentAccess
		}
		if byFilter && count != batch.ExpectedCount {
			return errors.New("筛选结果已变化，请重新选择客户后再批量换组")
		}
		result := query.Where("agent_customer_group <> ?", *batch.UserGroup).
			Update("agent_customer_group", *batch.UserGroup)
		changed = result.RowsAffected
		return result.Error
	})
	if err != nil {
		return 0, err
	}
	return changed, nil
}
