package controller

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

const (
	costStatisticsPeriodToday                         = "today"
	costStatisticsPeriodYesterday                     = "yesterday"
	costStatisticsPeriodWeek                          = "week"
	costStatisticsPeriodMonth                         = "month"
	costStatisticsPeriodLastMonth                     = "last_month"
	costStatisticsPeriodCustom                        = "custom"
	maxNonAdminCostStatisticsCustomRangeSeconds int64 = 31 * 24 * 60 * 60
)

func GetCostFilterOptions(c *gin.Context) {
	field, keyword := c.Query("field"), strings.TrimSpace(c.Query("q"))
	channel, errChannel := strconv.Atoi(c.DefaultQuery("channel", "0"))
	agent, errAgent := strconv.Atoi(c.DefaultQuery("agent_id", "0"))
	if !slices.Contains([]string{"model", "group", "channel", "agent_id", "username"}, field) || len([]rune(keyword)) > 255 || errChannel != nil || channel < 0 || errAgent != nil || agent < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "费用统计筛选参数无效"})
		return
	}
	options, err := model.AdminCostOptions(c.Request.Context(), field, keyword, channel, agent)
	if err != nil {
		common.ApiErrorMsg(c, "查询筛选选项失败")
		return
	}
	c.Header("Cache-Control", "private, no-store")
	common.ApiSuccess(c, options)
}

func GetCostStatistics(c *gin.Context) {
	handleCostStatistics(c, true)
}

func GetAgentReconciliation(c *gin.Context) {
	c.Set("agent_reconciliation", true)
	handleCostStatistics(c, false)
}

func GetSelfCostStatistics(c *gin.Context) {
	handleCostStatistics(c, false)
}

func GetManagedCostStatistics(c *gin.Context) {
	userIds, ok := getManagedCustomerIDs(c)
	if !ok {
		return
	}
	if userIds == nil {
		userIds = []int{}
	}
	handleCostStatisticsForUsers(c, userIds)
}

func handleCostStatistics(c *gin.Context, isAdmin bool) {
	handleCostStatisticsWithQuery(c, isAdmin, nil)
}

func handleCostStatisticsForUsers(c *gin.Context, userIds []int) {
	handleCostStatisticsWithQuery(c, false, userIds)
}

func handleCostStatisticsWithQuery(c *gin.Context, isAdmin bool, userIds []int) {
	data, err := queryCostStatistics(c, isAdmin, userIds)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !isAdmin {
		for _, row := range data.Items {
			row.AgentID = 0
		}
	}
	attachExportReceipt(c, data.StartTimestamp, data.EndTimestamp)
	if c.GetInt("role") == common.RoleAgentUser && c.Query("export") == "true" && (c.GetBool("agent_reconciliation") || userIds != nil) {
		action := "agent.bills_exported"
		if c.GetBool("agent_reconciliation") {
			action = "agent.reconciliation_exported"
		}
		recordAgentAudit(c, c.GetInt("id"), action, map[string]any{"start_timestamp": data.StartTimestamp, "end_timestamp": data.EndTimestamp, "count": data.Total})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": data})
}

type costStatisticsData struct {
	Options        *model.CostFilterOptions    `json:"options,omitempty"`
	Page           int                         `json:"page"`
	PageSize       int                         `json:"page_size"`
	Total          int                         `json:"total"`
	Items          []*model.CostStatisticsRow  `json:"items"`
	Summary        model.CostStatisticsSummary `json:"summary"`
	Period         string                      `json:"period"`
	Granularity    string                      `json:"granularity"`
	StartTimestamp int64                       `json:"start_timestamp"`
	EndTimestamp   int64                       `json:"end_timestamp"`
}

// Both the dashboard and customer bill use the same query and pagination.
func queryCostStatistics(c *gin.Context, isAdmin bool, userIds []int) (*costStatisticsData, error) {
	granularity, err := model.NormalizeCostStatisticsGranularity(c.Query("granularity"))
	if err != nil {
		return nil, err
	}
	pageInfo := common.GetPageQuery(c)
	exportAll := c.Query("export") == "true"
	startTimestamp, endTimestamp, period, err := resolveCostStatisticsPeriod(
		c.Query("period"),
		isAdmin,
		c.Query("start_timestamp"),
		c.Query("end_timestamp"),
	)
	if err != nil {
		return nil, err
	}
	logType := parseCostStatisticsLogType(c.Query("type"))
	channelId, _ := strconv.Atoi(c.Query("channel"))

	modelName := strings.TrimSpace(c.Query("model_name"))
	if len(modelName) >= 2 && !strings.Contains(modelName, "%") {
		modelName = "%" + modelName + "%"
	}

	query := model.CostStatisticsQuery{
		ReadState:      model.NewLogReadState(c.Request.Context()),
		UserId:         c.GetInt("id"),
		UserIds:        userIds,
		IsAdmin:        isAdmin,
		LogType:        logType,
		StartTimestamp: startTimestamp,
		EndTimestamp:   endTimestamp,
		Username:       c.Query("username"),
		TokenName:      c.Query("token_name"),
		ModelName:      modelName,
		ChannelId:      channelId,
		Group:          c.Query("group"),
		Granularity:    granularity,
	}

	if isAdmin && c.Query("agent_id") != "" {
		query.AgentID, err = strconv.Atoi(c.Query("agent_id"))
		if err != nil || query.AgentID <= 0 {
			return nil, errors.New("代理商 ID 无效")
		}
		if _, err := model.AgentGroupPolicies(query.AgentID); err != nil {
			return nil, err
		}
		ids, err := model.AgentCustomerScope(query.AgentID, 0)
		if err != nil {
			return nil, err
		}
		query.UserIds = append(ids, query.AgentID)
	}
	if isAdmin && c.Query("user_id") != "" {
		id, parseErr := strconv.Atoi(c.Query("user_id"))
		if parseErr != nil || id <= 0 {
			return nil, errInvalidManagedUserId
		}
		if query.AgentID == 0 || slices.Contains(query.UserIds, id) {
			query.UserIds = []int{id}
		} else {
			query.UserIds = []int{}
		}
	}
	if c.GetInt("role") == common.RoleAgentUser {
		query.HideTokenAudit = true
		if c.GetBool("agent_reconciliation") {
			query.AgentID = c.GetInt("id")
			query.AgentReconciliation = true
			ids, err := model.AgentCustomerScope(query.AgentID, 0)
			if err != nil {
				return nil, err
			}
			query.UserIds = append(ids, query.AgentID)
		}
	}
	if !exportAll && c.Query("options") == "1" {
		query.FilterOptions = &model.CostFilterOptions{Models: []string{}, Groups: []string{}, Tokens: []string{}}
	}
	query.ExportAll = exportAll
	startIdx := pageInfo.GetStartIdx()
	pageSize := pageInfo.GetPageSize()
	if exportAll {
		startIdx = 0
		pageSize = 0
	}
	rows, total, summary, err := model.GetCostStatistics(query, startIdx, pageSize)
	if err != nil {
		return nil, err
	}

	pageInfo.SetTotal(total)
	pageInfo.SetItems(rows)
	c.Header("X-Log-Source", query.ReadState.Source())
	return &costStatisticsData{
		Options: query.FilterOptions,
		Page:    pageInfo.Page, PageSize: pageInfo.PageSize, Total: total, Items: rows,
		Summary: summary, Period: period, Granularity: granularity, StartTimestamp: startTimestamp, EndTimestamp: endTimestamp,
	}, nil
}

func parseCostStatisticsLogType(raw string) int {
	switch raw {
	case "consume":
		return model.LogTypeConsume
	case "refund":
		return model.LogTypeRefund
	default:
		return model.LogTypeUnknown
	}
}

func resolveCostStatisticsPeriod(raw string, isAdmin bool, rawStart string, rawEnd string) (int64, int64, string, error) {
	now := time.Now()
	period := raw
	var start time.Time
	var end time.Time
	switch period {
	case costStatisticsPeriodYesterday:
		todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		start = todayStart.AddDate(0, 0, -1)
		end = todayStart.Add(-time.Second)
	case costStatisticsPeriodWeek:
		offset := (int(now.Weekday()) + 6) % 7
		start = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -offset)
		end = now
	case costStatisticsPeriodMonth:
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		end = now
	case costStatisticsPeriodLastMonth:
		thisMonthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		start = thisMonthStart.AddDate(0, -1, 0)
		end = thisMonthStart.Add(-time.Second)
	case costStatisticsPeriodCustom:
		startTimestamp, err := strconv.ParseInt(rawStart, 10, 64)
		if err != nil || startTimestamp <= 0 {
			return 0, 0, "", errors.New("invalid start time")
		}
		endTimestamp, err := strconv.ParseInt(rawEnd, 10, 64)
		if err != nil || endTimestamp <= 0 {
			return 0, 0, "", errors.New("invalid end time")
		}
		if endTimestamp < startTimestamp {
			return 0, 0, "", errors.New("end time must be later than start time")
		}
		if !isAdmin && endTimestamp-startTimestamp > maxNonAdminCostStatisticsCustomRangeSeconds {
			return 0, 0, "", errors.New("custom time range cannot exceed 31 days")
		}
		return startTimestamp, endTimestamp, period, nil
	default:
		period = costStatisticsPeriodToday
		start = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		end = now
	}
	return start.Unix(), end.Unix(), period, nil
}
