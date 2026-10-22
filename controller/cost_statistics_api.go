package controller

import (
	"math"
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// GetTokenCostStatistics reuses the dashboard's self query, including exports.
// Validate pagination before the shared helper calculates SQL/slice offsets.
func GetTokenCostStatistics(c *gin.Context) {
	if _, err := model.NormalizeCostStatisticsGranularity(c.Query("granularity")); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	for _, key := range []string{"user_id", "username", "channel"} {
		if c.Query(key) != "" {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"success": false, "message": "only the authenticated user's cost statistics can be queried"})
			return
		}
	}
	for _, key := range []string{"p", "page_size", "ps", "size"} {
		if raw, exists := c.GetQuery(key); exists {
			value, err := strconv.Atoi(raw)
			if err != nil || value < 1 || (key != "p" && value > 100) {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid pagination: p must be positive and page_size must be between 1 and 100"})
				return
			}
		}
	}
	page := common.GetPageQuery(c)
	if page.Page > math.MaxInt/page.PageSize {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"success": false, "message": "page is too large"})
		return
	}
	switch c.Query("type") {
	case "", "all", "consume", "refund":
	default:
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"success": false, "message": "type must be all, consume, or refund"})
		return
	}
	switch c.Query("period") {
	case "", costStatisticsPeriodToday, costStatisticsPeriodYesterday, costStatisticsPeriodWeek, costStatisticsPeriodMonth, costStatisticsPeriodLastMonth, costStatisticsPeriodCustom:
	default:
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid period"})
		return
	}
	switch c.Query("export") {
	case "", "false", "true":
	default:
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"success": false, "message": "export must be true or false"})
		return
	}
	// Resolve validation here to give external callers a standard 400 response.
	if _, _, _, err := resolveCostStatisticsPeriod(c.Query("period"), false, c.Query("start_timestamp"), c.Query("end_timestamp")); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	data, err := queryCostStatistics(c, false, nil)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.Set("customer_bill_success", true)
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": buildCustomerBill(data)})
}
