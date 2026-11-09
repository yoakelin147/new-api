package controller

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGroupRoutingAdminAuthorizationAndChannelProjection(t *testing.T) {
	oldDB, oldLogDB := model.DB, model.LOG_DB
	t.Cleanup(func() { model.DB, model.LOG_DB = oldDB, oldLogDB })
	db := setupTokenControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Channel{}, &model.Log{}))
	require.NoError(t, db.Create(&model.User{Id: 71, Username: "routing-user", Group: "default", Status: common.UserStatusEnabled, Role: common.RoleCommonUser}).Error)
	require.NoError(t, db.Create(&model.Channel{Id: 1, Name: "route", Group: "default", Key: "DO-NOT-EXPOSE", Status: common.ChannelStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.Channel{Id: 2, Name: "second-route", Group: "default", Key: "ALSO-DO-NOT-EXPOSE", Status: common.ChannelStatusEnabled}).Error)
	router := gin.New()
	role := common.RoleCommonUser
	router.Use(func(c *gin.Context) { c.Set("role", role); c.Set("id", 99) })
	router.GET("/user/:id/routing", GetUserGroupChannelPreferences)
	router.PUT("/user/:id/routing", UpdateUserGroupChannelPreferences)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/user/71/routing", nil))
	require.Contains(t, response.Body.String(), `"success":false`)
	role = common.RoleRootUser
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/user/71/routing", nil))
	require.Contains(t, response.Body.String(), `"success":true`)
	require.Contains(t, response.Body.String(), `"id":1`)
	require.NotContains(t, response.Body.String(), "DO-NOT-EXPOSE")
	require.NotContains(t, response.Body.String(), `"key"`)
	for _, body := range []string{`{"preferences":{"default":1}}`, `{"preferences":{"default":[1]}}`, `{"preferences":{"default":[2,1]}}`, `{"preferences":{}}`} {
		response = httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPut, "/user/71/routing", bytes.NewBufferString(body))
		request.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(response, request)
		require.Contains(t, response.Body.String(), `"success":true`)
		if body == `{"preferences":{"default":[2,1]}}` {
			cachedUser, err := model.GetUserCache(71)
			require.NoError(t, err)
			preferences, err := model.ParseUserGroupChannelPreferences(cachedUser.GroupChannelPreferences)
			require.NoError(t, err)
			require.Equal(t, []int{2, 1}, preferences["default"])
		}
	}
	for _, body := range []string{`{"preferences":{"unknown":1}}`, `{"preferences":{"default":99}}`, `{"preferences":{"default":[1,1]}}`, `{"preferences":{"default":[0]}}`, `{"preferences":{"default":"1"}}`, `{"preferences":null}`, `{}`} {
		response = httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPut, "/user/71/routing", bytes.NewBufferString(body))
		request.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(response, request)
		require.Contains(t, response.Body.String(), `"success":false`)
	}
}

func TestTokenGroupChainPersistsAndReturnsOrderedArray(t *testing.T) {
	oldDB, oldLogDB := model.DB, model.LOG_DB
	t.Cleanup(func() { model.DB, model.LOG_DB = oldDB, oldLogDB })
	db := setupTokenControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.User{}))
	require.NoError(t, db.Create(&model.User{Id: 70, Username: "token-routing", Group: "default", Role: common.RoleCommonUser}).Error)
	ratio := ratio_setting.GetGroupRatioSetting()
	oldRatios, oldUsable := ratio.GroupRatio.ReadAll(), ratio.GroupSpecialUsableGroup.ReadAll()
	ratio.GroupRatio.Set("chain-group", 0.5)
	ratio.GroupSpecialUsableGroup.Set("default", map[string]string{"chain-group": "test"})
	t.Cleanup(func() {
		ratio.GroupRatio.Clear()
		ratio.GroupRatio.AddAll(oldRatios)
		ratio.GroupSpecialUsableGroup.Clear()
		ratio.GroupSpecialUsableGroup.AddAll(oldUsable)
	})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Set("id", 70)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/token/", bytes.NewBufferString(`{"name":"chain-key","unlimited_quota":true,"group":"","group_chain":["chain-group","default"]}`))
	c.Request.Header.Set("Content-Type", "application/json")
	AddToken(c)
	require.Contains(t, response.Body.String(), `"success":true`)
	var token model.Token
	require.NoError(t, db.Where("user_id = ?", 70).First(&token).Error)
	groups, err := token.GetGroupChain()
	require.NoError(t, err)
	require.Equal(t, []string{"chain-group", "default"}, groups)
	encoded, err := common.Marshal(buildMaskedTokenResponse(&token))
	require.NoError(t, err)
	require.Contains(t, string(encoded), `"group_chain":["chain-group","default"]`)
	require.NotContains(t, string(encoded), token.Key)
	common.SetContextKey(c, constant.ContextKeyTokenGroupChain, groups)
	listGroups, err := getModelListGroups(c)
	require.NoError(t, err)
	require.Equal(t, groups, listGroups.ownerGroups)
}

func TestGroupChainDoesNotRetryAfterResponseOrCancellation(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	common.SetContextKey(c, constant.ContextKeyTokenGroupChain, []string{"default", "vip"})
	err := types.NewErrorWithStatusCode(errors.New("upstream failed"), types.ErrorCodeBadResponseStatusCode, http.StatusServiceUnavailable)
	c.Writer.WriteHeaderNow()
	require.False(t, shouldRetry(c, err, 10))
	common.SetContextKey(c, constant.ContextKeyTokenGroupChain, []string{})
	common.SetContextKey(c, constant.ContextKeyUserGroupChannelPreferences, `{"default":[2,1]}`)
	require.False(t, shouldRetry(c, err, 10), "single-group ordered channel routing must not retry after output starts")
	c, _ = gin.CreateTestContext(httptest.NewRecorder())
	requestContext, cancel := context.WithCancel(context.Background())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil).WithContext(requestContext)
	common.SetContextKey(c, constant.ContextKeyTokenGroupChain, []string{"default", "vip"})
	cancel()
	require.False(t, shouldRetry(c, err, 10))
}

func TestGroupChainTokenAuthAndDistributorUseActualGroup(t *testing.T) {
	oldDB, oldLogDB, oldMemory := model.DB, model.LOG_DB, common.MemoryCacheEnabled
	t.Cleanup(func() {
		model.DB, model.LOG_DB, common.MemoryCacheEnabled = oldDB, oldLogDB, oldMemory
		model.InitChannelCache()
	})
	db := setupTokenControllerTestDB(t)
	common.MemoryCacheEnabled = false
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Channel{}, &model.Ability{}))
	ratio := ratio_setting.GetGroupRatioSetting()
	oldRatios, oldUsable := ratio.GroupRatio.ReadAll(), ratio.GroupSpecialUsableGroup.ReadAll()
	t.Cleanup(func() {
		ratio.GroupRatio.Clear()
		ratio.GroupRatio.AddAll(oldRatios)
		ratio.GroupSpecialUsableGroup.Clear()
		ratio.GroupSpecialUsableGroup.AddAll(oldUsable)
	})
	ratio.GroupRatio.Set("chain-a", 0.1)
	ratio.GroupRatio.Set("chain-b", 1)
	ratio.GroupSpecialUsableGroup.Set("default", map[string]string{"chain-a": "a", "chain-b": "b"})
	require.NoError(t, db.Create(&model.User{Id: 80, Username: "route-pipeline", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default", GroupChannelPreferences: `{"chain-a":2}`}).Error)
	token := model.Token{UserId: 80, Key: "routingfixtureapikey", Status: common.TokenStatusEnabled, UnlimitedQuota: true, ExpiredTime: -1, GroupChain: `["chain-a","chain-b"]`}
	require.NoError(t, db.Create(&token).Error)
	for index, group := range []string{"chain-a", "chain-a", "chain-b"} {
		priority, weight := int64(100-index*10), uint(100)
		require.NoError(t, db.Create(&model.Channel{Id: index + 1, Type: constant.ChannelTypeOpenAI, Name: "fixture", Key: "upstream-fixture", Models: "pipeline-model", Group: group, Status: common.ChannelStatusEnabled, Priority: &priority, Weight: &weight}).Error)
		require.NoError(t, db.Create(&model.Ability{ChannelId: index + 1, Group: group, Model: "pipeline-model", Enabled: true, Priority: &priority, Weight: weight}).Error)
	}
	router := gin.New()
	router.POST("/v1/chat/completions", middleware.TokenAuth(), middleware.Distribute(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"group": common.GetContextKeyString(c, constant.ContextKeyUsingGroup), "channel": common.GetContextKeyInt(c, constant.ContextKeyChannelId)})
	})
	request := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"pipeline-model","messages":[{"role":"user","content":"fixture"}]}`))
		r.Header.Set("Authorization", "Bearer sk-routingfixtureapikey")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	w := request()
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"channel":2,"group":"chain-a"}`, w.Body.String())
	require.NoError(t, db.Model(&model.Token{}).Where("id = ?", token.Id).Update("group_chain", `["chain-b","chain-a"]`).Error)
	w = request()
	require.JSONEq(t, `{"channel":3,"group":"chain-b"}`, w.Body.String())
	require.NoError(t, db.Model(&model.Token{}).Where("id = ?", token.Id).Update("group_chain", `["private-not-authorized"]`).Error)
	require.Equal(t, http.StatusForbidden, request().Code)
}
