package controller

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

var errInvalidAgentReportingUserId = errors.New("客户用户 ID 无效")

// getAgentReportingUserIds resolves the requested reporting scope and applies
// the ownership check before any log or billing query is executed.
func getAgentReportingUserIds(c *gin.Context) ([]int, bool) {
	agentID := c.GetInt("id")
	if raw := c.Query("user_id"); raw != "" {
		customerID, err := strconv.Atoi(raw)
		if err != nil || customerID <= 0 {
			common.ApiError(c, errInvalidAgentReportingUserId)
			return nil, false
		}
		if _, err := model.GetAgentCustomer(agentID, customerID); err != nil {
			if errors.Is(err, model.ErrAgentCustomerDenied) {
				c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "无权查看该客户数据"})
			} else {
				common.ApiError(c, err)
			}
			return nil, false
		}
		return []int{customerID}, true
	}

	userIDs, err := model.ListAgentCustomerIDs(agentID)
	if err != nil {
		common.ApiError(c, err)
		return nil, false
	}
	return userIDs, true
}

// GetAgentCustomerOptions lists the identities available to an agent's
// reporting filters. The response contains no credentials or pricing data.
func GetAgentCustomerOptions(c *gin.Context) {
	customers, err := model.ListAgentCustomerOptions(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, customers)
}

// GetAgentCustomerLogs returns only logs belonging to the authenticated agent's
// customers. model.GetManagedUserLogs applies the regular-user redaction pass.
func GetAgentCustomerLogs(c *gin.Context) {
	page := common.GetPageQuery(c)
	userIDs, ok := getAgentReportingUserIds(c)
	if !ok {
		return
	}
	logType, _ := strconv.Atoi(c.Query("type"))
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	logs, total, err := model.GetManagedUserLogs(
		userIDs,
		logType,
		startTimestamp,
		endTimestamp,
		c.Query("model_name"),
		c.Query("token_name"),
		page.GetStartIdx(),
		page.GetPageSize(),
		c.Query("group"),
		c.Query("request_id"),
		c.Query("upstream_request_id"),
	)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(logs)
	common.ApiSuccess(c, page)
}

// GetAgentCustomerLogsStat returns aggregate usage for the same ownership
// scope as GetAgentCustomerLogs.
func GetAgentCustomerLogsStat(c *gin.Context) {
	userIDs, ok := getAgentReportingUserIds(c)
	if !ok {
		return
	}
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	stat, err := model.SumUsedQuotaByUserIds(userIDs, startTimestamp, endTimestamp, c.Query("model_name"), c.Query("token_name"), c.Query("group"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": stat})
}

// GetAgentCustomerCostStatistics reuses the non-admin cost-statistics path so
// channel and administrator-only fields remain hidden from agents.
func GetAgentCustomerCostStatistics(c *gin.Context) {
	userIDs, ok := getAgentReportingUserIds(c)
	if !ok {
		return
	}
	handleCostStatisticsForUsers(c, userIDs)
}

func GetAgentQuotaDates(c *gin.Context) {
	userIDs, ok := getAgentReportingUserIds(c)
	if !ok {
		return
	}
	startTimestamp, endTimestamp, ok := parseAgentDashboardRange(c)
	if !ok {
		return
	}
	dates, err := model.GetQuotaDataByUserIds(userIDs, startTimestamp, endTimestamp)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, dates)
}

func GetAgentTokenQuotaDates(c *gin.Context) {
	userIDs, ok := getAgentReportingUserIds(c)
	if !ok {
		return
	}
	startTimestamp, endTimestamp, ok := parseAgentDashboardRange(c)
	if !ok {
		return
	}
	dates, err := model.GetQuotaDataGroupByUserTokens(userIDs, startTimestamp, endTimestamp)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, dates)
}

func parseAgentDashboardRange(c *gin.Context) (int64, int64, bool) {
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	if endTimestamp <= 0 {
		endTimestamp = time.Now().Unix()
	}
	if startTimestamp <= 0 {
		startTimestamp = endTimestamp - maxDashboardChannelStatsRangeSeconds
	}
	if endTimestamp < startTimestamp || endTimestamp-startTimestamp > maxDashboardChannelStatsRangeSeconds {
		common.ApiError(c, errors.New("时间跨度不能超过 31 天"))
		return 0, 0, false
	}
	return startTimestamp, endTimestamp, true
}
