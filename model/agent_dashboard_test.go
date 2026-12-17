package model

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAgentDashboardScopeAndUsage(t *testing.T) {
	truncateTables(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 14, 12, 0, 0, time.FixedZone("local", 8*3600))
	customer := User{Username: "north", Password: "test", AffCode: "north", AgentId: 90}
	require.NoError(t, DB.Create(&customer).Error)
	ids, err := AgentCustomerScope(90, 0)
	require.NoError(t, err)
	_, err = AgentCustomerScope(89, customer.Id)
	require.ErrorIs(t, err, ErrAgentAccess)
	logs := []Log{
		{Type: LogTypeConsume, Quota: 40, PromptTokens: 10, CompletionTokens: 20, UseTime: 2},
		{Type: LogTypeConsume, Quota: 15, Other: `{"video_token_billing":{},"billing_phase":"precharge"}`},
		{Type: LogTypeConsume, Quota: 7, Other: `{"agent_task_settlement":true}`, UseTime: 50},
		{Type: LogTypeConsume, Quota: 2, Other: `{"video_token_billing":{},"billing_phase":"settlement"}`},
		{Type: LogTypeRefund, Quota: 5, CompletionTokens: 123, Other: `{"agent_task_settlement":true,"billing_phase":"settlement"}`},
		{Type: LogTypeError, Quota: 100},
		{Type: LogTypeTopup, Quota: 100},
		{Type: LogTypeConsume, Quota: 100, CreatedAt: now.AddDate(0, 0, -7).Unix()},
		{Type: LogTypeConsume, Quota: 100, CreatedAt: now.Unix() + 1},
		{Type: LogTypeConsume, Quota: 9, CreatedAt: now.AddDate(0, 0, -1).Unix()},
		{Type: LogTypeConsume, Quota: 8, CreatedAt: time.Date(2026, 12, 4, 0, 0, 0, 0, now.Location()).Unix()},
	}
	for i := range logs {
		logs[i].UserId = customer.Id
		logs[i].Username = customer.Username
		logs[i].Group = "general"
		logs[i].ModelName = "model-a"
		if logs[i].CreatedAt == 0 {
			logs[i].CreatedAt = now.Unix()
		}
	}
	logs = append(logs, Log{Type: LogTypeConsume, Quota: 990, UserId: 90, ModelName: "private", CreatedAt: now.Unix()})
	require.NoError(t, LOG_DB.Create(&logs).Error)
	for dimension, name := range map[string]string{"customer": "north", "model": "model-a", "group": "general"} {
		state := NewLogReadState(ctx)
		data, err := GetAgentDashboard(state, ids, dimension, 7, now)
		require.NoError(t, err)
		require.Equal(t, "sql", state.Source())
		require.Len(t, data.Series, 1)
		require.Equal(t, name, data.Series[0].Name)
		require.Equal(t, AgentUsage{Quota: 59, Requests: 2, Tokens: 153, Seconds: 2, Output: 20, Errors: 1}, data.Series[0].Points[6])
		require.EqualValues(t, 8, data.Series[0].Points[0].Quota)
		require.EqualValues(t, 59, data.Today[14])
		require.EqualValues(t, 9, data.Yesterday[14])
		require.Len(t, data.Today, 15)
		require.Equal(t, "2026-12-04", data.Dates[0])
		require.Equal(t, "2026-12-10", data.Dates[6])
	}
	empty, err := GetAgentDashboard(NewLogReadState(ctx), nil, "model", 7, now)
	require.NoError(t, err)
	require.Empty(t, empty.Series)
	_, err = GetAgentDashboard(NewLogReadState(ctx), ids, "channel", 7, now)
	require.Error(t, err)
	_, err = GetAgentDashboard(NewLogReadState(ctx), ids, "model", 500, now)
	require.Error(t, err)
}

func TestAgentDashboardBoundedAndFallback(t *testing.T) {
	truncateTables(t)
	now := time.Now()
	for i := 1; i <= 100; i++ {
		require.NoError(t, LOG_DB.Create(&Log{UserId: 1, Type: LogTypeConsume, Quota: i, ModelName: fmt.Sprint(i), CreatedAt: now.Unix()}).Error)
	}
	previous := clickHouseLogs
	t.Cleanup(func() { clickHouseLogs = previous })
	clickHouseLogs = &clickHouseLogStore{fallback: LOG_DB}
	clickHouseLogs.readDegraded.Store(true)
	state := NewLogReadState(context.Background())
	data, err := GetAgentDashboard(state, []int{1}, "model", 30, now)
	require.NoError(t, err)
	require.Equal(t, "original", state.Source())
	require.True(t, data.Partial)
	require.Len(t, data.Series, agentSeriesLimit+1)
	require.True(t, data.Series[agentSeriesLimit].Other)
	require.Equal(t, "100", data.Series[0].Name)
	var sum int64
	for _, s := range data.Series {
		sum += s.Points[29].Quota
	}
	require.EqualValues(t, 5050, sum)
}

func TestAgentOverviewCredits(t *testing.T) {
	truncateTables(t)
	require.NoError(t, DB.AutoMigrate(&AgentQuotaTransfer{}))
	t.Cleanup(func() { DB.Exec("DELETE FROM agent_quota_transfers") })
	require.NoError(t, DB.Create(&[]AgentQuotaTransfer{
		{AgentId: 399, Amount: -1000, RequestKey: "a"}, {AgentId: 399, Amount: 20, RequestKey: "b"},
		{AgentId: 399, CustomerId: 3, Amount: 200, RequestKey: "c"}, {AgentId: 399, CustomerId: 3, Amount: -35, RequestKey: "d"},
		{AgentId: 400, Amount: -1000, RequestKey: "e"},
	}).Error)
	totals, err := GetAgentOverviewCredits(context.Background(), 399)
	require.NoError(t, err)
	require.Equal(t, AgentOverviewCredits{Granted: 1000, Allocated: 200, Reclaimed: 35}, totals)
}

func TestAgentDashboardClickHouse(t *testing.T) {
	store, _ := clickHouseTestDatabase(t)
	old := clickHouseLogs
	clickHouseLogs = store
	t.Cleanup(func() { clickHouseLogs = old })
	ctx := context.Background()
	now := time.Now()
	for _, log := range []Log{
		{UserId: 5, Username: "client", ModelName: "test", Group: "general", Type: LogTypeConsume, CreatedAt: now.Unix(), Quota: 19, PromptTokens: 14, CompletionTokens: 8, UseTime: 5},
		{UserId: 5, Username: "client", ModelName: "test", Group: "general", Type: LogTypeConsume, CreatedAt: now.Unix(), Quota: 4, Other: `{"agent_task_settlement":true}`},
		{UserId: 5, Username: "client", ModelName: "test", Group: "general", Type: LogTypeRefund, CreatedAt: now.Unix(), Quota: 2},
		{UserId: 90, ModelName: "other", Type: LogTypeConsume, CreatedAt: now.Unix(), Quota: 80},
	} {
		require.NoError(t, store.Create(ctx, &log))
	}
	for _, dimension := range []string{"model", "group", "customer"} {
		report, err := GetAgentDashboard(NewLogReadState(ctx), []int{5}, dimension, 14, now)
		require.NoError(t, err)
		require.Len(t, report.Series, 1)
		require.Equal(t, AgentUsage{Quota: 21, Requests: 1, Tokens: 22, Output: 8, Seconds: 5}, report.Series[0].Points[13])
	}
}
