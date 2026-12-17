package controller

import (
	"net/http"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func AgentDashboard(c *gin.Context) {
	days, err := strconv.Atoi(c.DefaultQuery("days", "30"))
	dimension := c.DefaultQuery("dimension", "model")
	if err != nil || (days != 7 && days != 14 && days != 30) || (dimension != "model" && dimension != "customer" && dimension != "group") {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "统计维度或时间范围无效"})
		return
	}
	ids, ok := agentReportingIDs(c)
	if !ok {
		return
	}
	state := model.NewLogReadState(c.Request.Context())
	report, err := model.GetAgentDashboard(state, ids, dimension, days, time.Now())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if state.Source() != "" {
		c.Header("X-Log-Source", state.Source())
	}
	common.ApiSuccess(c, report)
}

func AgentOverview(c *gin.Context) {
	ctx := c.Request.Context()
	id := c.GetInt("id")
	db, err := model.AgentCustomerQuery(model.DB.WithContext(ctx), id, model.AgentCustomerFilter{})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var customers int64
	if err := db.Count(&customers).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	credits, err := model.GetAgentOverviewCredits(ctx, id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"customers": customers, "credits": credits})
}
