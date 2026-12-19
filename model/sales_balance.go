package model

import (
	"context"
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SubjectID zero is the sales account's default. A missing row inherits the
// next level. Explicit zero therefore remains distinct from resetting a rule.
type SalesBalanceThreshold struct {
	ManagerID int `gorm:"primaryKey;autoIncrement:false"`
	SubjectID int `gorm:"primaryKey;autoIncrement:false"`
	Threshold int `gorm:"not null"`
}

func SetSalesBalanceThreshold(ctx context.Context, managerID, subjectID int, threshold *int) error {
	if managerID <= 0 || subjectID < 0 || (threshold != nil && (*threshold < 0 || *threshold > common.MaxQuota)) {
		return ErrSalesBalanceFilter
	}
	if subjectID > 0 {
		var count int64
		if err := managedLogSubjectsQuery(managerID).WithContext(ctx).Where("users.id = ?", subjectID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return ErrSalesBalanceScope
		}
	}
	db := DB.WithContext(ctx)
	if threshold == nil {
		return db.Where("manager_id = ? AND subject_id = ?", managerID, subjectID).Delete(&SalesBalanceThreshold{}).Error
	}
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "manager_id"}, {Name: "subject_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"threshold"}),
	}).Create(&SalesBalanceThreshold{ManagerID: managerID, SubjectID: subjectID, Threshold: *threshold}).Error
}

// SalesBalance is a read-only wallet projection, not the admin user record.
// In particular, neither the customer's ID nor the reseller's ID is returned.
type SalesBalance struct {
	SubjectID       int    `json:"-"`
	CustomerRef     string `json:"customer_ref" gorm:"-"`
	CustomThreshold *int   `json:"custom_threshold"`
	Username        string `json:"username"`
	DisplayName     string `json:"display_name"`
	AgentName       string `json:"agent_name,omitempty"`
	Role            int    `json:"role"`
	Status          int    `json:"status"`
	Quota           int    `json:"quota"`
}

type SalesBalanceQuery struct {
	Keyword, Kind, Balance, Order string
	Page, PageSize                int
	Threshold                     *int
}

type SalesBalanceCounts struct {
	All       int `json:"all"`
	Exhausted int `json:"exhausted"`
	Low       int `json:"low"`
	Healthy   int `json:"healthy"`
}

type SalesBalancePage struct {
	Page              int                `json:"page"`
	PageSize          int                `json:"page_size"`
	Threshold         int                `json:"threshold"`
	PlatformThreshold int                `json:"platform_threshold"`
	SalesThreshold    *int               `json:"sales_threshold"`
	Total             int                `json:"total"`
	Counts            SalesBalanceCounts `json:"counts"`
	Items             []SalesBalance     `json:"items"`
}

var ErrSalesBalanceFilter = errors.New("客户余额筛选参数无效")
var ErrSalesBalanceScope = errors.New("客户不存在或已不在您的管理范围内，请刷新列表")

func ListSalesBalances(ctx context.Context, managerID int, q SalesBalanceQuery) (*SalesBalancePage, error) {
	if managerID <= 0 || q.Page < 1 || q.PageSize < 1 || q.PageSize > 100 || (q.Threshold != nil && (*q.Threshold < 0 || *q.Threshold > common.MaxQuota)) || len(q.Keyword) > 255 {
		return nil, ErrSalesBalanceFilter
	}
	// Share the log scope: only explicitly assigned agents and their customers,
	// plus direct bindings. EXISTS also deduplicates overlapping assignments.
	base := managedLogSubjectsQuery(managerID).WithContext(ctx).
		Joins("LEFT JOIN sales_balance_thresholds AS sbt ON sbt.manager_id = ? AND sbt.subject_id = users.id", managerID)
	switch q.Kind {
	case "", "all":
	case "direct":
		base = base.Where("users.role = ? AND agent.id IS NULL", common.RoleCommonUser)
	case "agent":
		base = base.Where("users.role = ?", common.RoleAgentUser)
	case "agent_customer":
		base = base.Where("agent.id IS NOT NULL")
	default:
		return nil, ErrSalesBalanceFilter
	}
	const agentName = "COALESCE(NULLIF(agent.display_name, ''), agent.username, '')"
	if term := strings.ToLower(strings.TrimSpace(q.Keyword)); term != "" {
		like := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(term) + "%"
		base = base.Where("LOWER(users.username) LIKE ? ESCAPE '!' OR LOWER(users.display_name) LIKE ? ESCAPE '!' OR LOWER("+agentName+") LIKE ? ESCAPE '!'", like, like, like)
	}
	order := "users.quota ASC, users.id ASC"
	switch q.Order {
	case "", "asc":
	case "desc":
		order = "users.quota DESC, users.id ASC"
	default:
		return nil, ErrSalesBalanceFilter
	}
	// The counts describe the whole search, before the balance tab and paging.
	platform := max(0, min(common.QuotaRemindThreshold, common.MaxQuota))
	page := &SalesBalancePage{Page: q.Page, PageSize: q.PageSize, PlatformThreshold: platform, Threshold: platform, Items: []SalesBalance{}}
	var saved SalesBalanceThreshold
	result := DB.WithContext(ctx).Where("manager_id = ? AND subject_id = 0", managerID).Limit(1).Find(&saved)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected > 0 {
		page.SalesThreshold = &saved.Threshold
		page.Threshold = saved.Threshold
	}
	if q.Threshold != nil {
		page.Threshold = *q.Threshold
	}
	const lowQuota = "users.quota > 0 AND users.quota <= COALESCE(sbt.threshold, ?)"
	var counts struct{ Total, Exhausted, Low int }
	err := base.Session(&gorm.Session{}).Select(`COUNT(*) AS total,
		COUNT(CASE WHEN users.quota <= 0 THEN 1 END) AS exhausted,
		COUNT(CASE WHEN `+lowQuota+` THEN 1 END) AS low`, page.Threshold).Scan(&counts).Error
	if err != nil {
		return nil, err
	}
	page.Counts = SalesBalanceCounts{All: counts.Total, Exhausted: counts.Exhausted, Low: counts.Low, Healthy: counts.Total - counts.Exhausted - counts.Low}
	switch q.Balance {
	case "", "all":
		page.Total = page.Counts.All
	case "exhausted":
		page.Total = page.Counts.Exhausted
		base = base.Where("users.quota <= 0")
	case "low":
		page.Total = page.Counts.Low
		base = base.Where(lowQuota, page.Threshold)
	case "healthy":
		page.Total = page.Counts.Healthy
		base = base.Where("users.quota > COALESCE(sbt.threshold, ?)", page.Threshold)
	default:
		return nil, ErrSalesBalanceFilter
	}
	if page.Total == 0 {
		page.Page = 1
		return page, nil
	}
	page.Page = min(page.Page, 1+(page.Total-1)/q.PageSize)
	err = base.Select("users.id AS subject_id, users.username, users.display_name, users.status, users.role, users.quota, sbt.threshold AS custom_threshold, " + agentName + " AS agent_name").
		Order(order).Limit(q.PageSize).Offset((page.Page - 1) * q.PageSize).Scan(&page.Items).Error
	return page, err
}
