package model

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func withAgentTestDatabase(t *testing.T) {
	t.Helper()
	previousDB := DB
	previousLogDB := LOG_DB
	dsn := fmt.Sprintf("file:agent-users-%d?mode=memory&cache=shared", time.Now().UnixNano())
	testDB, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	DB = testDB
	LOG_DB = testDB
	require.NoError(t, DB.AutoMigrate(&User{}, &AgentQuotaLedger{}, &Log{}))
	t.Cleanup(func() { DB = previousDB; LOG_DB = previousLogDB })
}

func withAgentBatchQuotaUpdates(t *testing.T) {
	t.Helper()
	previousBatchUpdateEnabled := common.BatchUpdateEnabled
	common.BatchUpdateEnabled = true
	userQuotaBatchOperationLock.Lock()
	batchUpdateLocks[BatchUpdateTypeUserQuota].Lock()
	previousStore := batchUpdateStores[BatchUpdateTypeUserQuota]
	batchUpdateStores[BatchUpdateTypeUserQuota] = make(map[int]int)
	batchUpdateLocks[BatchUpdateTypeUserQuota].Unlock()
	userQuotaBatchOperationLock.Unlock()
	t.Cleanup(func() {
		userQuotaBatchOperationLock.Lock()
		batchUpdateLocks[BatchUpdateTypeUserQuota].Lock()
		batchUpdateStores[BatchUpdateTypeUserQuota] = previousStore
		batchUpdateLocks[BatchUpdateTypeUserQuota].Unlock()
		userQuotaBatchOperationLock.Unlock()
		common.BatchUpdateEnabled = previousBatchUpdateEnabled
	})
}

func TestAgentUserMigrationIsIdempotentOnSQLite(t *testing.T) {
	withAgentTestDatabase(t)
	require.NoError(t, DB.AutoMigrate(&User{}))
}

func TestCreateAgentInitializesOnlyUserSelectableGroupRatios(t *testing.T) {
	withAgentTestDatabase(t)
	agent := &User{Username: "agent-a", Password: "password", Status: common.UserStatusEnabled}
	require.NoError(t, CreateAgent(agent))

	ratios, err := GetAgentGroupRatios(agent.Id)
	require.NoError(t, err)
	require.Equal(t, map[string]float64{"default": 1, "vip": 1}, ratios)
	require.False(t, AgentGroupAllowed(agent.AgentGroupRatios, "svip"))
}

func TestAdminMustExplicitlyAssignHiddenGroupToAgent(t *testing.T) {
	withAgentTestDatabase(t)
	agent := &User{Username: "agent-a", Password: "password", Status: common.UserStatusEnabled}
	require.NoError(t, CreateAgent(agent))

	require.ErrorIs(t, UpdateAgentGroupPricing(agent.Id, map[string]float64{"svip": 1.3}, nil), ErrAgentGroupRatioUnknown)
	require.NoError(t, UpdateAgentGroupPricing(agent.Id, map[string]float64{
		"default": 0.8,
		"vip":     1.1,
		"svip":    1.3,
	}, []string{"svip"}))

	ratios, err := GetAgentGroupRatios(agent.Id)
	require.NoError(t, err)
	require.Equal(t, map[string]float64{"default": 0.8, "vip": 1.1, "svip": 1.3}, ratios)
	saved, err := GetAgentByID(agent.Id)
	require.NoError(t, err)
	require.True(t, AgentGroupAllowed(saved.AgentGroupRatios, "svip"))
}

func TestCreateAgentCustomerRejectsUnassignedHiddenGroup(t *testing.T) {
	withAgentTestDatabase(t)
	agent := &User{Username: "agent-a", Password: "password", Status: common.UserStatusEnabled}
	require.NoError(t, CreateAgent(agent))

	customer := &User{Username: "customer-a", Password: "password", Group: "svip"}
	err := CreateAgentCustomer(agent.Id, customer)
	require.ErrorIs(t, err, ErrAgentGroupDenied)

	var count int64
	require.NoError(t, DB.Model(&User{}).Where("username = ?", customer.Username).Count(&count).Error)
	require.Zero(t, count)
}

func TestCreateAgentCustomerAllowsExplicitlyAssignedHiddenGroup(t *testing.T) {
	withAgentTestDatabase(t)
	agent := &User{Username: "agent-a", Password: "password", Status: common.UserStatusEnabled}
	require.NoError(t, CreateAgent(agent))
	require.NoError(t, UpdateAgentGroupPricing(agent.Id, map[string]float64{
		"default": 1,
		"vip":     1,
		"svip":    1.2,
	}, []string{"svip"}))

	customer := &User{Username: "customer-a", Password: "password", Group: "svip"}
	require.NoError(t, CreateAgentCustomer(agent.Id, customer))
	require.Equal(t, "svip", customer.Group)
	require.True(t, AgentGroupAllowed(customer.AgentGroupRatios, "svip"))
}

func TestLegacyFlatAgentPricingDoesNotAuthorizeHiddenGroups(t *testing.T) {
	raw := `{"default":0.8,"vip":1.1,"svip":0.2}`
	require.True(t, AgentGroupAllowed(raw, "default"))
	require.True(t, AgentGroupAllowed(raw, "vip"))
	require.False(t, AgentGroupAllowed(raw, "svip"))
}

func TestCreateAgentCustomerInheritsAgentGroupRatios(t *testing.T) {
	withAgentTestDatabase(t)
	agent := &User{Username: "agent-a", Password: "password", Status: common.UserStatusEnabled}
	require.NoError(t, CreateAgent(agent))
	require.NoError(t, UpdateAgentGroupPricing(agent.Id, map[string]float64{"default": 0.8, "vip": 1.2, "svip": 1.5}, []string{"svip"}))

	customer := &User{Username: "customer-a", Password: "password"}
	require.NoError(t, CreateAgentCustomer(agent.Id, customer))

	ratios, err := GetAgentCustomerGroupRatios(agent.Id, customer.Id)
	require.NoError(t, err)
	require.Equal(t, map[string]float64{"default": 0.8, "vip": 1.2, "svip": 1.5}, ratios)
}

func TestListAgentCustomersFiltersByStatusAndGroup(t *testing.T) {
	withAgentTestDatabase(t)
	agentID := 1
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: 10, Username: "enabled-default", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default", AgentId: &agentID, CreatedAt: 123},
		{Id: 11, Username: "disabled-default", Password: "hash", AffCode: "c2", Role: common.RoleCommonUser, Status: common.UserStatusDisabled, Group: "default", AgentId: &agentID},
		{Id: 12, Username: "enabled-vip", Password: "hash", AffCode: "c3", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "vip", AgentId: &agentID},
	}).Error)

	customers, total, err := ListAgentCustomers(agentID, 0, 20, AgentCustomerListFilter{
		Status: common.UserStatusEnabled,
		Group:  "default",
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, []AgentCustomerSummary{{
		Id:          10,
		Username:    "enabled-default",
		Status:      common.UserStatusEnabled,
		Group:       "default",
		GroupRatios: map[string]float64{"default": 1, "vip": 1},
		CreatedAt:   123,
	}}, customers)
}

func TestListAgentsCountsOnlyCommonCustomers(t *testing.T) {
	withAgentTestDatabase(t)
	agentID := 1
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: 10, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID},
		{Id: 11, Username: "unexpected-admin", Password: "hash", AffCode: "c2", Role: common.RoleAdminUser, Status: common.UserStatusEnabled, AgentId: &agentID},
	}).Error)

	agents, total, err := ListAgents("", 0, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, agents, 1)
	require.Equal(t, int64(1), agents[0].CustomerCount)
}

func TestGetAllUsersIncludesAgentOwnershipDisplay(t *testing.T) {
	withAgentTestDatabase(t)
	agentID := 1
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", DisplayName: "Agent A", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: 10, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID},
	}).Error)

	page := &common.PageInfo{Page: 1, PageSize: 20}
	users, _, err := GetAllUsers(page)
	require.NoError(t, err)
	var customer *User
	for _, user := range users {
		if user.Id == 10 {
			customer = user
			break
		}
	}
	require.NotNil(t, customer)
	require.Equal(t, "agent-a", customer.AgentUsername)
	require.Equal(t, "Agent A", customer.AgentDisplayName)
}

func TestUpdateAgentCustomerGroupRatiosRejectsValueBelowAgentCost(t *testing.T) {
	withAgentTestDatabase(t)
	agent := &User{Username: "agent-a", Password: "password", Status: common.UserStatusEnabled}
	require.NoError(t, CreateAgent(agent))
	require.NoError(t, UpdateAgentGroupPricing(agent.Id, map[string]float64{"default": 0.8, "vip": 1}, nil))
	customer := &User{Username: "customer-a", Password: "password"}
	require.NoError(t, CreateAgentCustomer(agent.Id, customer))

	err := UpdateAgentCustomerGroupRatios(agent.Id, customer.Id, map[string]float64{"default": 0.79})
	require.ErrorIs(t, err, ErrAgentGroupRatioBelowCost)

	ratios, getErr := GetAgentCustomerGroupRatios(agent.Id, customer.Id)
	require.NoError(t, getErr)
	require.Equal(t, 0.8, ratios["default"])
}

func TestUpdateAgentCustomerGroupRatiosAllowsValueAtOrAboveAgentCost(t *testing.T) {
	withAgentTestDatabase(t)
	agent := &User{Username: "agent-a", Password: "password", Status: common.UserStatusEnabled}
	require.NoError(t, CreateAgent(agent))
	require.NoError(t, UpdateAgentGroupPricing(agent.Id, map[string]float64{"default": 0.8, "vip": 1}, nil))
	customer := &User{Username: "customer-a", Password: "password"}
	require.NoError(t, CreateAgentCustomer(agent.Id, customer))

	require.NoError(t, UpdateAgentCustomerGroupRatios(agent.Id, customer.Id, map[string]float64{"default": 0.8, "vip": 1.5}))
	ratios, err := GetAgentCustomerGroupRatios(agent.Id, customer.Id)
	require.NoError(t, err)
	require.Equal(t, 0.8, ratios["default"])
	require.Equal(t, 1.5, ratios["vip"])
}

func TestUpdateAgentGroupRatiosRaisesExistingCustomerRatiosToNewCost(t *testing.T) {
	withAgentTestDatabase(t)
	agent := &User{Username: "agent-a", Password: "password", Status: common.UserStatusEnabled}
	require.NoError(t, CreateAgent(agent))
	require.NoError(t, UpdateAgentGroupPricing(agent.Id, map[string]float64{"default": 0.7, "vip": 0.8}, nil))
	customer := &User{Username: "customer-a", Password: "password"}
	require.NoError(t, CreateAgentCustomer(agent.Id, customer))
	require.NoError(t, UpdateAgentCustomerGroupRatios(agent.Id, customer.Id, map[string]float64{"default": 0.9, "vip": 1.2}))

	require.NoError(t, UpdateAgentGroupPricing(agent.Id, map[string]float64{"default": 1, "vip": 0.6}, nil))
	ratios, err := GetAgentCustomerGroupRatios(agent.Id, customer.Id)
	require.NoError(t, err)
	require.Equal(t, 1.0, ratios["default"])
	require.Equal(t, 1.2, ratios["vip"])
}

func TestResolveAgentCustomerGroupRatioUsesStoredAbsoluteRatio(t *testing.T) {
	raw, err := encodeAgentGroupRatios(map[string]float64{"default": 0.65})
	require.NoError(t, err)
	require.Equal(t, 0.65, ResolveAgentCustomerGroupRatio(raw, "default", 2.5))
	require.Equal(t, 2.5, ResolveAgentCustomerGroupRatio(raw, "missing", 2.5))
}

func TestAgentCustomerOwnershipAndQuotaTransfer(t *testing.T) {
	withAgentTestDatabase(t)
	agentID, otherAgentID, customerID := 1, 2, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Quota: 1000, AgentMinRatio: 1.2},
		{Id: otherAgentID, Username: "agent-b", Password: "hash", AffCode: "a2", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Quota: 1000, AgentMinRatio: 1},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Quota: 0, AgentId: &agentID, AgentRatio: 1.2},
	}).Error)

	_, err := GetAgentCustomer(otherAgentID, customerID)
	require.ErrorIs(t, err, ErrAgentCustomerDenied)
	result, err := TransferAgentQuota(agentID, customerID, agentID, 300, AgentQuotaAllocate, "req-1")
	require.NoError(t, err)
	require.Equal(t, 700, result.AgentQuota)
	require.Equal(t, 300, result.CustomerQuota)
	// The same idempotency key must not allocate twice.
	retry, err := TransferAgentQuota(agentID, customerID, agentID, 300, AgentQuotaAllocate, "req-1")
	require.NoError(t, err)
	require.Equal(t, result.Ledger.Id, retry.Ledger.Id)
	_, err = TransferAgentQuota(agentID, customerID, agentID, 301, AgentQuotaAllocate, "req-1")
	require.ErrorIs(t, err, ErrAgentQuotaIdempotencyConflict)
	var agent, customer User
	require.NoError(t, DB.First(&agent, agentID).Error)
	require.NoError(t, DB.First(&customer, customerID).Error)
	require.Equal(t, 700, agent.Quota)
	require.Equal(t, 300, customer.Quota)
}

func TestListAgentQuotaLedgersReturnsUsernameFiltersAndPaginates(t *testing.T) {
	withAgentTestDatabase(t)
	agentA, agentB := 1, 2
	require.NoError(t, DB.Create(&[]User{
		{Id: agentA, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: agentB, Username: "agent-b", Password: "hash", AffCode: "a2", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: 10, Username: "alice", DisplayName: "Alice Customer", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, AgentId: &agentA},
		{Id: 11, Username: "bob", DisplayName: "Bob Customer", Password: "hash", AffCode: "c2", Role: common.RoleCommonUser, AgentId: &agentA},
		{Id: 20, Username: "foreign", Password: "hash", AffCode: "c3", Role: common.RoleCommonUser, AgentId: &agentB},
	}).Error)
	require.NoError(t, DB.Create(&[]AgentQuotaLedger{
		{AgentId: agentA, CustomerUserId: 10, Operation: AgentQuotaAllocate, Amount: 100, OperatorId: agentA, CreatedAt: 1},
		{AgentId: agentA, CustomerUserId: 11, Operation: AgentQuotaReclaim, Amount: 50, OperatorId: agentA, CreatedAt: 2},
		{AgentId: agentA, CustomerUserId: 10, Operation: AgentQuotaOverride, Amount: 200, OperatorId: agentA, CreatedAt: 3},
		{AgentId: agentB, CustomerUserId: 20, Operation: AgentQuotaAllocate, Amount: 999, OperatorId: agentB, CreatedAt: 4},
	}).Error)

	rows, total, err := ListAgentQuotaLedgers(agentA, nil, AgentQuotaLedgerFilter{}, 0, 2)
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Len(t, rows, 2)
	require.Equal(t, []string{"alice", "bob"}, []string{rows[0].CustomerUsername, rows[1].CustomerUsername})

	filtered, filteredTotal, err := ListAgentQuotaLedgers(agentA, nil, AgentQuotaLedgerFilter{Keyword: "Alice", Operation: AgentQuotaOverride}, 0, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), filteredTotal)
	require.Len(t, filtered, 1)
	require.Equal(t, "alice", filtered[0].CustomerUsername)
	require.Equal(t, AgentQuotaOverride, filtered[0].Operation)
}

func TestGetAgentCustomerRatioIsScopedAndBounded(t *testing.T) {
	withAgentTestDatabase(t)
	agentID, customerID, otherCustomerID := 1, 10, 11
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID, AgentRatio: 1.5},
		{Id: otherCustomerID, Username: "customer-b", Password: "hash", AffCode: "c2", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentRatio: 8},
	}).Error)
	require.Equal(t, 1.5, GetAgentCustomerRatio(customerID))
	require.Equal(t, 1.0, GetAgentCustomerRatio(otherCustomerID))
}

func TestTransferAgentQuotaRejectsOverspend(t *testing.T) {
	withAgentTestDatabase(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Quota: 100},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID},
	}).Error)
	_, err := TransferAgentQuota(agentID, customerID, agentID, 101, AgentQuotaAllocate, "")
	require.Error(t, err)
	var ledgerCount int64
	require.NoError(t, DB.Model(&AgentQuotaLedger{}).Count(&ledgerCount).Error)
	require.Zero(t, ledgerCount)
}

func TestTransferAgentQuotaOverrideKeepsBalancesConsistent(t *testing.T) {
	withAgentTestDatabase(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Quota: 700},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Quota: 300, AgentId: &agentID},
	}).Error)

	increase, err := TransferAgentQuota(agentID, customerID, agentID, 500, AgentQuotaOverride, "override-increase")
	require.NoError(t, err)
	require.Equal(t, 500, increase.AgentQuota)
	require.Equal(t, 500, increase.CustomerQuota)
	require.Equal(t, 200, increase.Ledger.AgentBefore-increase.Ledger.AgentAfter)

	retry, err := TransferAgentQuota(agentID, customerID, agentID, 500, AgentQuotaOverride, "override-increase")
	require.NoError(t, err)
	require.False(t, retry.Created)
	require.Equal(t, increase.Ledger.Id, retry.Ledger.Id)
	_, err = TransferAgentQuota(agentID, customerID, agentID, 499, AgentQuotaOverride, "override-increase")
	require.ErrorIs(t, err, ErrAgentQuotaIdempotencyConflict)

	decrease, err := TransferAgentQuota(agentID, customerID, agentID, 100, AgentQuotaOverride, "override-decrease")
	require.NoError(t, err)
	require.Equal(t, 900, decrease.AgentQuota)
	require.Equal(t, 100, decrease.CustomerQuota)

	zero, err := TransferAgentQuota(agentID, customerID, agentID, 0, AgentQuotaOverride, "override-zero")
	require.NoError(t, err)
	require.Equal(t, 1000, zero.AgentQuota)
	require.Zero(t, zero.CustomerQuota)

	var agent, customer User
	require.NoError(t, DB.First(&agent, agentID).Error)
	require.NoError(t, DB.First(&customer, customerID).Error)
	require.Equal(t, 1000, agent.Quota)
	require.Zero(t, customer.Quota)
}

func TestTransferAgentQuotaOverrideCurrentBalanceCreatesStableLedger(t *testing.T) {
	withAgentTestDatabase(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Quota: 700},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Quota: 300, AgentId: &agentID},
	}).Error)

	result, err := TransferAgentQuota(agentID, customerID, agentID, 300, AgentQuotaOverride, "override-same")
	require.NoError(t, err)
	require.True(t, result.Created)
	require.Equal(t, 700, result.AgentQuota)
	require.Equal(t, 300, result.CustomerQuota)
	require.Equal(t, result.Ledger.AgentBefore, result.Ledger.AgentAfter)
	require.Equal(t, result.Ledger.CustomerBefore, result.Ledger.CustomerAfter)

	retry, err := TransferAgentQuota(agentID, customerID, agentID, 300, AgentQuotaOverride, "override-same")
	require.NoError(t, err)
	require.False(t, retry.Created)
	require.Equal(t, result.Ledger.Id, retry.Ledger.Id)
}

func TestTransferAgentQuotaOverrideRejectsAgentOverspend(t *testing.T) {
	withAgentTestDatabase(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Quota: 100},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Quota: 50, AgentId: &agentID},
	}).Error)

	_, err := TransferAgentQuota(agentID, customerID, agentID, 151, AgentQuotaOverride, "override-overspend")
	require.ErrorContains(t, err, "代理商余额不足")

	var agent, customer User
	require.NoError(t, DB.First(&agent, agentID).Error)
	require.NoError(t, DB.First(&customer, customerID).Error)
	require.Equal(t, 100, agent.Quota)
	require.Equal(t, 50, customer.Quota)
	var ledgerCount int64
	require.NoError(t, DB.Model(&AgentQuotaLedger{}).Count(&ledgerCount).Error)
	require.Zero(t, ledgerCount)
}

func TestTransferAgentQuotaReclaimIncludesPendingCustomerConsumption(t *testing.T) {
	withAgentTestDatabase(t)
	withAgentBatchQuotaUpdates(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Quota: 700},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Quota: 300, AgentId: &agentID},
	}).Error)
	addNewRecord(BatchUpdateTypeUserQuota, customerID, -200)

	_, err := TransferAgentQuota(agentID, customerID, agentID, 101, AgentQuotaReclaim, "pending-customer")
	require.ErrorContains(t, err, "客户余额不足")

	result, err := TransferAgentQuota(agentID, customerID, agentID, 100, AgentQuotaReclaim, "pending-customer-valid")
	require.NoError(t, err)
	require.Equal(t, 800, result.AgentQuota)
	require.Zero(t, result.CustomerQuota)
	var agent, customer User
	require.NoError(t, DB.First(&agent, agentID).Error)
	require.NoError(t, DB.First(&customer, customerID).Error)
	require.Equal(t, 800, agent.Quota)
	require.Zero(t, customer.Quota)
	batchUpdateLocks[BatchUpdateTypeUserQuota].Lock()
	_, pending := batchUpdateStores[BatchUpdateTypeUserQuota][customerID]
	batchUpdateLocks[BatchUpdateTypeUserQuota].Unlock()
	require.False(t, pending)
}

func TestTransferAgentQuotaAllocateIncludesPendingAgentConsumption(t *testing.T) {
	withAgentTestDatabase(t)
	withAgentBatchQuotaUpdates(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Quota: 700},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID},
	}).Error)
	addNewRecord(BatchUpdateTypeUserQuota, agentID, -600)

	_, err := TransferAgentQuota(agentID, customerID, agentID, 101, AgentQuotaAllocate, "pending-agent")
	require.ErrorContains(t, err, "代理商余额不足")

	result, err := TransferAgentQuota(agentID, customerID, agentID, 100, AgentQuotaAllocate, "pending-agent-valid")
	require.NoError(t, err)
	require.Zero(t, result.AgentQuota)
	require.Equal(t, 100, result.CustomerQuota)
}

func TestTransferAgentQuotaIdempotentReplayFlushesPendingConsumption(t *testing.T) {
	withAgentTestDatabase(t)
	withAgentBatchQuotaUpdates(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Quota: 700},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Quota: 300, AgentId: &agentID},
	}).Error)
	created, err := TransferAgentQuota(agentID, customerID, agentID, 100, AgentQuotaAllocate, "replay-pending")
	require.NoError(t, err)
	require.True(t, created.Created)
	addNewRecord(BatchUpdateTypeUserQuota, customerID, -25)

	replayed, err := TransferAgentQuota(agentID, customerID, agentID, 100, AgentQuotaAllocate, "replay-pending")
	require.NoError(t, err)
	require.False(t, replayed.Created)
	var customer User
	require.NoError(t, DB.First(&customer, customerID).Error)
	require.Equal(t, 375, customer.Quota)
}

func TestAgentBalancesBypassProcessLocalBatchUpdates(t *testing.T) {
	withAgentTestDatabase(t)
	withAgentBatchQuotaUpdates(t)
	agentID, customerID, regularUserID := 1, 10, 20
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Quota: 700},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Quota: 300, AgentId: &agentID},
		{Id: regularUserID, Username: "regular-a", Password: "hash", AffCode: "r1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Quota: 300},
	}).Error)

	require.NoError(t, DecreaseUserQuota(agentID, 100, false))
	require.NoError(t, DecreaseUserQuota(customerID, 100, false))
	require.NoError(t, DecreaseUserQuota(regularUserID, 100, false))
	var agent, customer, regular User
	require.NoError(t, DB.First(&agent, agentID).Error)
	require.NoError(t, DB.First(&customer, customerID).Error)
	require.NoError(t, DB.First(&regular, regularUserID).Error)
	require.Equal(t, 600, agent.Quota)
	require.Equal(t, 200, customer.Quota)
	require.Equal(t, 300, regular.Quota)
	batchUpdateLocks[BatchUpdateTypeUserQuota].Lock()
	require.Equal(t, -100, batchUpdateStores[BatchUpdateTypeUserQuota][regularUserID])
	_, agentPending := batchUpdateStores[BatchUpdateTypeUserQuota][agentID]
	_, customerPending := batchUpdateStores[BatchUpdateTypeUserQuota][customerID]
	batchUpdateLocks[BatchUpdateTypeUserQuota].Unlock()
	require.False(t, agentPending)
	require.False(t, customerPending)
}

func TestTransferAgentQuotaPreventsConcurrentOverspend(t *testing.T) {
	withAgentTestDatabase(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Quota: 1000},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID},
	}).Error)

	start := make(chan struct{})
	errors := make(chan error, 2)
	var waitGroup sync.WaitGroup
	for _, requestKey := range []string{"concurrent-1", "concurrent-2"} {
		waitGroup.Add(1)
		go func(key string) {
			defer waitGroup.Done()
			<-start
			_, err := TransferAgentQuota(agentID, customerID, agentID, 700, AgentQuotaAllocate, key)
			errors <- err
		}(requestKey)
	}
	close(start)
	waitGroup.Wait()
	close(errors)

	successCount := 0
	for err := range errors {
		if err == nil {
			successCount++
		}
	}
	require.Equal(t, 1, successCount)
	var agent, customer User
	require.NoError(t, DB.First(&agent, agentID).Error)
	require.NoError(t, DB.First(&customer, customerID).Error)
	require.Equal(t, 300, agent.Quota)
	require.Equal(t, 700, customer.Quota)
	var ledgerCount int64
	require.NoError(t, DB.Model(&AgentQuotaLedger{}).Count(&ledgerCount).Error)
	require.Equal(t, int64(1), ledgerCount)
}

func TestAgentRoleCannotBeDemotedWithCustomers(t *testing.T) {
	withAgentTestDatabase(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID},
	}).Error)
	agent := User{Id: agentID}
	require.Error(t, agent.UpdateRole(common.RoleCommonUser))
	var saved User
	require.NoError(t, DB.First(&saved, agentID).Error)
	require.Equal(t, common.RoleAgentUser, saved.Role)
}

func TestAgentRoleCannotBeDemotedWithBalance(t *testing.T) {
	withAgentTestDatabase(t)
	agent := User{Id: 1, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Quota: 100}
	require.NoError(t, DB.Create(&agent).Error)

	require.ErrorIs(t, agent.UpdateRole(common.RoleCommonUser), ErrAgentHasQuota)
	var saved User
	require.NoError(t, DB.First(&saved, agent.Id).Error)
	require.Equal(t, common.RoleAgentUser, saved.Role)
	require.Equal(t, 100, saved.Quota)
}

func TestAgentCustomerRoleCannotBeChangedByGenericUserManagement(t *testing.T) {
	withAgentTestDatabase(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID},
	}).Error)

	customer := User{Id: customerID}
	require.ErrorIs(t, customer.UpdateRole(common.RoleAdminUser), ErrAgentCustomerRole)
	customer = User{Id: customerID, Username: "customer-a", DisplayName: "Customer A", Role: common.RoleSalesUser}
	require.ErrorIs(t, customer.Edit(false), ErrAgentCustomerRole)

	var saved User
	require.NoError(t, DB.First(&saved, customerID).Error)
	require.Equal(t, common.RoleCommonUser, saved.Role)
	require.Equal(t, &agentID, saved.AgentId)
}

func TestUpdateAgentProfileRejectsMinimumAboveExistingCustomerRatio(t *testing.T) {
	withAgentTestDatabase(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, AgentMinRatio: 1},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID, AgentRatio: 1.2},
	}).Error)
	require.Error(t, UpdateAgentProfile(agentID, "Agent A", common.UserStatusEnabled, 1.3))
	var saved User
	require.NoError(t, DB.First(&saved, agentID).Error)
	require.Equal(t, 1.0, saved.AgentMinRatio)
}

func TestCreateAgentCustomerDoesNotApplyRegistrationBonus(t *testing.T) {
	withAgentTestDatabase(t)
	previousQuotaForNewUser := common.QuotaForNewUser
	common.QuotaForNewUser = 999
	t.Cleanup(func() { common.QuotaForNewUser = previousQuotaForNewUser })
	agentID := 1
	require.NoError(t, DB.Create(&User{
		Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser,
		Status: common.UserStatusEnabled, AgentMinRatio: 1,
	}).Error)
	customer := &User{Username: "customer-a", Password: "password", AgentRatio: 1}
	require.NoError(t, CreateAgentCustomer(agentID, customer))
	require.Zero(t, customer.Quota)
}

func TestAgentWithCustomersCannotBeDeleted(t *testing.T) {
	withAgentTestDatabase(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID},
	}).Error)

	require.ErrorIs(t, DeleteUserById(agentID), ErrAgentHasCustomers)
	require.ErrorIs(t, HardDeleteUserById(agentID), ErrAgentHasCustomers)
	var saved User
	require.NoError(t, DB.First(&saved, agentID).Error)
	require.Equal(t, common.RoleAgentUser, saved.Role)
}

func TestAgentWithBalanceCannotBeDeleted(t *testing.T) {
	withAgentTestDatabase(t)
	agent := User{Id: 1, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled, Quota: 100}
	require.NoError(t, DB.Create(&agent).Error)

	require.ErrorIs(t, DeleteUserById(agent.Id), ErrAgentHasQuota)
	require.ErrorIs(t, HardDeleteUserById(agent.Id), ErrAgentHasQuota)
}

func TestAgentWithSoftDeletedCustomerCannotBeDeleted(t *testing.T) {
	withAgentTestDatabase(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AgentId: &agentID},
	}).Error)
	require.NoError(t, DB.Delete(&User{}, customerID).Error)

	require.ErrorIs(t, HardDeleteUserById(agentID), ErrAgentHasCustomers)
}

func TestAgentCustomerWithBalanceCannotBeDeleted(t *testing.T) {
	withAgentTestDatabase(t)
	agentID, customerID := 1, 10
	require.NoError(t, DB.Create(&[]User{
		{Id: agentID, Username: "agent-a", Password: "hash", AffCode: "a1", Role: common.RoleAgentUser, Status: common.UserStatusEnabled},
		{Id: customerID, Username: "customer-a", Password: "hash", AffCode: "c1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Quota: 100, AgentId: &agentID},
	}).Error)

	require.ErrorIs(t, DeleteAgentCustomer(agentID, customerID), ErrAgentCustomerHasQuota)
	var saved User
	require.NoError(t, DB.First(&saved, customerID).Error)
	require.Equal(t, 100, saved.Quota)
}
