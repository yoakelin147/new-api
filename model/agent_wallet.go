package model

import (
	"errors"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrAgentAccess           = errors.New("代理商或客户不存在、已停用或无权操作")
	ErrAgentQuotaUnavailable = errors.New("可用余额不足或额度超出上限")
	ErrAgentTransferConflict = errors.New("该幂等键已用于其他额度操作")
)

// AgentQuotaTransfer is an allocation or adjustment receipt, not a usage log.
type AgentQuotaTransfer struct {
	Replayed      bool   `json:"-" gorm:"-"`
	Id            int    `json:"id" gorm:"primaryKey"`
	AgentId       int    `json:"agent_id" gorm:"not null;uniqueIndex:ux_agent_transfer,priority:1"`
	RequestKey    string `json:"request_key" gorm:"type:varchar(80);not null;uniqueIndex:ux_agent_transfer,priority:2"`
	CustomerId    int    `json:"customer_id" gorm:"not null"`
	Amount        int    `json:"amount" gorm:"type:int;not null"`
	AgentAfter    int    `json:"agent_quota" gorm:"type:int;not null"`
	CustomerAfter int    `json:"customer_quota" gorm:"type:int;not null"`
	OperatorId    int    `json:"operator_id" gorm:"not null;default:0"`
	CreatedAt     int64  `json:"created_at" gorm:"autoCreateTime;index:idx_agent_transfer_date"`
}

func lockAgent(tx *gorm.DB, agentID int) (*User, error) {
	if common.UsingSQLite {
		// SQLite has no SELECT FOR UPDATE. Acquire the write lock before any read.
		if err := tx.Model(&User{}).Where("id = ?", agentID).UpdateColumn("quota", gorm.Expr("quota")).Error; err != nil {
			return nil, err
		}
	}
	var agent User
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND role = ?", agentID, common.RoleAgentUser).First(&agent).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAgentAccess
	}
	return &agent, err
}

func lockedAgentCustomer(tx *gorm.DB, agentID, customerID int) (*User, error) {
	var customer User
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND agent_id = ? AND role = ?", customerID, agentID, common.RoleCommonUser).First(&customer).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAgentAccess
	}
	return &customer, err
}

func changeAgentQuotaRow(tx *gorm.DB, userID int, availableDelta, heldDelta int64) error {
	if availableDelta == 0 && heldDelta == 0 {
		return nil
	}
	// Bounds also include holds so another credit cannot fill the space needed to refund.
	query := tx.Model(&User{}).Where("id = ? AND quota >= ? AND agent_held_quota >= ?", userID, max(0, -availableDelta), max(0, -heldDelta)).
		Where("quota <= ? - agent_held_quota", int64(common.MaxQuota)-availableDelta-heldDelta).
		UpdateColumns(map[string]any{"quota": gorm.Expr("quota + ?", availableDelta), "agent_held_quota": gorm.Expr("agent_held_quota + ?", heldDelta)})
	if query.Error != nil {
		return query.Error
	}
	if query.RowsAffected != 1 {
		return ErrAgentQuotaUnavailable
	}
	return nil
}

func invalidateAgentBalances(ids ...int) {
	for _, id := range ids {
		if err := invalidateUserCache(id); err != nil {
			common.SysError(fmt.Sprintf("invalidate agent wallet cache (user=%d): %v", id, err))
		}
	}
}

// TransferAgentQuota moves existing balance only. A negative amount reclaims available customer quota.
func TransferAgentQuota(agentID, customerID, amount int, requestKey string) (*AgentQuotaTransfer, error) {
	requestKey = strings.TrimSpace(requestKey)
	if amount == 0 || amount > common.MaxQuota || amount < -common.MaxQuota || len(requestKey) < 8 || len(requestKey) > 80 {
		return nil, errors.New("请输入有效额度和幂等键（8–80 字符）")
	}
	var receipt AgentQuotaTransfer
	err := DB.Transaction(func(tx *gorm.DB) error {
		agent, err := lockAgent(tx, agentID)
		if err != nil {
			return err
		}
		err = tx.Where("agent_id = ? AND request_key = ?", agentID, requestKey).Take(&receipt).Error
		if err == nil {
			if receipt.CustomerId != customerID || receipt.Amount != amount {
				return ErrAgentTransferConflict
			}
			receipt.Replayed = true
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if agent.Status != common.UserStatusEnabled {
			return ErrAgentAccess
		}
		customer, err := lockedAgentCustomer(tx, agentID, customerID)
		if err != nil {
			return err
		}
		if amount > 0 && customer.Status != common.UserStatusEnabled {
			return ErrAgentAccess
		}
		if err = changeAgentQuotaRow(tx, agentID, -int64(amount), 0); err != nil {
			return err
		}
		if err = changeAgentQuotaRow(tx, customerID, int64(amount), 0); err != nil {
			return err
		}
		receipt = AgentQuotaTransfer{AgentId: agentID, RequestKey: requestKey, CustomerId: customerID, OperatorId: agentID, Amount: amount, AgentAfter: agent.Quota - amount, CustomerAfter: customer.Quota + amount}
		return tx.Create(&receipt).Error
	})
	if err != nil {
		return nil, err
	}
	invalidateAgentBalances(agentID, customerID)
	return &receipt, nil
}

func ChangeAgentCustomerHold(customerID, agentID, amount int) error {
	if amount == 0 {
		return nil
	}
	if amount > common.MaxQuota || amount < -common.MaxQuota {
		return ErrAgentQuotaUnavailable
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		agent, err := lockAgent(tx, agentID)
		if err != nil {
			return err
		}
		customer, err := lockedAgentCustomer(tx, agentID, customerID)
		if err != nil {
			return err
		}
		if amount > 0 && (agent.Status != common.UserStatusEnabled || customer.Status != common.UserStatusEnabled) {
			return ErrAgentAccess
		}
		return changeAgentQuotaRow(tx, customerID, -int64(amount), int64(amount))
	})
	if err == nil {
		invalidateAgentBalances(customerID)
	}
	return err
}

// CommitAgentCustomerHold adjusts only the customer's wallet. Contract charges are report-only.
func CommitAgentCustomerHold(customerID, agentID, held, retail int, keepHold bool) error {
	if held < 0 || held > common.MaxQuota || retail < 0 || retail > common.MaxQuota {
		return ErrAgentQuotaUnavailable
	}
	if held == 0 && retail == 0 {
		return nil
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockAgent(tx, agentID); err != nil {
			return err
		}
		if _, err := lockedAgentCustomer(tx, agentID, customerID); err != nil {
			return err
		}
		if keepHold {
			return changeAgentQuotaRow(tx, customerID, int64(held)-int64(retail), int64(retail)-int64(held))
		}
		return changeAgentQuotaRow(tx, customerID, int64(held)-int64(retail), -int64(held))
	})
	if err == nil {
		invalidateAgentBalances(customerID)
	}
	return err
}

// AdjustAgentWallet moves an agent’s own available quota for streaming or legacy paths.
func AdjustAgentWallet(agentID, delta int) error {
	if delta > common.MaxQuota || delta < -common.MaxQuota {
		return ErrAgentQuotaUnavailable
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockAgent(tx, agentID); err != nil {
			return err
		}
		return changeAgentQuotaRow(tx, agentID, int64(delta), 0)
	})
	if err == nil {
		invalidateAgentBalances(agentID)
	}
	return err
}

// FinalizeAgentTaskWallet uses the stored task ID as its once-only settlement key.
// Clearing the pending flag and settling the customer hold commit together.
func FinalizeAgentTaskWallet(task *Task, retail int) (bool, error) {
	if task == nil || task.ID <= 0 || task.PrivateData.BillingContext == nil || task.PrivateData.BillingContext.AgentBilling == nil {
		return false, ErrAgentAccess
	}
	billing := task.PrivateData.BillingContext.AgentBilling
	if retail < 0 || retail > common.MaxQuota {
		return false, ErrAgentQuotaUnavailable
	}
	won := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockAgent(tx, billing.AgentID); err != nil {
			return err
		}
		if _, err := lockedAgentCustomer(tx, billing.AgentID, task.UserId); err != nil {
			return err
		}
		statuses := []TaskStatus{TaskStatusSuccess}
		if retail == 0 {
			statuses = append(statuses, TaskStatusFailure)
		}
		result := tx.Model(&Task{}).Where("id = ? AND user_id = ? AND status IN ? AND agent_billing_pending = ? AND quota = ?", task.ID, task.UserId, statuses, true, billing.CustomerQuota).
			UpdateColumns(map[string]any{"agent_billing_pending": false, "quota": retail, "private_data": task.PrivateData})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		held := int64(billing.CustomerQuota)
		if err := changeAgentQuotaRow(tx, task.UserId, held-int64(retail), -held); err != nil {
			return err
		}
		won = true
		return nil
	})
	if err != nil {
		return false, err
	}
	if won {
		invalidateAgentBalances(task.UserId)
		task.Quota = retail
	}
	task.AgentBillingPending = false
	return won, nil
}

func guardAgentDeletion(tx *gorm.DB, id int) error {
	var user User
	if err := tx.Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).Select("role", "agent_id").Take(&user, id).Error; err != nil {
		return err
	}
	if user.AgentId > 0 || user.Role == common.RoleAgentUser {
		return errors.New("代理商及其客户请停用，不能删除有独立账本的账号")
	}
	return nil
}

func UpdateAgentWallet(agentID, operatorID, amount int, mode string) error {
	if amount < 0 || amount > common.MaxQuota || (mode != "add" && mode != "subtract" && mode != "override") {
		return ErrAgentQuotaUnavailable
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		user, err := lockAgent(tx, agentID)
		if err != nil {
			return err
		}
		delta := amount
		if mode == "subtract" {
			delta = -amount
		}
		if mode == "override" {
			delta = amount - user.Quota
		}
		if delta == 0 {
			return nil
		}
		if err := changeAgentQuotaRow(tx, agentID, int64(delta), 0); err != nil {
			return err
		}
		// Amount is defined as the movement out of the agent wallet, including for platform adjustments.
		return tx.Create(&AgentQuotaTransfer{AgentId: agentID, OperatorId: operatorID, RequestKey: "platform-" + common.GetUUID(), Amount: -delta, AgentAfter: user.Quota + delta}).Error
	})
	if err == nil {
		invalidateAgentBalances(agentID)
	}
	return err
}

func ChangeAgentOwnHold(agentID, amount int) error {
	if amount > common.MaxQuota || amount < -common.MaxQuota {
		return ErrAgentQuotaUnavailable
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		agent, err := lockAgent(tx, agentID)
		if err != nil {
			return err
		}
		if amount > 0 && agent.Status != common.UserStatusEnabled {
			return ErrAgentAccess
		}
		return changeAgentQuotaRow(tx, agentID, -int64(amount), int64(amount))
	})
	if err == nil {
		invalidateAgentBalances(agentID)
	}
	return err
}

func SettleAgentOwnHold(agentID, held, actual int) error {
	if held < 0 || held > common.MaxQuota || actual < 0 || actual > common.MaxQuota {
		return ErrAgentQuotaUnavailable
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockAgent(tx, agentID); err != nil {
			return err
		}
		return changeAgentQuotaRow(tx, agentID, int64(held)-int64(actual), -int64(held))
	})
	if err == nil {
		invalidateAgentBalances(agentID)
	}
	return err
}
