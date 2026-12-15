package types

// AgentPrice captures the winning group's pricing for a managed customer request.
type AgentPrice struct {
	AgentID       int     `json:"agent_id"`
	CostRatio     float64 `json:"cost_ratio"`
	CustomerRatio float64 `json:"customer_ratio"`
}

const AgentLogField = "agent_billing"

type AgentLogBilling struct {
	AgentPrice
	CustomerQuota     int  `json:"customer_quota"`
	CostQuota         int  `json:"cost_quota"`
	OriginalQuota     *int `json:"original_quota,omitempty"`
	OriginalEstimated bool `json:"original_estimated,omitempty"`
	ReservedOriginal  *int `json:"reserved_original_quota,omitempty"`
	Pending           bool `json:"pending,omitempty"`
}
