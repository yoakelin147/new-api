package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func GetSalesBalances(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	managerID := c.GetInt("id")
	if managerID <= 0 || c.GetInt("role") != common.RoleSalesUser {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	page := common.GetPageQuery(c)
	query := model.SalesBalanceQuery{
		Page: page.Page, PageSize: page.PageSize, Keyword: strings.TrimSpace(c.Query("keyword")),
		Kind: c.Query("kind"), Balance: c.Query("balance"), Order: c.Query("order"),
	}
	if raw, present := c.GetQuery("threshold"); present {
		threshold, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || threshold < 0 {
			common.ApiError(c, model.ErrSalesBalanceFilter)
			return
		}
		query.Threshold = common.GetPointer(int(threshold))
	}
	result, err := model.ListSalesBalances(c.Request.Context(), managerID, query)
	if errors.Is(err, model.ErrSalesBalanceFilter) {
		common.ApiError(c, err)
		return
	}
	if err != nil {
		common.SysError("failed to query sales balances: " + err.Error())
		common.ApiErrorMsg(c, "查询客户余额失败")
		return
	}
	for i := range result.Items {
		row := &result.Items[i]
		row.CustomerRef = accountRef(managerID, row.SubjectID, row.Username)
	}
	common.ApiSuccess(c, result)
}

func ChangeSalesBalanceThreshold(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	managerID := c.GetInt("id")
	if managerID <= 0 || c.GetInt("role") != common.RoleSalesUser {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	var input struct {
		Scope       string `json:"scope"`
		CustomerRef string `json:"customer_ref"`
		Threshold   *int   `json:"threshold"`
		Reset       bool   `json:"reset"`
	}
	// Require exactly one action. An explicit zero saves a threshold, it does not reset it.
	if c.ShouldBindJSON(&input) != nil || input.Reset == (input.Threshold != nil) {
		common.ApiError(c, model.ErrSalesBalanceFilter)
		return
	}
	subjectID := 0
	if input.Scope == "customer" {
		ids, err := accountIDs(c, []string{input.CustomerRef})
		if err != nil || len(ids) != 1 || ids[0] <= 0 {
			common.ApiError(c, model.ErrSalesBalanceScope)
			return
		}
		subjectID = ids[0]
	} else if input.Scope != "default" || input.CustomerRef != "" {
		common.ApiError(c, model.ErrSalesBalanceFilter)
		return
	}
	err := model.SetSalesBalanceThreshold(c.Request.Context(), managerID, subjectID, input.Threshold)
	if errors.Is(err, model.ErrSalesBalanceFilter) || errors.Is(err, model.ErrSalesBalanceScope) {
		common.ApiError(c, err)
		return
	}
	if err != nil {
		common.SysError("failed to save sales threshold: " + err.Error())
		common.ApiErrorMsg(c, "保存低余额阈值失败")
		return
	}
	common.ApiSuccess(c, nil)
}
