package service

import (
	"context"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestVideoTokenSettlementMatchesSupplierAndFreezesPrice(t *testing.T) {
	truncate(t)
	seedUser(t, 707, 10000000)
	seedToken(t, 907, 707, "video-test", 10000000)
	snapshot := &types.VideoTokenBilling{Resolution: "480p", UnitPrice: 37, PrechargedQuota: 710955,
		Pricing: types.VideoTokenPricingConfig{UsageField: "auto", Prices: []types.VideoTokenPriceRow{{Resolution: "480p", NoVideo: 37, HasVideo: 22}}}}
	task := &model.Task{TaskID: "task_video_settle", UserId: 707, Quota: 710955, Status: model.TaskStatusSuccess, SubmitTime: 100, FinishTime: 205,
		PrivateData: model.TaskPrivateData{RequestId: "original-request", UpstreamRequestId: "supplier-request", RequestPath: "/api/v3/contents/generations/tasks", TokenId: 907, BillingContext: &model.TaskBillingContext{GroupRatio: 1, VideoTokenBilling: snapshot}},
		Data:        []byte(`{"usage":{"completion_tokens":40176,"total_tokens":99999},"resolution":"480p","duration":4,"framespersecond":24,"width":864,"height":496}`)}
	require.NoError(t, model.DB.Create(task).Error)
	settleVideoTokenTask(context.Background(), task)
	require.Equal(t, 743256, task.Quota)
	require.Equal(t, 40176, snapshot.Tokens)
	require.Equal(t, "usage.completion_tokens", snapshot.TokensSource)
	var user model.User
	require.NoError(t, model.DB.First(&user, 707).Error)
	require.Equal(t, 9967699, user.Quota)
	var saved model.Task
	require.NoError(t, model.DB.First(&saved, task.ID).Error)
	require.Equal(t, 743256, saved.Quota)
	var logs []model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ?", 707).Find(&logs).Error)
	require.Len(t, logs, 1)
	require.Equal(t, 32301, logs[0].Quota)
	require.Equal(t, 40176, logs[0].CompletionTokens)
	require.Equal(t, "original-request", logs[0].RequestId)
	require.Equal(t, "supplier-request", logs[0].UpstreamRequestId)
	require.Equal(t, 105, logs[0].UseTime)
	require.Contains(t, logs[0].Other, `"request_path":"/api/v3/contents/generations/tasks"`)
	require.Equal(t, 0, user.RequestCount)
	settleVideoTokenTask(context.Background(), task)
	var count int64
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).Where("user_id = ?", 707).Count(&count).Error)
	require.Equal(t, int64(1), count)
	require.Contains(t, logs[0].Content, "40176")
	require.Contains(t, logs[0].Content, "864x496")
	require.NotContains(t, logs[0].Content, "0+4")
}

func TestVideoExpressionSettlementUsesFrozenRuleAndQuotaUnit(t *testing.T) {
	truncate(t)
	seedUser(t, 707, 10000000)
	seedToken(t, 907, 707, "renamed", 10000000)
	expression := `video("data.usage.bill", 0, "", "data.resolution", "", "480p", video_has_reference ? tier("with_video", c * 22) : tier("no_video", c * 37))`
	snapshot := &types.VideoTokenBilling{Resolution: "480p", PrechargedQuota: 710955, TokenName: "original", ExpressionSnapshot: &billingexpr.BillingSnapshot{BillingMode: "tiered_expr", ExprString: expression, ExprHash: billingexpr.ExprHashString(expression), GroupRatio: 1, QuotaPerUnit: 500000, EstimatedTier: "no_video"}, ExpressionRequest: &billingexpr.RequestInput{Video: &billingexpr.VideoInput{Resolution: "480p"}}}
	task := &model.Task{TaskID: "task_expr", UserId: 707, Status: model.TaskStatusSuccess, Quota: 710955, Data: []byte(`{"data":{"usage":{"bill":40176},"resolution":"480p"}}`), PrivateData: model.TaskPrivateData{TokenId: 907, BillingContext: &model.TaskBillingContext{GroupRatio: 99, VideoTokenBilling: snapshot}}}
	require.NoError(t, model.DB.Create(task).Error)
	settleVideoTokenTask(context.Background(), task)
	require.Equal(t, 743256, task.Quota)
	var log model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ?", 707).First(&log).Error)
	require.Equal(t, 32301, log.Quota)
	require.Equal(t, "original", log.TokenName)
	require.Equal(t, 40176, log.CompletionTokens)
	require.Contains(t, log.Other, `"billing_mode":"tiered_expr"`)
	_, _, summary, err := model.GetCostStatistics(model.CostStatisticsQuery{UserId: 707}, 0, 100)
	require.NoError(t, err)
	require.Equal(t, 0, summary.RequestCount)
}

func TestVideoTokenCustomUsageZeroRefundAndMissingUsage(t *testing.T) {
	for _, sample := range []struct {
		data    string
		settled bool
		quota   int
		phase   string
	}{
		{`{"data":{"usage":{"bill":0}}}`, true, 0, "settlement"},
		{`{"data":{"usage":{"bill":null}}}`, false, 1000, "unresolved"},
		{`{"data":{"usage":{"bill":-100}}}`, false, 1000, "unresolved"},
		{`{"data":{"usage":{"bill":10}}}`, true, 1000, "settlement"},
	} {
		t.Run(sample.data, func(t *testing.T) {
			truncate(t)
			seedUser(t, 707, 10000000)
			snapshot := &types.VideoTokenBilling{Resolution: "custom", PrechargedQuota: 1000, Pricing: types.VideoTokenPricingConfig{UsageField: "data.usage.bill", Prices: []types.VideoTokenPriceRow{{Resolution: "custom", NoVideo: 200, HasVideo: 100}}}}
			task := &model.Task{TaskID: "task_custom", UserId: 707, Quota: 1000, Status: model.TaskStatusSuccess, Data: []byte(sample.data), PrivateData: model.TaskPrivateData{BillingContext: &model.TaskBillingContext{GroupRatio: 1, VideoTokenBilling: snapshot}}}
			require.NoError(t, model.DB.Create(task).Error)
			settleVideoTokenTask(context.Background(), task)
			require.Equal(t, sample.settled, snapshot.Settled)
			require.Equal(t, sample.quota, task.Quota)
			var log model.Log
			require.NoError(t, model.LOG_DB.Where("user_id = ?", 707).First(&log).Error)
			require.Contains(t, log.Other, `"billing_phase":"`+sample.phase+`"`)
			rows, _, summary, err := model.GetCostStatistics(model.CostStatisticsQuery{UserId: 707}, 0, 100)
			require.NoError(t, err)
			require.Len(t, rows, 1)
			require.Equal(t, 0, summary.RequestCount)
		})
	}
}
