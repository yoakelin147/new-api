package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/tidwall/gjson"
)

func videoTokenLogFields(snapshot *types.VideoTokenBilling, phase string) map[string]any {
	reference := "no_video"
	if snapshot.HasVideo {
		reference = "has_video"
	}
	fields := map[string]any{"billing_mode": billing_setting.BillingModeVideoToken, "billing_phase": phase, "matched_tier": snapshot.Resolution + " / " + reference,
		"video_token_billing": map[string]any{"resolution": snapshot.Resolution, "has_video": snapshot.HasVideo,
			"unit_price": snapshot.UnitPrice, "estimated_tokens": snapshot.EstimatedTokens, "tokens": snapshot.Tokens,
			"tokens_source": snapshot.TokensSource, "estimated_width": snapshot.EstimatedWidth, "estimated_height": snapshot.EstimatedHeight,
			"width": snapshot.ActualWidth, "height": snapshot.ActualHeight, "output_seconds": snapshot.ActualSeconds,
			"input_seconds": snapshot.InputSeconds, "fps": snapshot.FPS, "estimated_seconds": snapshot.OutputSeconds,
			"settled": snapshot.Settled, "precharged_quota": snapshot.PrechargedQuota, "actual_quota": snapshot.ActualQuota}}
	if snapshot.ExpressionSnapshot != nil {
		InjectTieredBillingInfo(fields, &relaycommon.RelayInfo{TieredBillingSnapshot: snapshot.ExpressionSnapshot}, &billingexpr.TieredResult{MatchedTier: snapshot.MatchedTier})
		if _, resolved := billingexpr.ExtractTierUnitPrices(snapshot.ExpressionSnapshot.ExprString, snapshot.MatchedTier); resolved {
			fields["output_unit_price"] = snapshot.UnitPrice
		}
	}
	return fields
}

func settleVideoTokenTask(ctx context.Context, task *model.Task) {
	ctx = taskLogContext(ctx, task)
	bc := task.PrivateData.BillingContext
	snapshot := bc.VideoTokenBilling
	if snapshot.ExpressionSnapshot != nil {
		bc.GroupRatio = snapshot.ExpressionSnapshot.GroupRatio
	}
	if snapshot.Settled {
		return
	}
	paths := []string{"usage.completion_tokens", "usage.total_tokens"}
	mapping := snapshot.Pricing
	if snapshot.ExpressionSnapshot != nil {
		config, err := billingexpr.ParseVideoConfig(snapshot.ExpressionSnapshot.ExprString)
		if err != nil {
			recordVideoTokenUnresolved(ctx, task, err.Error())
			return
		}
		if config != nil {
			mapping.UsageField = config.UsageField
			mapping.ResponseResolutionField = config.ResponseResolutionField
		}
	}
	if field := mapping.UsageField; field != "" && field != "auto" {
		if field == "completion_tokens" || field == "total_tokens" {
			field = "usage." + field
		}
		paths = []string{field}
	}
	found := false
	var tokenClamp *common.QuotaClamp
	for _, path := range paths {
		value := gjson.GetBytes(task.Data, path)
		var tokens dto.IntValue
		if (value.Type == gjson.Number || value.Type == gjson.String) && common.Unmarshal([]byte(value.Raw), &tokens) == nil && tokens >= 0 {
			found = true
			snapshot.Tokens, tokenClamp = common.QuotaFromFloatChecked(float64(tokens))
			snapshot.TokensSource = path
			if tokens > 0 {
				break
			}
		}
	}
	if !found {
		recordVideoTokenUnresolved(ctx, task, "视频用量缺失或无效，保留预扣，待人工核对")
		return
	}
	resolution := gjson.GetBytes(task.Data, "resolution").String()
	if nested := gjson.GetBytes(task.Data, "content.resolution").String(); nested != "" {
		resolution = nested
	}
	if field := mapping.ResponseResolutionField; field != "" {
		resolution = gjson.GetBytes(task.Data, field).String()
	}
	if resolution != "" {
		snapshot.Resolution = strings.ToLower(resolution)
	}
	snapshot.ActualWidth = int(gjson.GetBytes(task.Data, "width").Int())
	snapshot.ActualHeight = int(gjson.GetBytes(task.Data, "height").Int())
	snapshot.ActualSeconds = gjson.GetBytes(task.Data, "duration").Float()
	snapshot.InputSeconds = gjson.GetBytes(task.Data, "input_video_duration").Float()
	snapshot.FPS = gjson.GetBytes(task.Data, "framespersecond").Float()
	var actualQuota int
	var beforeGroup float64
	var clamp *common.QuotaClamp
	if snapshot.ExpressionSnapshot != nil {
		if snapshot.ExpressionRequest == nil {
			recordVideoTokenUnresolved(ctx, task, "表达式请求快照缺失，保留预扣")
			return
		}
		input := *snapshot.ExpressionRequest
		input.Video = &billingexpr.VideoInput{Resolution: snapshot.Resolution, HasReference: snapshot.HasVideo}
		result, err := billingexpr.ComputeTieredQuotaWithRequest(snapshot.ExpressionSnapshot, billingexpr.TokenParams{C: float64(snapshot.Tokens)}, input)
		if err != nil || result.ActualQuotaBeforeGroup < 0 || math.IsNaN(result.ActualQuotaBeforeGroup) || math.IsInf(result.ActualQuotaBeforeGroup, 0) {
			recordVideoTokenUnresolved(ctx, task, "视频表达式结算失败或分辨率未定价，保留预扣")
			return
		}
		actualQuota, clamp = result.ActualQuotaAfterGroup, result.Clamp
		beforeGroup = result.ActualQuotaBeforeGroup
		snapshot.MatchedTier = result.MatchedTier
		if prices, resolved := billingexpr.ExtractTierUnitPrices(snapshot.ExpressionSnapshot.ExprString, result.MatchedTier); resolved {
			snapshot.UnitPrice = prices.Output
			if snapshot.Tokens > 0 {
				snapshot.UnitPrice = result.ActualQuotaBeforeGroup / snapshot.ExpressionSnapshot.QuotaPerUnit * 1_000_000 / float64(snapshot.Tokens)
			}
		}
	} else {
		price, err := billing_setting.VideoTokenUnitPrice(snapshot.Pricing, snapshot.Resolution, snapshot.HasVideo)
		if err != nil {
			recordVideoTokenUnresolved(ctx, task, err.Error()+"，保留预扣，待人工核对")
			return
		}
		snapshot.UnitPrice = price
		beforeGroup = float64(snapshot.Tokens) / 1_000_000 * price * common.QuotaPerUnit
		actualQuota, clamp = common.QuotaRoundChecked(beforeGroup * bc.GroupRatio)
	}
	snapshot.ActualQuota = actualQuota
	snapshot.Settled = true
	bc.ModelRatio = snapshot.UnitPrice / 2
	dimensions := snapshot.Resolution
	if snapshot.ActualWidth > 0 && snapshot.ActualHeight > 0 {
		dimensions = fmt.Sprintf("%dx%d", snapshot.ActualWidth, snapshot.ActualHeight)
	}
	reason := fmt.Sprintf("视频Token重算：tokens=%d，分辨率=%s，视频时长=%g秒，fps=%g，单价=%g美元/百万Token，分组倍率=%g", snapshot.Tokens, dimensions, snapshot.ActualSeconds, snapshot.FPS, snapshot.UnitPrice, bc.GroupRatio)
	if snapshot.InputSeconds > 0 {
		reason += fmt.Sprintf("，参考视频时长=%g秒", snapshot.InputSeconds)
	}
	var costClamp, originalClamp *common.QuotaClamp
	if bc.AgentBilling != nil {
		var cost, original int
		cost, costClamp = common.QuotaRoundChecked(beforeGroup * bc.AgentBilling.CostRatio)
		original, originalClamp = common.QuotaRoundChecked(beforeGroup)
		ctx = context.WithValue(ctx, agentTaskAmountsKey{}, agentTaskAmounts{cost: cost, original: original})
	}
	if !RecalculateTaskQuota(ctx, task, actualQuota, reason, tokenClamp, clamp, costClamp, originalClamp) {
		snapshot.Settled = false
		return
	}
	// The managed-wallet transaction already persists the result. A stale worker must not overwrite it.
	if bc.AgentBilling != nil {
		return
	}
	if err := task.UpdateBillingResult(); err != nil {
		logger.LogError(ctx, "保存视频结算结果失败: "+err.Error())
	}
}

func recordVideoTokenUnresolved(ctx context.Context, task *model.Task, reason string) {
	ctx = taskLogContext(ctx, task)
	logger.LogWarn(ctx, fmt.Sprintf("视频任务 %s: %s", task.TaskID, reason))
	bc := task.PrivateData.BillingContext
	if bc.AgentBilling != nil {
		return
	} // The wallet finalizer publishes the single reconciliation record.
	other := videoTokenLogFields(bc.VideoTokenBilling, "unresolved")
	other["task_id"] = task.TaskID
	other["group_ratio"] = bc.GroupRatio
	other = model.AttachNginxRequestAudit(other, task.PrivateData.NginxRequestId)
	model.RecordTaskBillingLog(model.RecordTaskBillingLogParams{Task: task, UserId: task.UserId, LogType: model.LogTypeConsume,
		Content: reason, ChannelId: task.ChannelId, ModelName: taskModelName(task), TokenId: task.PrivateData.TokenId,
		TokenNameSnapshot: &bc.VideoTokenBilling.TokenName, Group: task.Group, Other: other})
}
