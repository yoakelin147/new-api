package model

import (
	"context"
	"errors"
)

type AgentCreditQuery struct {
	AgentID    int
	Kind       string
	Start, End int64
}

type AgentCreditSummary struct {
	Total    int64 `json:"-"`
	Inflow   int64 `json:"inflow"`
	Outflow  int64 `json:"outflow"`
	NetQuota int64 `json:"net_quota"`
}

type AgentCreditRow struct {
	AgentQuotaTransfer
	AgentName    string `json:"agent_name"`
	CustomerName string `json:"customer_name"`
	OperatorName string `json:"operator_name"`
}

func ListAgentCredits(ctx context.Context, query AgentCreditQuery, offset, limit int) ([]AgentCreditRow, AgentCreditSummary, error) {
	var summary AgentCreditSummary
	if query.Start > 0 && query.End > 0 && query.Start > query.End {
		return nil, summary, errors.New("台账开始时间不能晚于结束时间")
	}
	db := DB.WithContext(ctx).Model(&AgentQuotaTransfer{}).Table("agent_quota_transfers AS r")
	if query.AgentID > 0 {
		db = db.Where("r.agent_id = ?", query.AgentID)
	}
	switch query.Kind {
	case "":
	case "platform":
		db = db.Where("r.customer_id = 0")
	case "allocate":
		db = db.Where("r.customer_id > 0 AND r.amount > 0")
	case "reclaim":
		db = db.Where("r.customer_id > 0 AND r.amount < 0")
	default:
		return nil, summary, errors.New("台账业务类型无效")
	}
	if query.Start > 0 {
		db = db.Where("r.created_at >= ?", query.Start)
	}
	if query.End > 0 {
		db = db.Where("r.created_at <= ?", query.End)
	}
	if err := db.Select(`COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN r.amount < 0 THEN -r.amount ELSE 0 END), 0) AS inflow,
		COALESCE(SUM(CASE WHEN r.amount > 0 THEN r.amount ELSE 0 END), 0) AS outflow`).Scan(&summary).Error; err != nil {
		return nil, summary, err
	}
	summary.NetQuota = summary.Inflow - summary.Outflow
	rows := make([]AgentCreditRow, 0)
	err := db.Select(`r.*, COALESCE(NULLIF(agent.display_name, ''), agent.username, '') AS agent_name,
		COALESCE(NULLIF(customer.display_name, ''), customer.username, '') AS customer_name,
		COALESCE(actor.username, '') AS operator_name`).
		Joins("LEFT JOIN users AS agent ON agent.id = r.agent_id").
		Joins("LEFT JOIN users AS customer ON customer.id = r.customer_id AND customer.agent_id = r.agent_id").
		Joins("LEFT JOIN users AS actor ON actor.id = COALESCE(NULLIF(r.operator_id, 0), r.agent_id)").
		Order("r.id DESC").Offset(offset).Limit(limit).Scan(&rows).Error
	return rows, summary, err
}
