package helper

import (
	"fmt"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"math"
)

func taskExpressionPrice(c *gin.Context, info *relaycommon.RelayInfo, group types.GroupRatioInfo) (types.PriceData, error) {
	expression, ok := billing_setting.GetBillingExpr(info.OriginModelName)
	if !ok || expression == "" {
		return types.PriceData{}, fmt.Errorf("async model billing expression is missing")
	}
	config, err := billingexpr.ParseVideoConfig(expression)
	if err != nil {
		return types.PriceData{}, err
	}
	mapping := types.VideoTokenPricingConfig{}
	if config != nil {
		mapping = types.VideoTokenPricingConfig{UsageField: config.UsageField, ReservedTokens: config.ReservedTokens, DefaultResolution: config.DefaultResolution,
			RequestResolutionField: config.RequestResolutionField, ResponseResolutionField: config.ResponseResolutionField, ReferenceVideoField: config.ReferenceVideoField}
	}
	video, tokenClamp, err := relaycommon.EstimateVideoTokens(c, mapping)
	if err != nil {
		return types.PriceData{}, err
	}
	input, err := ResolveIncomingBillingExprRequestInput(c, info)
	if err != nil {
		return types.PriceData{}, err
	}
	if len(input.Body) == 0 {
		req, _ := relaycommon.GetTaskRequest(c)
		input.Body, err = common.Marshal(req)
		if err != nil {
			return types.PriceData{}, err
		}
	}
	input.Video = &billingexpr.VideoInput{Resolution: video.Resolution, HasReference: video.HasVideo}
	input, err = billingexpr.FreezeTaskRequestInput(expression, input)
	if err != nil {
		return types.PriceData{}, err
	}
	cost, trace, err := billingexpr.RunExprWithRequest(expression, billingexpr.TokenParams{C: float64(video.EstimatedTokens)}, input)
	if err != nil {
		return types.PriceData{}, err
	}
	if cost < 0 || math.IsNaN(cost) || math.IsInf(cost, 0) || group.GroupRatio < 0 || math.IsNaN(group.GroupRatio) || math.IsInf(group.GroupRatio, 0) {
		return types.PriceData{}, fmt.Errorf("async video expression returned an invalid price or unmatched resolution")
	}
	quota, clamp := common.QuotaRoundChecked(cost / 1_000_000 * common.QuotaPerUnit * group.GroupRatio)
	beforeGroup := cost / 1_000_000 * common.QuotaPerUnit
	if math.IsNaN(beforeGroup) || math.IsInf(beforeGroup, 0) {
		return types.PriceData{}, fmt.Errorf("async video expression exceeds the quota calculation range")
	}
	info.QuotaClamp = tokenClamp
	if info.QuotaClamp == nil {
		info.QuotaClamp = clamp
	}
	snapshot := &billingexpr.BillingSnapshot{BillingMode: billing_setting.BillingModeTieredExpr, ModelName: info.OriginModelName, ExprString: expression, ExprHash: billingexpr.ExprHashString(expression),
		GroupRatio: group.GroupRatio, EstimatedCompletionTokens: video.EstimatedTokens, EstimatedQuotaBeforeGroup: cost / 1_000_000 * common.QuotaPerUnit,
		EstimatedQuotaAfterGroup: quota, EstimatedTier: trace.MatchedTier, QuotaPerUnit: common.QuotaPerUnit, ExprVersion: billingexpr.ExprVersion(expression)}
	video.ExpressionSnapshot = snapshot
	video.ExpressionRequest = &input
	video.MatchedTier = trace.MatchedTier
	video.PrechargedQuota = quota
	if prices, resolved := billingexpr.ExtractTierUnitPrices(expression, trace.MatchedTier); resolved {
		video.UnitPrice = prices.Output
		if video.EstimatedTokens > 0 {
			video.UnitPrice = cost / float64(video.EstimatedTokens)
		}
	}
	info.TieredBillingSnapshot = snapshot
	info.BillingRequestInput = &input
	freeModel := group.GroupRatio == 0 && !operation_setting.GetQuotaSetting().EnableFreeModelPreConsume
	return types.PriceData{ModelPrice: -1, Quota: quota, GroupRatioInfo: group, VideoTokenBilling: video, FreeModel: freeModel}, nil
}
