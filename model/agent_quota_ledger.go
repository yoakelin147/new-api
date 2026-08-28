package model

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

const (
	AgentQuotaAllocate = "allocate"
	AgentQuotaReclaim  = "reclaim"
	AgentQuotaOverride = "override"
)

var ErrAgentQuotaIdempotencyConflict = errors.New("幂等键已被其他操作使用")

type AgentQuotaLedger struct {
	Id               int     `json:"id" gorm:"primaryKey"`
	AgentId          int     `json:"agent_id" gorm:"not null;index"`
	CustomerUserId   int     `json:"customer_user_id" gorm:"not null;index"`
	Operation        string  `json:"operation" gorm:"type:varchar(16);not null;index"`
	Amount           int     `json:"amount" gorm:"type:int;not null"`
	AgentBefore      int     `json:"agent_before" gorm:"type:int;not null"`
	AgentAfter       int     `json:"agent_after" gorm:"type:int;not null"`
	CustomerBefore   int     `json:"customer_before" gorm:"type:int;not null"`
	CustomerAfter    int     `json:"customer_after" gorm:"type:int;not null"`
	OperatorId       int     `json:"operator_id" gorm:"not null;index"`
	RequestKey       *string `json:"request_key,omitempty" gorm:"type:varchar(128);uniqueIndex"`
	CreatedAt        int64   `json:"created_at" gorm:"autoCreateTime;index"`
	CustomerUsername string  `json:"customer_username" gorm:"column:customer_username;->;-:migration"`
}

type AgentQuotaLedgerFilter struct {
	Keyword   string
	Operation string
}

type AgentQuotaTransferResult struct {
	Ledger        AgentQuotaLedger `json:"ledger"`
	AgentQuota    int              `json:"agent_quota"`
	CustomerQuota int              `json:"customer_quota"`
	Created       bool             `json:"-"`
}

func validateAgentQuotaAmount(amount int) error {
	if amount <= 0 || amount > common.MaxQuota {
		return errors.New("额度必须是 1 到 2147483647 之间的整数")
	}
	return nil
}

func TransferAgentQuota(agentID, customerID, operatorID, amount int, operation, requestKey string) (*AgentQuotaTransferResult, error) {
	if operation != AgentQuotaAllocate && operation != AgentQuotaReclaim && operation != AgentQuotaOverride {
		return nil, errors.New("不支持的额度操作")
	}
	if operation == AgentQuotaOverride {
		if amount < 0 || amount > common.MaxQuota {
			return nil, errors.New("覆盖额度必须是 0 到 2147483647 之间的整数")
		}
	} else if err := validateAgentQuotaAmount(amount); err != nil {
		return nil, err
	}
	requestKey = strings.TrimSpace(requestKey)
	userQuotaBatchOperationLock.Lock()
	defer userQuotaBatchOperationLock.Unlock()
	pendingQuotaDeltas := make(map[int]int, 2)
	if common.BatchUpdateEnabled {
		batchUpdateLocks[BatchUpdateTypeUserQuota].Lock()
		for _, userID := range []int{agentID, customerID} {
			if delta := batchUpdateStores[BatchUpdateTypeUserQuota][userID]; delta != 0 {
				pendingQuotaDeltas[userID] = delta
			}
		}
		batchUpdateLocks[BatchUpdateTypeUserQuota].Unlock()
	}
	var result AgentQuotaTransferResult
	err := DB.Transaction(func(tx *gorm.DB) error {
		for userID, delta := range pendingQuotaDeltas {
			pendingUpdate := tx.Model(&User{}).Where("id = ?", userID).Update("quota", gorm.Expr("quota + ?", delta))
			if pendingUpdate.Error != nil {
				return pendingUpdate.Error
			}
			if pendingUpdate.RowsAffected != 1 {
				return errors.New("用户余额同步失败，请重试")
			}
		}
		if requestKey != "" {
			var existing AgentQuotaLedger
			if err := tx.Where("request_key = ?", requestKey).First(&existing).Error; err == nil {
				if existing.AgentId != agentID || existing.CustomerUserId != customerID || existing.OperatorId != operatorID || existing.Operation != operation || existing.Amount != amount {
					return ErrAgentQuotaIdempotencyConflict
				}
				result.Ledger = existing
				result.AgentQuota = existing.AgentAfter
				result.CustomerQuota = existing.CustomerAfter
				result.Created = false
				return nil
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		var agent User
		if err := tx.Where("id = ? AND role = ? AND deleted_at IS NULL", agentID, common.RoleAgentUser).First(&agent).Error; err != nil {
			return ErrAgentNotFound
		}
		var customer User
		if err := tx.Where("id = ? AND agent_id = ? AND role = ? AND deleted_at IS NULL", customerID, agentID, common.RoleCommonUser).First(&customer).Error; err != nil {
			return ErrAgentCustomerDenied
		}
		agentDelta, customerDelta := 0, 0
		switch operation {
		case AgentQuotaAllocate:
			customerDelta = amount
			agentDelta = -amount
		case AgentQuotaReclaim:
			customerDelta = -amount
			agentDelta = amount
		case AgentQuotaOverride:
			customerDelta = amount - customer.Quota
			agentDelta = -customerDelta
		}
		if agentDelta < 0 && agent.Quota < -agentDelta {
			return errors.New("代理商余额不足")
		}
		if customerDelta < 0 && customer.Quota < -customerDelta {
			return errors.New("客户余额不足，无法回收")
		}
		agentAfter := int64(agent.Quota) + int64(agentDelta)
		customerAfter := int64(customer.Quota) + int64(customerDelta)
		if agentAfter < 0 || agentAfter > int64(common.MaxQuota) || customerAfter < 0 || customerAfter > int64(common.MaxQuota) {
			return errors.New("额度超出系统上限")
		}
		if agentDelta != 0 {
			agentUpdate := tx.Model(&User{}).Where("id = ? AND role = ? AND quota = ?", agentID, common.RoleAgentUser, agent.Quota).Update("quota", gorm.Expr("quota + ?", agentDelta))
			if agentUpdate.Error != nil {
				return agentUpdate.Error
			}
			if agentUpdate.RowsAffected != 1 {
				return errors.New("代理商余额已变化，请重试")
			}
		}
		if customerDelta != 0 || operation == AgentQuotaOverride {
			customerUpdate := tx.Model(&User{}).Where("id = ? AND agent_id = ? AND role = ? AND quota = ?", customerID, agentID, common.RoleCommonUser, customer.Quota).Update("quota", gorm.Expr("quota + ?", customerDelta))
			if customerUpdate.Error != nil {
				return customerUpdate.Error
			}
			if customerUpdate.RowsAffected != 1 {
				if operation != AgentQuotaOverride || customerDelta != 0 {
					return errors.New("客户余额已变化，请重试")
				}
				var currentQuota int
				if err := tx.Model(&User{}).Where("id = ? AND agent_id = ? AND role = ?", customerID, agentID, common.RoleCommonUser).Pluck("quota", &currentQuota).Error; err != nil {
					return err
				}
				if currentQuota != customer.Quota {
					return errors.New("客户余额已变化，请重试")
				}
			}
		}
		key := (*string)(nil)
		if requestKey != "" {
			key = &requestKey
		}
		ledger := AgentQuotaLedger{
			AgentId: agentID, CustomerUserId: customerID, Operation: operation, Amount: amount,
			AgentBefore: agent.Quota, AgentAfter: int(agentAfter),
			CustomerBefore: customer.Quota, CustomerAfter: int(customerAfter),
			OperatorId: operatorID, RequestKey: key, CreatedAt: time.Now().Unix(),
		}
		if err := tx.Create(&ledger).Error; err != nil {
			return err
		}
		result.Ledger = ledger
		result.AgentQuota = ledger.AgentAfter
		result.CustomerQuota = ledger.CustomerAfter
		result.Created = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(pendingQuotaDeltas) > 0 {
		batchUpdateLocks[BatchUpdateTypeUserQuota].Lock()
		for userID, delta := range pendingQuotaDeltas {
			remaining := batchUpdateStores[BatchUpdateTypeUserQuota][userID] - delta
			if remaining == 0 {
				delete(batchUpdateStores[BatchUpdateTypeUserQuota], userID)
			} else {
				batchUpdateStores[BatchUpdateTypeUserQuota][userID] = remaining
			}
		}
		batchUpdateLocks[BatchUpdateTypeUserQuota].Unlock()
	}
	_ = InvalidateUserCache(agentID)
	_ = InvalidateUserCache(customerID)
	return &result, nil
}

func ListAgentQuotaLedgers(agentID int, customerID *int, filter AgentQuotaLedgerFilter, startIdx, pageSize int) ([]AgentQuotaLedger, int64, error) {
	query := DB.Table("agent_quota_ledgers").
		Joins("LEFT JOIN users ON users.id = agent_quota_ledgers.customer_user_id").
		Where("agent_quota_ledgers.agent_id = ?", agentID)
	if customerID != nil {
		query = query.Where("agent_quota_ledgers.customer_user_id = ?", *customerID)
	}
	if keyword := escapeLikePattern(filter.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("users.username LIKE ? ESCAPE '\\' OR users.display_name LIKE ? ESCAPE '\\'", like, like)
	}
	if operation := strings.TrimSpace(filter.Operation); operation != "" {
		if operation != AgentQuotaAllocate && operation != AgentQuotaReclaim && operation != AgentQuotaOverride {
			return nil, 0, errors.New("不支持的额度操作筛选")
		}
		query = query.Where("agent_quota_ledgers.operation = ?", operation)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []AgentQuotaLedger
	err := query.Select("agent_quota_ledgers.*, COALESCE(users.username, '') AS customer_username").
		Order("agent_quota_ledgers.id DESC").Limit(pageSize).Offset(startIdx).Scan(&rows).Error
	return rows, total, err
}

func escapeLikePattern(value string) string {
	replacer := strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_")
	return replacer.Replace(strings.TrimSpace(value))
}

func RechargeAgentQuota(agentID, amount int) (int, error) {
	if err := validateAgentQuotaAmount(amount); err != nil {
		return 0, err
	}
	result := DB.Model(&User{}).
		Where("id = ? AND role = ? AND deleted_at IS NULL AND quota <= ?", agentID, common.RoleAgentUser, common.MaxQuota-amount).
		Update("quota", gorm.Expr("quota + ?", amount))
	if result.Error != nil {
		return 0, result.Error
	}
	if result.RowsAffected != 1 {
		return 0, errors.New("代理商不存在或充值后额度超出系统上限")
	}
	var quota int
	if err := DB.Model(&User{}).Where("id = ?", agentID).Pluck("quota", &quota).Error; err != nil {
		return 0, err
	}
	_ = InvalidateUserCache(agentID)
	return quota, nil
}

func (l AgentQuotaLedger) Validate() error {
	amountInvalid := l.Amount < 0 || l.Amount > common.MaxQuota
	if l.Operation != AgentQuotaOverride && l.Amount == 0 {
		amountInvalid = true
	}
	if amountInvalid || l.AgentId <= 0 || l.CustomerUserId <= 0 {
		return fmt.Errorf("额度流水数据无效")
	}
	if l.Operation != AgentQuotaAllocate && l.Operation != AgentQuotaReclaim && l.Operation != AgentQuotaOverride {
		return fmt.Errorf("额度操作无效")
	}
	if l.AgentBefore < 0 || l.AgentBefore > common.MaxQuota || l.CustomerBefore < 0 || l.CustomerBefore > common.MaxQuota {
		return fmt.Errorf("额度流水快照无效")
	}
	return nil
}
