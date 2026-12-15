package model

import (
	"fmt"
	"math"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/require"
)

func TestAgentQuotaConcurrentAllocationAndReplay(t *testing.T) {
	truncateTables(t)
	require.NoError(t, DB.AutoMigrate(&AgentQuotaTransfer{}))
	require.NoError(t, DB.Exec("DELETE FROM agent_quota_transfers").Error)
	t.Cleanup(func() { DB.Exec("DELETE FROM agent_quota_transfers") })
	agent := User{Username: "reseller", Password: "fixture", AffCode: "reseller", Role: common.RoleAgentUser, Quota: 100}
	require.NoError(t, DB.Create(&agent).Error)
	var customers []User
	for i := 0; i < 4; i++ {
		name := fmt.Sprintf("buyer%d", i)
		customers = append(customers, User{Username: name, AffCode: name, Password: "fixture", AgentId: agent.Id})
	}
	require.NoError(t, DB.Create(&customers).Error)
	var wg sync.WaitGroup
	results := make(chan error, len(customers))
	for i, customer := range customers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := TransferAgentQuota(agent.Id, customer.Id, 40, fmt.Sprintf("transfer-%d", i))
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		} else {
			require.ErrorIs(t, err, ErrAgentQuotaUnavailable)
		}
	}
	require.Equal(t, 2, wins)
	a, err := GetUserById(agent.Id, false)
	require.NoError(t, err)
	require.Equal(t, 20, a.Quota)
	for i, c := range customers {
		u, err := GetUserById(c.Id, false)
		require.NoError(t, err)
		if u.Quota == 40 {
			_, err = TransferAgentQuota(agent.Id, c.Id, 40, fmt.Sprintf("transfer-%d", i))
			require.NoError(t, err)
			break
		}
	}
	a, err = GetUserById(agent.Id, false)
	require.NoError(t, err)
	require.Equal(t, 20, a.Quota)
}

func TestAgentWalletSettlementFromAllocatedFunds(t *testing.T) {
	truncateTables(t)
	agent := User{Username: "agent", AffCode: "agent", Password: "fixture", Role: common.RoleAgentUser, Quota: 80}
	require.NoError(t, DB.Create(&agent).Error)
	customer := User{Username: "buyer", AffCode: "buyer", Password: "fixture", AgentId: agent.Id, Quota: 20}
	require.NoError(t, DB.Create(&customer).Error)
	require.NoError(t, ChangeAgentCustomerHold(customer.Id, agent.Id, 10))
	require.ErrorIs(t, ChangeAgentCustomerHold(customer.Id, agent.Id, 11), ErrAgentQuotaUnavailable)
	require.NoError(t, CommitAgentCustomerHold(customer.Id, agent.Id, 10, 15, false))
	u, err := GetUserById(customer.Id, false)
	require.NoError(t, err)
	require.Equal(t, 5, u.Quota)
	require.Zero(t, u.AgentHeldQuota)
	a, err := GetUserById(agent.Id, false)
	require.NoError(t, err)
	require.Equal(t, 80, a.Quota)
	require.Equal(t, 100, u.Quota+a.Quota+15)
	require.ErrorIs(t, CommitAgentCustomerHold(customer.Id, agent.Id, 10, 15, false), ErrAgentQuotaUnavailable)
}

func TestAgentPricingFloorIgnoresLegacyCapAndChecksOwnership(t *testing.T) {
	truncateTables(t)
	agent := User{Username: "seller", AffCode: "seller", Password: "fixture", Role: common.RoleAgentUser, AgentPricing: `{"default":{"cost":0.3,"max":0.3}}`}
	other := User{Username: "second", AffCode: "second", Password: "fixture", Role: common.RoleAgentUser}
	require.NoError(t, DB.Create(&agent).Error)
	require.NoError(t, DB.Create(&other).Error)
	customer, err := CreateAgentCustomer(agent.Id, "enduser", "fixture-pass", "default", "")
	require.NoError(t, err)
	require.Zero(t, customer.Quota)
	require.Empty(t, customer.Password)
	require.ErrorIs(t, PatchAgentCustomer(other.Id, customer.Id, AgentCustomerPatch{Ratios: map[string]float64{"default": 1}}), ErrAgentAccess)
	for _, invalid := range []float64{.29, MaxAgentRatio + 1, math.NaN(), math.Inf(1)} {
		require.ErrorIs(t, PatchAgentCustomer(agent.Id, customer.Id, AgentCustomerPatch{Ratios: map[string]float64{"default": invalid}}), ErrAgentPricing)
	}
	for _, rate := range []float64{.3, .4} {
		require.NoError(t, PatchAgentCustomer(agent.Id, customer.Id, AgentCustomerPatch{Ratios: map[string]float64{"default": rate}}))
		got, _, err := LoadAgentCustomerPrices(customer.Id, agent.Id)
		require.NoError(t, err)
		require.Equal(t, map[string]types.AgentPrice{"default": {AgentID: agent.Id, CostRatio: .3, CustomerRatio: rate}}, got)
	}
	require.NoError(t, UpdateAgentGroupPolicies(agent.Id, map[string]AgentGroupPolicyInput{"default": {Cost: common.GetPointer(.5)}}))
	got, _, err := LoadAgentCustomerPrices(customer.Id, agent.Id)
	require.NoError(t, err)
	require.Equal(t, map[string]types.AgentPrice{"default": {AgentID: agent.Id, CostRatio: .5, CustomerRatio: .5}}, got)
	require.NoError(t, UpdateAgentGroupPolicies(agent.Id, map[string]AgentGroupPolicyInput{}))
	got, _, err = LoadAgentCustomerPrices(customer.Id, agent.Id)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestAgentContractDefaultSnapshotsPlatformGroupRate(t *testing.T) {
	truncateTables(t)
	rates := ratio_setting.GroupRatio2JSONString()
	t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(rates)) })
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":0.3,"vip":0.4}`))
	agent := User{Username: "seller", AffCode: "seller", Password: "fixture", Role: common.RoleAgentUser}
	require.NoError(t, DB.Create(&agent).Error)
	require.NoError(t, UpdateAgentGroupPolicies(agent.Id, map[string]AgentGroupPolicyInput{"default": {}}))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":0.9,"vip":0.6}`))
	require.NoError(t, UpdateAgentGroupPolicies(agent.Id, map[string]AgentGroupPolicyInput{"default": {}, "vip": {}}))
	got, err := AgentGroupPolicies(agent.Id)
	require.NoError(t, err)
	require.Equal(t, map[string]AgentGroupPolicy{"default": {Cost: .3}, "vip": {Cost: .6}}, got)
	customer, err := CreateAgentCustomer(agent.Id, "buyer", "fixture-pass", "default", "")
	require.NoError(t, err)
	prices, _, err := LoadAgentCustomerPrices(customer.Id, agent.Id)
	require.NoError(t, err)
	require.Equal(t, types.AgentPrice{AgentID: agent.Id, CostRatio: .3, CustomerRatio: .3}, prices["default"])
	require.NoError(t, UpdateAgentGroupPolicies(agent.Id, map[string]AgentGroupPolicyInput{"default": {Cost: common.GetPointer(0.0)}, "vip": {}}))
	got, err = AgentGroupPolicies(agent.Id)
	require.NoError(t, err)
	require.Equal(t, map[string]AgentGroupPolicy{"default": {Cost: 0}, "vip": {Cost: .6}}, got)
}

func TestAgentReportsKeepRetailAndPlatformSeparate(t *testing.T) {
	truncateTables(t)
	checkAgentReports(t)
}

func TestClickHouseAgentReportsKeepRetailAndPlatformSeparate(t *testing.T) {
	truncateTables(t)
	store, _ := clickHouseTestDatabase(t)
	old := clickHouseLogs
	clickHouseLogs = store
	t.Cleanup(func() { clickHouseLogs = old })
	checkAgentReports(t)
}

func checkAgentReports(t *testing.T) {
	t.Helper()
	cases := []Log{
		{UserId: 7, Username: "agent", Type: LogTypeConsume, Quota: 20, Group: "default", Other: `{"group_ratio":0.8}`},
		{UserId: 8, Username: "customer", Type: LogTypeConsume, Quota: 100, Group: "default", Other: `{"group_ratio":1,"agent_billing":{"agent_id":7,"cost_ratio":0.6,"customer_ratio":1,"customer_quota":100,"cost_quota":60}}`},
		{UserId: 8, Username: "customer", Type: LogTypeConsume, Quota: 30, Group: "default", Other: `{"group_ratio":1,"agent_billing":{"agent_id":7,"cost_ratio":0.6,"customer_ratio":1,"customer_quota":30,"cost_quota":18,"pending":true}}`},
		{UserId: 8, Username: "customer", Type: LogTypeRefund, Quota: 10, Group: "default", Other: `{"group_ratio":1,"agent_task_settlement":true,"agent_billing":{"agent_id":7,"cost_ratio":0.6,"customer_ratio":1,"customer_quota":-10,"cost_quota":12}}`},
		{UserId: 9, Username: "other", Type: LogTypeConsume, Quota: 900, Group: "default", Other: `{"group_ratio":1,"agent_billing":{"agent_id":11,"cost_ratio":0.2,"customer_ratio":1,"customer_quota":900,"cost_quota":180}}`},
	}
	for i := range cases {
		cases[i].CreatedAt = common.GetTimestamp()
		require.NoError(t, createLog(t.Context(), &cases[i]))
	}
	state := NewLogReadState(t.Context())
	rows, _, summary, err := GetCostStatistics(CostStatisticsQuery{ReadState: state, UserIds: []int{8}, HideTokenAudit: true, ExportAll: true}, 0, 0)
	require.NoError(t, err)
	require.Equal(t, 120, summary.Quota)
	require.Nil(t, summary.AgentCostQuota)
	require.Len(t, rows, 2)
	for _, row := range rows {
		require.Nil(t, row.AgentCostQuota)
		require.Nil(t, row.AgentCostRatio)
		require.Equal(t, 1.0, row.GroupRatio)
	}
	logs, _, err := GetManagedUserLogs([]int{8}, 0, 0, 0, "", "", 0, 20, "", "", "", state)
	require.NoError(t, err)
	require.Len(t, logs, 3)
	for _, log := range logs {
		require.NotContains(t, log.Other, "agent_billing")
	}
	for _, admin := range []bool{false, true} {
		state := NewLogReadState(t.Context())
		rows, _, summary, err = GetCostStatistics(CostStatisticsQuery{IsAdmin: admin, AgentReconciliation: !admin, ReadState: state, AgentID: 7, UserIds: []int{7, 8}, ExportAll: true}, 0, 0)
		require.NoError(t, err)
		require.Equal(t, 140, summary.Quota)
		require.Equal(t, 72, *summary.AgentCostQuota)
		require.Equal(t, 20, *summary.AgentOwnQuota)
		require.Equal(t, 3, summary.RequestCount)
		for _, row := range rows {
			require.NotEqual(t, "other", row.Username)
		}
		if clickHouseLogs != nil {
			require.Equal(t, "clickhouse", state.Source())
		}
	}
}

func TestAgentOwnHoldAndCustomerAllocationShareAvailableBalance(t *testing.T) {
	truncateTables(t)
	require.NoError(t, DB.AutoMigrate(&AgentQuotaTransfer{}))
	t.Cleanup(func() { DB.Exec("DELETE FROM agent_quota_transfers") })
	agent := User{Username: "agent", AffCode: "agent", Password: "fixture", Role: common.RoleAgentUser, Quota: 100}
	require.NoError(t, DB.Create(&agent).Error)
	customer := User{Username: "buyer", AffCode: "buyer", Password: "fixture", AgentId: agent.Id}
	require.NoError(t, DB.Create(&customer).Error)
	require.NoError(t, ChangeAgentOwnHold(agent.Id, 60))
	_, err := TransferAgentQuota(agent.Id, customer.Id, 50, "rejected-own-hold")
	require.ErrorIs(t, err, ErrAgentQuotaUnavailable)
	_, err = TransferAgentQuota(agent.Id, customer.Id, 40, "allowed-own-hold")
	require.NoError(t, err)
	require.NoError(t, SettleAgentOwnHold(agent.Id, 60, 45))
	a, err := GetUserById(agent.Id, false)
	require.NoError(t, err)
	require.Equal(t, 15, a.Quota)
	require.Zero(t, a.AgentHeldQuota)
}

func TestAgentCreditLedgerSummariesAndScope(t *testing.T) {
	truncateTables(t)
	require.NoError(t, DB.AutoMigrate(&AgentQuotaTransfer{}))
	t.Cleanup(func() { DB.Exec("DELETE FROM agent_quota_transfers") })
	admin := User{Username: "credit-admin", AffCode: "credit-admin", Role: common.RoleRootUser}
	agent := User{Username: "credit-agent", AffCode: "credit-agent", Role: common.RoleAgentUser}
	other := User{Username: "credit-other", AffCode: "credit-other", Role: common.RoleAgentUser}
	for _, user := range []*User{&admin, &agent, &other} {
		require.NoError(t, DB.Create(user).Error)
	}
	customer := User{Username: "credit-buyer", AffCode: "credit-buyer", AgentId: agent.Id}
	require.NoError(t, DB.Create(&customer).Error)
	require.NoError(t, UpdateAgentWallet(agent.Id, admin.Id, 5000, "add"))
	require.NoError(t, UpdateAgentWallet(other.Id, admin.Id, 2222, "add"))
	for range 2 {
		receipt, err := TransferAgentQuota(agent.Id, customer.Id, 1000, "credit-allocate")
		require.NoError(t, err)
		require.Equal(t, 4000, receipt.AgentAfter)
	}
	require.NoError(t, ChangeAgentCustomerHold(customer.Id, agent.Id, 100))
	require.NoError(t, CommitAgentCustomerHold(customer.Id, agent.Id, 100, 100, false))
	fresh, err := GetUserById(agent.Id, false)
	require.NoError(t, err)
	require.Equal(t, 4000, fresh.Quota)
	rows, totals, err := ListAgentCredits(t.Context(), AgentCreditQuery{AgentID: agent.Id}, 0, 1)
	require.NoError(t, err)
	require.Equal(t, AgentCreditSummary{Total: 2, Inflow: 5000, Outflow: 1000, NetQuota: 4000}, totals)
	require.Len(t, rows, 1)
	require.Equal(t, []string{agent.Username, customer.Username, agent.Username}, []string{rows[0].AgentName, rows[0].CustomerName, rows[0].OperatorName})
	rows, totals, err = ListAgentCredits(t.Context(), AgentCreditQuery{AgentID: agent.Id, Kind: "platform"}, 0, 20)
	require.NoError(t, err)
	require.Equal(t, AgentCreditSummary{Total: 1, Inflow: 5000, NetQuota: 5000}, totals)
	require.Len(t, rows, 1)
	require.Equal(t, admin.Username, rows[0].OperatorName)
	_, totals, err = ListAgentCredits(t.Context(), AgentCreditQuery{AgentID: agent.Id, Start: rows[0].CreatedAt + 86400}, 0, 20)
	require.NoError(t, err)
	require.Equal(t, AgentCreditSummary{}, totals)
	_, err = TransferAgentQuota(agent.Id, customer.Id, -50, "credit-reclaim")
	require.NoError(t, err)
	rows, totals, err = ListAgentCredits(t.Context(), AgentCreditQuery{AgentID: agent.Id, Kind: "reclaim"}, 0, 20)
	require.NoError(t, err)
	require.Equal(t, AgentCreditSummary{Total: 1, Inflow: 50, NetQuota: 50}, totals)
	require.Equal(t, 4050, rows[0].AgentAfter)
}

func TestAgentOriginalReconciliationUsesCompletedTaskNotPrecharge(t *testing.T) {
	truncateTables(t)
	for _, entry := range []Log{
		{UserId: 8, Username: "buyer", Type: LogTypeConsume, Quota: 12, CreatedAt: 100, Other: `{"group_ratio":0.5,"agent_billing":{"agent_id":7,"customer_ratio":0.5,"cost_ratio":0.25,"customer_quota":12,"cost_quota":6,"original_quota":23,"pending":true}}`},
		{UserId: 8, Username: "buyer", Type: LogTypeRefund, Quota: 2, CreatedAt: 200, Other: `{"group_ratio":0.5,"billing_phase":"settlement","agent_task_settlement":true,"agent_billing":{"agent_id":7,"customer_ratio":0.5,"cost_ratio":0.25,"customer_quota":10,"cost_quota":5,"original_quota":19,"reserved_original_quota":23}}`},
	} {
		require.NoError(t, LOG_DB.Create(&entry).Error)
	}
	rows, _, totals, err := GetCostStatistics(CostStatisticsQuery{UserId: 8, ExportAll: true}, 0, 0)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Equal(t, 10, totals.Quota)
	require.Equal(t, 19.0, totals.OriginalQuota)
	require.False(t, totals.OriginalEstimated)
	rows, _, totals, err = GetCostStatistics(CostStatisticsQuery{AgentID: 7, AgentReconciliation: true, UserIds: []int{7, 8}, LogType: LogTypeConsume, StartTimestamp: 200, ExportAll: true}, 0, 0)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, 19.0, totals.OriginalQuota)
	require.Equal(t, 10, totals.Quota)
	require.Equal(t, 5, *totals.AgentCostQuota)
	require.Equal(t, LogTypeConsume, rows[0].Type)
}

func TestAgentOrganizationGroupPricingAndOwnership(t *testing.T) {
	truncateTables(t)
	oldRates, oldPublic := ratio_setting.GroupRatio2JSONString(), setting.UserUsableGroups2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(oldRates))
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(oldPublic))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"codex":0.6,"vip":0.8,"internal":0.2}`))
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default","codex":"Codex","vip":"VIP"}`))
	agent := User{Username: "seller", AffCode: "seller", Role: common.RoleAgentUser, Group: "codex", AgentPricing: `{"codex":{"cost":0.3},"vip":{"cost":0.7},"internal":{"cost":0.2}}`}
	other := User{Username: "other", AffCode: "other", Role: common.RoleAgentUser, Group: "codex", AgentPricing: agent.AgentPricing}
	require.NoError(t, DB.Create(&agent).Error)
	require.NoError(t, DB.Create(&other).Error)
	for _, ratios := range []map[string]float64{{"codex": .29}, {"internal": .5}, {"default": 1}} {
		require.ErrorIs(t, SaveAgentUserGroup(agent.Id, "vip-team", &AgentUserGroup{Name: "VIP", Ratios: ratios}, true), ErrAgentPricing)
	}
	require.NoError(t, SaveAgentUserGroup(agent.Id, "vip-team", &AgentUserGroup{Name: "VIP", Ratios: map[string]float64{"codex": .4, "vip": .9}}, true))
	_, err := CreateAgentCustomer(other.Id, "foreign", "fixture-pass", "", "vip-team")
	require.Error(t, err)
	_, err = CreateAgentCustomer(agent.Id, "not-a-user-group", "fixture-pass", "vip", "")
	require.Error(t, err)
	buyer, err := CreateAgentCustomer(agent.Id, "buyer", "fixture-pass", "", "vip-team")
	require.NoError(t, err)
	require.Equal(t, "codex", buyer.Group)
	prices, routingGroup, err := LoadAgentCustomerPrices(buyer.Id, agent.Id)
	require.NoError(t, err)
	require.Equal(t, "codex", routingGroup)
	require.Equal(t, types.AgentPrice{AgentID: agent.Id, CostRatio: .3, CustomerRatio: .4}, prices["codex"])
	require.Equal(t, .9, prices["vip"].CustomerRatio)
	require.NotContains(t, prices, "default")
	require.Error(t, SaveAgentUserGroup(agent.Id, "vip-team", nil, false))
	require.Error(t, PatchAgentCustomer(agent.Id, buyer.Id, AgentCustomerPatch{Group: common.GetPointer("vip")}))
	require.NoError(t, PatchAgentCustomer(agent.Id, buyer.Id, AgentCustomerPatch{Ratios: map[string]float64{"codex": .55}}))
	prices, _, err = LoadAgentCustomerPrices(buyer.Id, agent.Id)
	require.NoError(t, err)
	require.Equal(t, .55, prices["codex"].CustomerRatio)
	require.NoError(t, PatchAgentCustomer(agent.Id, buyer.Id, AgentCustomerPatch{UserGroup: common.GetPointer("")}))
	prices, routingGroup, err = LoadAgentCustomerPrices(buyer.Id, agent.Id)
	require.NoError(t, err)
	require.Equal(t, "codex", routingGroup)
	require.Equal(t, .55, prices["codex"].CustomerRatio)
	require.Equal(t, .7, prices["vip"].CustomerRatio)
	require.NoError(t, PatchAgentCustomer(agent.Id, buyer.Id, AgentCustomerPatch{UserGroup: common.GetPointer("vip-team")}))
	require.NoError(t, PatchAgentCustomer(agent.Id, buyer.Id, AgentCustomerPatch{Ratios: map[string]float64{}, ReplaceRatios: true}))
	require.NoError(t, UpdateAgentGroupPolicies(agent.Id, map[string]AgentGroupPolicyInput{"codex": {Cost: common.GetPointer(.5)}}))
	prices, _, err = LoadAgentCustomerPrices(buyer.Id, agent.Id)
	require.NoError(t, err)
	require.Equal(t, .5, prices["codex"].CustomerRatio)
	require.NotContains(t, prices, "vip")
	require.NoError(t, PatchAgentCustomer(agent.Id, buyer.Id, AgentCustomerPatch{UserGroup: common.GetPointer("")}))
	require.NoError(t, SaveAgentUserGroup(agent.Id, "vip-team", nil, false))
}
