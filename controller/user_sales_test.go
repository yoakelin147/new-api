package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func userSalesRequest(t *testing.T, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(method, "/api/user/", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("id", 99)
	c.Set("role", common.RoleRootUser)
	if method == http.MethodPost {
		CreateUser(c)
	} else {
		UpdateUser(c)
	}
	return recorder
}

func seedUserSales(t *testing.T) {
	t.Helper()
	withManagedLogControllerDatabase(t)
	require.NoError(t, model.DB.Create(&[]model.User{
		{Id: 1, Username: "sales-a", AffCode: "s001", Role: common.RoleSalesUser},
		{Id: 2, Username: "sales-b", AffCode: "s002", Role: common.RoleSalesUser},
		{Id: 3, Username: "ordinary", AffCode: "c003", Role: common.RoleCommonUser},
	}).Error)
}

func customerSales(t *testing.T, id int) []int {
	t.Helper()
	ids := []int{}
	require.NoError(t, model.DB.Model(&model.ManagedUserRelation{}).
		Where("customer_user_id = ?", id).Order("manager_user_id").Pluck("manager_user_id", &ids).Error)
	return ids
}

func TestAdminUserSalesCreateAndEdit(t *testing.T) {
	seedUserSales(t)
	result := userSalesRequest(t, http.MethodPost, `{"username":"customer","password":"password123","role":1,"sales_user_ids":[1,2]}`)
	require.Contains(t, result.Body.String(), `"success":true`)
	var customer model.User
	require.NoError(t, model.DB.Where("username = ?", "customer").First(&customer).Error)
	require.Equal(t, []int{1, 2}, customerSales(t, customer.Id))
	for _, salesID := range []int{1, 2} {
		allowed, err := model.CanAccessManagedCustomer(salesID, customer.Id)
		require.NoError(t, err)
		require.True(t, allowed)
	}
	var original model.ManagedUserRelation
	require.NoError(t, model.DB.Where("manager_user_id = ? AND customer_user_id = ?", 2, customer.Id).First(&original).Error)
	require.Equal(t, 99, original.CreatedBy)

	for _, step := range []struct {
		suffix string
		want   []int
	}{
		{``, []int{1, 2}}, // Older clients preserve assignments.
		{`,"sales_user_ids":[2]`, []int{2}},
		{`,"sales_user_ids":[1,2]`, []int{1, 2}},
		{`,"sales_user_ids":[]`, []int{}},
	} {
		result = userSalesRequest(t, http.MethodPut, fmt.Sprintf(`{"id":%d,"username":"customer","display_name":"Updated","group":"default"%s}`, customer.Id, step.suffix))
		require.Contains(t, result.Body.String(), `"success":true`)
		require.Equal(t, step.want, customerSales(t, customer.Id))
		if len(step.want) > 0 {
			var kept model.ManagedUserRelation
			require.NoError(t, model.DB.First(&kept, original.Id).Error)
			require.Equal(t, original, kept)
		}
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/user/", nil)
		c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(customer.Id)}}
		c.Set("role", common.RoleRootUser)
		GetUser(c)
		var response struct {
			Data struct {
				SalesUserIds []int `json:"sales_user_ids"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
		require.Equal(t, step.want, response.Data.SalesUserIds)
	}
}

func TestAdminUserSalesInvalidAssignmentRollsBack(t *testing.T) {
	for _, ids := range []string{`[999]`, `[3]`, `[1,1]`, `[0]`, `[-1]`} {
		t.Run(ids, func(t *testing.T) {
			seedUserSales(t)
			result := userSalesRequest(t, http.MethodPost, fmt.Sprintf(`{"username":"invalid","password":"password123","sales_user_ids":%s}`, ids))
			require.Contains(t, result.Body.String(), `"success":false`)
			var count int64
			require.NoError(t, model.DB.Model(&model.User{}).Where("username = ?", "invalid").Count(&count).Error)
			require.Zero(t, count)

			require.NoError(t, model.AssignManagedCustomers(1, []int{3}, 99))
			result = userSalesRequest(t, http.MethodPut, fmt.Sprintf(`{"id":3,"username":"ordinary","display_name":"Must roll back","role":1,"sales_user_ids":%s}`, ids))
			require.Contains(t, result.Body.String(), `"success":false`)
			var saved model.User
			require.NoError(t, model.DB.First(&saved, 3).Error)
			require.Empty(t, saved.DisplayName)
			require.Equal(t, []int{1}, customerSales(t, 3))
		})
	}
}

func TestAdminUserSalesRoleChange(t *testing.T) {
	seedUserSales(t)
	require.NoError(t, model.AssignManagedCustomers(1, []int{3}, 99))
	result := userSalesRequest(t, http.MethodPut, `{"id":3,"username":"ordinary","role":5,"sales_user_ids":[2]}`)
	require.Contains(t, result.Body.String(), `"success":false`)
	require.Equal(t, []int{1}, customerSales(t, 3))
	result = userSalesRequest(t, http.MethodPut, `{"id":3,"username":"ordinary","role":5}`)
	require.Contains(t, result.Body.String(), `"success":true`)
	require.Empty(t, customerSales(t, 3))
	result = userSalesRequest(t, http.MethodPut, `{"id":1,"username":"sales-a","role":1,"sales_user_ids":[2]}`)
	require.Contains(t, result.Body.String(), `"success":true`)
	require.Equal(t, []int{2}, customerSales(t, 1))
}

func TestAdminUserSalesRouteRejectsNonAdmin(t *testing.T) {
	seedUserSales(t)
	for _, role := range []int{common.RoleCommonUser, common.RoleSalesUser} {
		router := gin.New()
		router.Use(sessions.Sessions("test", cookie.NewStore([]byte("user-sales-test-secret"))))
		router.Use(func(c *gin.Context) {
			session := sessions.Default(c)
			session.Set("id", 1)
			session.Set("username", "sales-a")
			session.Set("role", role)
			session.Set("status", common.UserStatusEnabled)
		})
		router.PUT("/api/user/", middleware.AdminAuth(), UpdateUser)
		router.POST("/api/user/", middleware.AdminAuth(), CreateUser)
		router.GET("/api/user/:id", middleware.AdminAuth(), GetUser)
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodGet} {
			path := "/api/user/"
			if method == http.MethodGet {
				path += "3"
			}
			request := httptest.NewRequest(method, path, strings.NewReader(`{"id":3,"username":"forbidden","password":"password123","sales_user_ids":[1,2]}`))
			request.Header.Set("New-Api-User", "1")
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			require.Contains(t, recorder.Body.String(), `"success":false`)
		}
	}
	require.Empty(t, customerSales(t, 3))
}

func TestAgentSalesAssignmentIncludesNewCustomersAndRevokesInheritedScope(t *testing.T) {
	seedUserSales(t)
	response := userSalesRequest(t, http.MethodPost, `{"username":"reseller","password":"password123","role":6,"sales_user_ids":[1]}`)
	require.Contains(t, response.Body.String(), `"success":true`)
	var agent model.User
	require.NoError(t, model.DB.Where("username = ?", "reseller").First(&agent).Error)
	buyer, err := model.CreateAgentCustomer(agent.Id, "buyer", "password123", "default", "")
	require.NoError(t, err)
	require.Empty(t, customerSales(t, buyer.Id))
	getCustomer := func() string {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/user/%d", buyer.Id), nil)
		c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(buyer.Id)}}
		c.Set("role", common.RoleRootUser)
		GetUser(c)
		return w.Body.String()
	}
	require.Contains(t, getCustomer(), `"inherited_sales_user_ids":[1]`)
	require.Contains(t, getCustomer(), `"sales_user_ids":[]`)
	customers, err := model.ListManagedCustomers(1)
	require.NoError(t, err)
	require.Equal(t, []model.ManagedCustomerSummary{{Id: buyer.Id, Username: "buyer", DisplayName: "buyer", Status: 1, AgentName: "reseller"}}, customers)
	allowed, err := model.CanAccessManagedCustomer(1, buyer.Id)
	require.NoError(t, err)
	require.True(t, allowed)
	allowed, err = model.CanAccessManagedCustomer(2, buyer.Id)
	require.NoError(t, err)
	require.False(t, allowed)
	require.NoError(t, model.AssignManagedCustomers(2, []int{agent.Id}, 99))
	require.NoError(t, model.RemoveManagedCustomer(1, agent.Id))
	require.Contains(t, getCustomer(), `"inherited_sales_user_ids":[2]`)
	require.Empty(t, customerSales(t, buyer.Id))
	for _, tc := range []struct{ manager, count int }{{1, 0}, {2, 2}} {
		subjects, err := model.ManagedLogSubjectIDs(tc.manager, 0)
		require.NoError(t, err)
		require.Len(t, subjects, tc.count)
	}
	require.NoError(t, model.AssignManagedCustomers(1, []int{buyer.Id}, 99))
	ids, err := model.GetManagedCustomerIds(1)
	require.NoError(t, err)
	require.Equal(t, []int{buyer.Id}, ids)
	response = userSalesRequest(t, http.MethodPut, fmt.Sprintf(`{"id":%d,"username":"reseller","display_name":"Reseller","role":6,"group":"default","sales_user_ids":[]}`, agent.Id))
	require.Contains(t, response.Body.String(), `"success":true`)
	require.NotContains(t, getCustomer(), `"inherited_sales_user_ids"`)
	require.Contains(t, getCustomer(), `"sales_user_ids":[1]`)
	require.NoError(t, model.RemoveManagedCustomer(1, buyer.Id))
	allowed, err = model.CanAccessManagedCustomer(1, buyer.Id)
	require.NoError(t, err)
	require.False(t, allowed)
}
