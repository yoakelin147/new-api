package controller

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

type routingChannelOption struct {
	ID     int    `json:"id" gorm:"column:id"`
	Name   string `json:"name"`
	Group  string `json:"group"`
	Status int    `json:"status"`
}

func getManagedRoutingUser(c *gin.Context) (*model.User, error) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return nil, fmt.Errorf("无效的用户 ID")
	}
	user, err := model.GetUserById(id, false)
	if err != nil {
		return nil, err
	}
	if !canManageTargetRole(c.GetInt("role"), user.Role) {
		return nil, fmt.Errorf("无权修改该用户的优先渠道")
	}
	return user, nil
}

func GetUserGroupChannelPreferences(c *gin.Context) {
	user, err := getManagedRoutingUser(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	preferences, err := model.ParseUserGroupChannelPreferences(user.GroupChannelPreferences)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	groups := service.GetUserUsableGroups(user.Group)
	for group := range groups {
		if group == "auto" || !ratio_setting.ContainsGroupRatio(group) {
			delete(groups, group)
		}
	}
	channels := []routingChannelOption{}
	// Query a projection so channel credentials cannot enter the response.
	if err := model.DB.Model(&model.Channel{}).Select([]string{"id", "name", "group", "status"}).Order("id").Find(&channels).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	filtered := []routingChannelOption{}
	for _, channel := range channels {
		for _, group := range strings.Split(channel.Group, ",") {
			if _, ok := groups[group]; ok {
				filtered = append(filtered, channel)
				break
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"preferences": preferences, "groups": groups, "channels": filtered}})
}

func UpdateUserGroupChannelPreferences(c *gin.Context) {
	user, err := getManagedRoutingUser(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var request struct {
		Preferences *map[string]json.RawMessage `json:"preferences"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || request.Preferences == nil {
		common.ApiError(c, fmt.Errorf("preferences 必须为分组到渠道 ID 的对象，清空请传 {}"))
		return
	}
	encoded, err := common.Marshal(*request.Preferences)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	preferences, err := model.ParseUserGroupChannelPreferences(string(encoded))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	groups := service.GetUserUsableGroups(user.Group)
	for group, ids := range preferences {
		if _, ok := groups[group]; !ok || group == "auto" || !ratio_setting.ContainsGroupRatio(group) {
			common.ApiError(c, fmt.Errorf("分组 %s 不存在或未授权", group))
			return
		}
		seen := make(map[int]bool, len(ids))
		for _, id := range ids {
			if id <= 0 || seen[id] {
				common.ApiError(c, fmt.Errorf("分组 %s 包含无效或重复渠道 ID", group))
				return
			}
			channel, err := model.GetChannelById(id, false)
			if err != nil || channel == nil || !common.StringsContains(strings.Split(channel.Group, ","), group) {
				common.ApiError(c, fmt.Errorf("渠道 %d 不存在或不属于分组 %s", id, group))
				return
			}
			seen[id] = true
		}
	}
	if err := model.UpdateUserGroupChannelPreferences(user.Id, preferences); err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
}
