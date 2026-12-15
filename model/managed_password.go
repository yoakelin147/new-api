package model

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ManagedPassword struct {
	Password  string `json:"password"`
	Confirmed bool   `json:"confirmed"`
}

func (input ManagedPassword) hash() (string, error) {
	if !input.Confirmed {
		return "", errors.New("请确认重置密码")
	}
	if n := utf8.RuneCountInString(input.Password); n < 8 || n > 20 || len(input.Password) > 72 || strings.TrimSpace(input.Password) == "" {
		return "", errors.New("密码须为 8–20 个字符且不超过 72 字节，不能全为空格")
	}
	return common.Password2Hash(input.Password)
}

type AgentAccountEdit struct {
	ManagedPassword
	DisplayName *string `json:"display_name"`
	Remark      *string `json:"agent_remark"`
}

// EditAgentCustomerAccount never writes login names, administrative notes or billing fields.
func EditAgentCustomerAccount(agentID, customerID int, input AgentAccountEdit) error {
	updates := make(map[string]any)
	if input.DisplayName != nil {
		name := strings.TrimSpace(*input.DisplayName)
		if name == "" || utf8.RuneCountInString(name) > 20 {
			return errors.New("显示名称须为 1–20 个字符")
		}
		updates["display_name"] = name
	}
	if input.Remark != nil {
		if utf8.RuneCountInString(*input.Remark) > 255 {
			return errors.New("备注不能超过 255 个字符")
		}
		updates["agent_customer_remark"] = *input.Remark
	}
	if input.Password != "" {
		hash, err := input.hash()
		if err != nil {
			return err
		}
		updates["password"] = hash
	}
	if len(updates) == 0 {
		return errors.New("没有可保存的修改")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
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
		return tx.Model(customer).Updates(updates).Error
	})
}

// ResetManagedUserPassword rechecks both roles under lock before changing just the hash.
func ResetManagedUserPassword(operatorID, targetID int, input ManagedPassword) error {
	if operatorID <= 0 || targetID <= 0 || operatorID == targetID {
		return errors.New("不能重置该账号的密码")
	}
	hash, err := input.hash()
	if err != nil {
		return err
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var operator, target User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "role", "status").First(&operator, operatorID).Error; err != nil {
			return err
		}
		if operator.Status != common.UserStatusEnabled || (operator.Role != common.RoleAdminUser && operator.Role != common.RoleRootUser) {
			return errors.New("无权重置用户密码")
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "role").First(&target, targetID).Error; err != nil {
			return err
		}
		if target.Role >= operator.Role {
			return errors.New("不能重置同级或更高权限用户的密码")
		}
		return tx.Model(&target).Update("password", hash).Error
	})
}
