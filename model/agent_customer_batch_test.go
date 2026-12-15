package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestAgentBatchGroupMoveScopeAndAtomicity(t *testing.T) {
	truncateTables(t)
	agent := User{Username: "batch-agent", AffCode: "batch-agent", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Group: "contract-route", AgentUserGroups: `{"old":{"name":"Old"},"vip":{"name":"VIP"}}`}
	other := User{Username: "other-agent", AffCode: "other-agent", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, AgentUserGroups: `{"foreign":{"name":"Foreign"}}`}
	require.NoError(t, DB.Create(&agent).Error)
	require.NoError(t, DB.Create(&other).Error)
	buyers := []User{
		{Username: "buyer-active", AffCode: "buyer-active", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: agent.Id, AgentCustomerGroup: "old", Group: "contract-route", Quota: 300, AgentPricing: `{"default":0.7}`},
		{Username: "buyer-disabled", AffCode: "buyer-disabled", Role: common.RoleCommonUser, Status: common.UserStatusDisabled, AgentId: agent.Id, AgentCustomerGroup: "old", Group: "contract-route"},
		{Username: "buyer-foreign", AffCode: "buyer-foreign", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: other.Id, AgentCustomerGroup: "old"},
	}
	require.NoError(t, DB.Create(&buyers).Error)
	assertMembership := func(active, disabled string) {
		t.Helper()
		var saved []User
		require.NoError(t, DB.Where("id IN ?", []int{buyers[0].Id, buyers[1].Id, buyers[2].Id}).Order("id").Find(&saved).Error)
		require.Len(t, saved, 3)
		require.Equal(t, []string{active, disabled, "old"}, []string{saved[0].AgentCustomerGroup, saved[1].AgentCustomerGroup, saved[2].AgentCustomerGroup})
		require.Equal(t, buyers[0].AgentPricing, saved[0].AgentPricing)
		require.Equal(t, buyers[0].Quota, saved[0].Quota)
		require.Equal(t, buyers[0].Group, saved[0].Group)
	}
	for _, input := range []AgentCustomerBatchGroup{
		{CustomerIDs: []int{buyers[0].Id, buyers[2].Id}, UserGroup: common.GetPointer("vip")},
		{CustomerIDs: []int{buyers[0].Id, buyers[0].Id}, UserGroup: common.GetPointer("vip")},
		{CustomerIDs: []int{buyers[0].Id}, UserGroup: common.GetPointer("foreign")},
		{CustomerIDs: []int{buyers[0].Id}},
		{Filter: &AgentCustomerFilter{UserGroup: "old"}, ExpectedCount: 1, UserGroup: common.GetPointer("vip")},
	} {
		changed, err := MoveAgentCustomers(agent.Id, input)
		require.Error(t, err)
		require.Zero(t, changed)
		assertMembership("old", "old")
	}
	changed, err := MoveAgentCustomers(agent.Id, AgentCustomerBatchGroup{Filter: &AgentCustomerFilter{UserGroup: "old", Status: common.UserStatusEnabled, Keyword: "BUYER-A"}, ExpectedCount: 1, UserGroup: common.GetPointer("vip")})
	require.NoError(t, err)
	require.EqualValues(t, 1, changed)
	assertMembership("vip", "old")
	require.Error(t, SaveAgentUserGroup(agent.Id, "old", nil, false))
	batch := AgentCustomerBatchGroup{CustomerIDs: []int{buyers[0].Id, buyers[1].Id}, UserGroup: common.GetPointer("")}
	changed, err = MoveAgentCustomers(agent.Id, batch)
	require.NoError(t, err)
	require.EqualValues(t, 2, changed)
	changed, err = MoveAgentCustomers(agent.Id, batch)
	require.NoError(t, err)
	require.Zero(t, changed)
	assertMembership("", "")
	require.NoError(t, SaveAgentUserGroup(agent.Id, "old", nil, false))
}
