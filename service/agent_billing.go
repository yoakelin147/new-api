package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/tidwall/gjson"
)

type agentCustomerFunding struct {
	info    *relaycommon.RelayInfo
	agentID int
	held    int
}

func (f *agentCustomerFunding) Source() string { return BillingSourceWallet }
func (f *agentCustomerFunding) PreConsume(amount int) error {
	if err := model.ChangeAgentCustomerHold(f.info.UserId, f.agentID, amount); err != nil {
		return err
	}
	f.held += amount
	return nil
}
func (f *agentCustomerFunding) Settle(delta int) error { return f.finish(f.held + delta) }
func (f *agentCustomerFunding) Refund() error {
	return model.ChangeAgentCustomerHold(f.info.UserId, f.agentID, -f.held)
}
func (f *agentCustomerFunding) finish(retail int) error {
	price := f.info.AgentPrice
	if price == nil || price.AgentID != f.agentID {
		return model.ErrAgentAccess
	}
	cost, _, clamp := agentRatedAmounts(*price, retail)
	if f.info.AgentOriginalForCharge != nil && f.info.AgentCostForCharge != nil {
		cost = *f.info.AgentCostForCharge
	}
	noteQuotaClamp(f.info, clamp)
	pending := f.info.TaskRelayInfo != nil
	if err := model.CommitAgentCustomerHold(f.info.UserId, f.agentID, f.held, retail, pending); err != nil {
		return err
	}
	f.info.AgentSettlement = &types.AgentLogBilling{AgentPrice: *price, CustomerQuota: retail, CostQuota: cost, OriginalQuota: f.info.AgentOriginalForCharge, Pending: pending}
	return nil
}

func agentRatedAmounts(price types.AgentPrice, retail int) (cost, original int, clamp *common.QuotaClamp) {
	if retail <= 0 || price.CustomerRatio <= 0 {
		return 0, 0, nil
	}
	base := float64(retail) / price.CustomerRatio
	cost, clamp = common.QuotaRoundChecked(base * price.CostRatio)
	return cost, common.QuotaRound(base), clamp
}

func captureAgentSettlement(c *gin.Context, info *relaycommon.RelayInfo, quota int) int {
	if info.AgentWallet && info.Billing != nil {
		if info.AgentOwnCharge != nil {
			return *info.AgentOwnCharge
		}
		return 0
	}
	if info.AgentPrice == nil {
		return quota
	}
	if info.AgentSettlement == nil {
		return 0
	}
	c.Set(types.AgentLogField, *info.AgentSettlement)
	return info.AgentSettlement.CustomerQuota
}

func CancelUnstoredAgentTask(ctx context.Context, task *model.Task) {
	billing := task.PrivateData.BillingContext.AgentBilling
	var err error
	if billing != nil {
		err = model.ChangeAgentCustomerHold(task.UserId, billing.AgentID, -billing.CustomerQuota)
	} else {
		err = model.AdjustAgentWallet(task.UserId, task.Quota)
	}
	if err != nil {
		logger.LogError(ctx, "failed to release unsaved agent task quota: "+err.Error())
		return
	}
	taskAdjustTokenQuota(ctx, task, -task.Quota)
}

func settleAgentTaskWallet(ctx context.Context, task *model.Task, retail int, reason string, clamps []*common.QuotaClamp) bool {
	if !task.AgentBillingPending {
		return true
	}
	bc := task.PrivateData.BillingContext
	billing := bc.AgentBilling
	precharged := billing.CustomerQuota
	cost, original, clamp := agentRatedAmounts(billing.AgentPrice, retail)
	estimated := true
	if task.Status == model.TaskStatusFailure {
		cost, original, estimated = 0, 0, false
	} else if exact, ok := ctx.Value(agentTaskAmountsKey{}).(agentTaskAmounts); ok {
		cost, original, estimated = exact.cost, exact.original, false
	} else if retail == precharged {
		cost = billing.CostQuota
		if billing.OriginalQuota != nil {
			original = *billing.OriginalQuota
			estimated = billing.OriginalEstimated || (bc.VideoTokenBilling != nil && !bc.VideoTokenBilling.Settled)
		}
	}
	if video := bc.VideoTokenBilling; video != nil && video.Settled {
		video.ActualQuota = retail
	}
	won, err := model.FinalizeAgentTaskWallet(task, retail)
	if errors.Is(err, model.ErrAgentQuotaUnavailable) && retail > precharged {
		retail = precharged
		if video := bc.VideoTokenBilling; video != nil && video.Settled {
			video.ActualQuota = retail
		}
		won, err = model.FinalizeAgentTaskWallet(task, retail)
	}
	if err != nil {
		logger.LogError(ctx, "agent task wallet settlement: "+err.Error())
		return false
	}
	if !won {
		return true
	}
	logger.LogInfo(ctx, fmt.Sprintf("reseller task settled: task=%s customer_quota=%d cost_quota=%d (%s)", task.TaskID, retail, cost, common.MaskSensitiveInfo(reason)))
	delta := retail - precharged
	taskAdjustTokenQuota(ctx, task, delta)
	model.AdjustUserUsedQuota(task.UserId, delta)
	model.UpdateChannelUsedQuota(task.ChannelId, cost)
	other := taskBillingOther(task)
	other["task_id"] = task.TaskID
	if task.Status == model.TaskStatusFailure {
		other["billing_phase"] = "refund"
		other["reason"] = "异步任务失败，已按实扣额度退款"
	} else if bc.VideoTokenBilling != nil && !bc.VideoTokenBilling.Settled {
		other["billing_phase"] = "unresolved"
		other["reason"] = "视频实际用量无法核对，按已预扣额度结算"
	} else {
		other["billing_phase"] = "settlement"
	}
	other["agent_task_settlement"] = true
	other[types.AgentLogField] = types.AgentLogBilling{AgentPrice: billing.AgentPrice, CustomerQuota: retail, CostQuota: cost, OriginalQuota: &original, ReservedOriginal: billing.OriginalQuota, OriginalEstimated: estimated}
	for _, c := range append(clamps, clamp) {
		attachQuotaSaturationToOther(other, c)
	}
	logType := model.LogTypeConsume
	if delta < 0 || task.Status == model.TaskStatusFailure {
		logType = model.LogTypeRefund
	}
	params := model.RecordTaskBillingLogParams{Task: task, UserId: task.UserId, LogType: logType, Content: "", ChannelId: task.ChannelId, ModelName: taskModelName(task), Quota: max(delta, -delta), TokenId: task.PrivateData.TokenId, Group: task.Group, Other: other}
	if video := bc.VideoTokenBilling; video != nil {
		if task.Status == model.TaskStatusSuccess {
			params.CompletionTokens = video.Tokens
		}
		params.TokenNameSnapshot = &video.TokenName
	}
	model.RecordTaskBillingLog(params)
	return true
}

func chargeViolationWallet(info *relaycommon.RelayInfo, quota int) error {
	if info.AgentPrice == nil {
		return PostConsumeQuota(info, quota, 0, true)
	}
	if err := model.CommitAgentCustomerHold(info.UserId, info.AgentPrice.AgentID, 0, quota, false); err != nil {
		return err
	}
	if !info.IsPlayground {
		if err := model.DecreaseTokenQuota(info.TokenId, info.TokenKey, quota); err != nil {
			common.SysError("failed to apply violation token charge: " + err.Error())
		}
	}
	return nil
}

type agentTaskAmountsKey struct{}
type agentTaskAmounts struct{ cost, original int }

func setAgentUnroundedCost(info *relaycommon.RelayInfo, retail int, unrounded decimal.Decimal) {
	price := info.AgentPrice
	if price == nil || price.CustomerRatio <= 0 {
		return
	}
	if retail == 0 {
		unrounded = decimal.Zero
	}
	base := unrounded.Div(decimal.NewFromFloat(price.CustomerRatio))
	cost, clamp := common.QuotaFromDecimalChecked(base.Mul(decimal.NewFromFloat(price.CostRatio)))
	info.AgentCostForCharge = common.GetPointer(max(0, cost))
	original, originalClamp := common.QuotaFromDecimalChecked(base)
	info.AgentOriginalForCharge = common.GetPointer(max(0, original))
	noteQuotaClamp(info, clamp)
	noteQuotaClamp(info, originalClamp)
}

// Poll terminal rows too: a replica can exit after saving status but before clearing the wallet hold.
func retryAgentTaskSettlements(ctx context.Context) {
	var tasks []*model.Task
	if err := model.DB.WithContext(ctx).Where("agent_billing_pending = ? AND status IN ?", true, []model.TaskStatus{model.TaskStatusSuccess, model.TaskStatusFailure}).Order("id").Limit(100).Find(&tasks).Error; err != nil {
		logger.LogError(ctx, "load pending reseller settlements: "+err.Error())
		return
	}
	for _, task := range tasks {
		if task.Status == model.TaskStatusFailure {
			RefundTaskQuota(ctx, task, task.FailReason)
			continue
		}
		if bc := task.PrivateData.BillingContext; bc != nil && bc.VideoTokenBilling != nil {
			settleVideoTokenTask(ctx, task)
		}
		if bc := task.PrivateData.BillingContext; task.AgentBillingPending && bc != nil && bc.VideoTokenBilling == nil && !bc.PerCallBilling && task.Platform != constant.TaskPlatformSuno {
			tokens := int64(bc.AgentResultTokens)
			if tokens == 0 {
				tokens = gjson.GetBytes(task.Data, "usage.total_tokens").Int()
			}
			if tokens > 0 {
				RecalculateTaskQuotaByTokens(ctx, task, int(min(tokens, int64(common.MaxQuota))))
			}
		}
		if task.AgentBillingPending {
			RecalculateTaskQuota(ctx, task, task.Quota, "补结算：使用已预扣额度")
		}
	}
}
