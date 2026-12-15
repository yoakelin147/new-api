package service

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestAgentSessionRecordsActualDualChargeAtEqualPreconsume(t *testing.T) {
	truncate(t)
	agent := model.User{Username: "agent", AffCode: "agent", Password: "fixture", Role: common.RoleAgentUser, Quota: 80}
	require.NoError(t, model.DB.Create(&agent).Error)
	customer := model.User{Username: "buyer", AffCode: "buyer", Password: "fixture", AgentId: agent.Id, Quota: 20}
	require.NoError(t, model.DB.Create(&customer).Error)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
	info := &relaycommon.RelayInfo{UserId: customer.Id, IsPlayground: true, AgentPrice: &types.AgentPrice{AgentID: agent.Id, CostRatio: .6, CustomerRatio: 1}}
	require.Nil(t, PreConsumeBilling(c, 10, info))
	require.Equal(t, 10, getUserQuota(t, customer.Id))
	setAgentUnroundedCost(info, 10, decimal.RequireFromString("9.6"))
	require.NoError(t, SettleBilling(c, info, 10))
	require.NoError(t, SettleBilling(c, info, 10))
	require.Equal(t, types.AgentLogBilling{AgentPrice: *info.AgentPrice, CustomerQuota: 10, CostQuota: 6, OriginalQuota: common.GetPointer(10)}, *info.AgentSettlement)
	require.Equal(t, 80, getUserQuota(t, agent.Id))
	require.Equal(t, 10, getUserQuota(t, customer.Id))
	model.RecordConsumeLog(c, customer.Id, model.RecordConsumeLogParams{Quota: captureAgentSettlement(c, info, 10), Other: map[string]any{"group_ratio": 1}})
	require.Contains(t, getLastLog(t).Other, `"cost_quota":6`)
}

func TestAgentTaskClearsHoldExactlyOnceAcrossStaleWorkers(t *testing.T) {
	truncate(t)
	agent := model.User{Username: "agent", AffCode: "agent", Password: "fixture", Role: common.RoleAgentUser, Quota: 80}
	require.NoError(t, model.DB.Create(&agent).Error)
	customer := model.User{Username: "buyer", AffCode: "buyer", Password: "fixture", AgentId: agent.Id, Quota: 20}
	require.NoError(t, model.DB.Create(&customer).Error)
	require.NoError(t, model.ChangeAgentCustomerHold(customer.Id, agent.Id, 10))
	task := &model.Task{TaskID: "agent-task", UserId: customer.Id, Status: model.TaskStatusSuccess, Quota: 10, AgentBillingPending: true}
	task.PrivateData.BillingContext = &model.TaskBillingContext{AgentBilling: &types.AgentLogBilling{AgentPrice: types.AgentPrice{AgentID: agent.Id, CostRatio: .6, CustomerRatio: 1}, CustomerQuota: 10, Pending: true}}
	require.NoError(t, model.DB.Create(task).Error)
	copyOfTask := *task
	require.True(t, RecalculateTaskQuota(t.Context(), task, 15, "final"))
	require.True(t, RecalculateTaskQuota(t.Context(), &copyOfTask, 15, "replayed from another worker"))
	require.Equal(t, 1, int(countLogs(t)))
	require.Equal(t, 80, getUserQuota(t, agent.Id))
	require.Equal(t, 5, getUserQuota(t, customer.Id))
	var saved model.Task
	require.NoError(t, model.DB.First(&saved, task.ID).Error)
	require.False(t, saved.AgentBillingPending)
	require.Equal(t, 15, saved.Quota)
}

func TestAgentSettlementInsufficientFinalBalanceUsesActualCollectedAmount(t *testing.T) {
	truncate(t)
	agent := model.User{Username: "reseller", AffCode: "reseller", Password: "fixture", Role: common.RoleAgentUser, Quota: 80}
	require.NoError(t, model.DB.Create(&agent).Error)
	customer := model.User{Username: "customer", AffCode: "customer", Password: "fixture", AgentId: agent.Id, Quota: 10}
	require.NoError(t, model.DB.Create(&customer).Error)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
	info := &relaycommon.RelayInfo{UserId: customer.Id, IsPlayground: true, AgentPrice: &types.AgentPrice{AgentID: agent.Id, CostRatio: .6, CustomerRatio: 1}}
	require.Nil(t, PreConsumeBilling(c, 10, info))
	require.NoError(t, SettleBilling(c, info, 20))
	require.Equal(t, 10, captureAgentSettlement(c, info, 20))
	require.Equal(t, 6, info.AgentSettlement.CostQuota)
	require.Equal(t, 80, getUserQuota(t, agent.Id))
	require.Zero(t, getUserQuota(t, customer.Id))
	own := &relaycommon.RelayInfo{UserId: agent.Id, IsPlayground: true, AgentWallet: true}
	require.Nil(t, PreConsumeBilling(c, 20, own))
	require.NoError(t, SettleBilling(c, own, 100))
	require.Equal(t, 20, captureAgentSettlement(c, own, 100))
	require.Equal(t, 60, getUserQuota(t, agent.Id))
}

func TestAgentVideoSettlementCannotBeOverwrittenByStalePollingWorker(t *testing.T) {
	truncate(t)
	agent := model.User{Username: "agent", AffCode: "agent", Password: "fixture", Role: common.RoleAgentUser, Quota: 80}
	require.NoError(t, model.DB.Create(&agent).Error)
	customer := model.User{Username: "buyer", AffCode: "buyer", Password: "fixture", AgentId: agent.Id, Quota: 40}
	require.NoError(t, model.DB.Create(&customer).Error)
	require.NoError(t, model.ChangeAgentCustomerHold(customer.Id, agent.Id, 10))
	task := &model.Task{TaskID: "agent-video", UserId: customer.Id, Status: model.TaskStatusSuccess, Quota: 10, AgentBillingPending: true, Data: []byte(`{"usage":{"completion_tokens":20}}`)}
	unitPrice := 1_000_000 / common.QuotaPerUnit
	task.PrivateData.BillingContext = &model.TaskBillingContext{GroupRatio: 1, AgentBilling: &types.AgentLogBilling{AgentPrice: types.AgentPrice{AgentID: agent.Id, CostRatio: .6, CustomerRatio: 1}, CustomerQuota: 10, CostQuota: 6, Pending: true}, VideoTokenBilling: &types.VideoTokenBilling{Resolution: "480p", PrechargedQuota: 10, Pricing: types.VideoTokenPricingConfig{Prices: []types.VideoTokenPriceRow{{Resolution: "480p", NoVideo: unitPrice}}}}}
	require.NoError(t, model.DB.Create(task).Error)
	var stale model.Task
	require.NoError(t, model.DB.First(&stale, task.ID).Error)
	stale.Data = []byte(`{"usage":{"completion_tokens":5}}`)
	settleVideoTokenTask(t.Context(), task)
	settleVideoTokenTask(t.Context(), &stale)
	var saved model.Task
	require.NoError(t, model.DB.First(&saved, task.ID).Error)
	require.Equal(t, 20, saved.Quota)
	require.False(t, saved.AgentBillingPending)
	require.Equal(t, 20, saved.PrivateData.BillingContext.VideoTokenBilling.ActualQuota)
	require.Equal(t, 80, getUserQuota(t, agent.Id))
	require.Equal(t, 20, getUserQuota(t, customer.Id))
	require.EqualValues(t, 1, countLogs(t))
}

func TestAgentTaskRecoveryUsesSavedNormalizedUsageWithFullAgentBalance(t *testing.T) {
	truncate(t)
	agent := model.User{Username: "agent", AffCode: "agent", Password: "fixture", Role: common.RoleAgentUser, Quota: common.MaxQuota}
	require.NoError(t, model.DB.Create(&agent).Error)
	buyer := model.User{Username: "buyer", AffCode: "buyer", Password: "fixture", AgentId: agent.Id, Quota: 20}
	require.NoError(t, model.DB.Create(&buyer).Error)
	require.NoError(t, model.ChangeAgentCustomerHold(buyer.Id, agent.Id, 10))
	task := &model.Task{TaskID: "agent-recover", UserId: buyer.Id, Status: model.TaskStatusSuccess, Quota: 10, Group: "default", AgentBillingPending: true}
	task.PrivateData.BillingContext = &model.TaskBillingContext{
		ModelRatio: 1, AgentResultTokens: 5,
		AgentBilling: &types.AgentLogBilling{AgentPrice: types.AgentPrice{AgentID: agent.Id, CostRatio: 0.5, CustomerRatio: 1}, CustomerQuota: 10, CostQuota: 5, OriginalQuota: common.GetPointer(10), Pending: true},
	}
	require.NoError(t, model.DB.Create(task).Error)
	retryAgentTaskSettlements(t.Context())
	retryAgentTaskSettlements(t.Context())
	require.NoError(t, model.DB.First(task, task.ID).Error)
	require.False(t, task.AgentBillingPending)
	require.Equal(t, 5, task.Quota)
	require.Equal(t, common.MaxQuota, getUserQuota(t, agent.Id))
	require.Equal(t, 15, getUserQuota(t, buyer.Id))
	require.EqualValues(t, 1, countLogs(t))
	require.Contains(t, getLastLog(t).Other, `"original_quota":5`)
}
