package controller

import (
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

const salesPriceHistoryLimit = 50

func salesPageQuery(c *gin.Context, defaultSize, maxSize int) (*common.PageInfo, bool) {
	page, ok := parseBoundedQueryInt(c, "p", 1, 1, 1000000)
	if !ok {
		return nil, false
	}
	size, ok := parseBoundedQueryInt(c, "page_size", defaultSize, 1, maxSize)
	return &common.PageInfo{Page: page, PageSize: size}, ok
}

func salesKeyword(c *gin.Context) string {
	return strings.ToLower(strings.TrimSpace(c.Query("q")))
}

func salesPageItems[T any](page *common.PageInfo, rows []T) []T {
	page.Total = len(rows)
	if page.GetStartIdx() >= len(rows) {
		return []T{}
	}
	return rows[page.GetStartIdx():min(page.GetEndIdx(), len(rows))]
}

func salesMatchingModels(items []model.SalesCatalogItem, q, group string) []model.SalesCatalogItem {
	if q == "" && group == "" {
		return items
	}
	rows := make([]model.SalesCatalogItem, 0, len(items))
	for _, row := range items {
		if (group == "" || slices.Contains(row.EnableGroups, group)) && strings.Contains(strings.ToLower(row.ModelName), q) {
			rows = append(rows, row)
		}
	}
	return rows
}

type salesGroupRow struct {
	model.SalesModelGroup
	ModelCount int `json:"model_count"`
}

func GetSalesModelGroups(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	page, ok := salesPageQuery(c, 10, 100)
	if !ok {
		return
	}
	items, groups := model.GetSalesCatalogIndex()
	modelCounts := make(map[string]int, len(groups))
	for _, item := range items {
		for _, group := range item.EnableGroups {
			modelCounts[group]++
		}
	}
	q := salesKeyword(c)
	rows := make([]salesGroupRow, 0, len(groups))
	var minRatio, maxRatio *float64
	for _, group := range groups {
		if minRatio == nil || group.Ratio < *minRatio {
			minRatio = new(group.Ratio)
		}
		if maxRatio == nil || group.Ratio > *maxRatio {
			maxRatio = new(group.Ratio)
		}
		if strings.Contains(strings.ToLower(group.Name), q) || strings.Contains(strings.ToLower(group.Description), q) {
			rows = append(rows, salesGroupRow{SalesModelGroup: group, ModelCount: modelCounts[group.Name]})
		}
	}
	page.Items = salesPageItems(page, rows)
	common.ApiSuccess(c, gin.H{"page": page, "group_count": len(groups), "model_count": len(items), "min_ratio": minRatio, "max_ratio": maxRatio})
}

func GetSalesModelCatalog(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	page, ok := salesPageQuery(c, 10, 100)
	if !ok {
		return
	}
	items, _ := model.GetSalesCatalogIndex()
	rows := salesPageItems(page, salesMatchingModels(items, salesKeyword(c), c.Query("group")))
	quotes := make([]model.SalesModelQuote, 0, len(rows))
	for _, row := range rows {
		quotes = append(quotes, row.Quote())
	}
	page.Items = quotes
	common.ApiSuccess(c, page)
}

func GetSalesPriceChanges(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	page, ok := salesPageQuery(c, 10, 100)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	refs, err := model.ListSalesPriceChangeRefs(ctx, salesPriceHistoryLimit)
	if err != nil {
		salesModelQueryError(c, err)
		return
	}
	q := salesKeyword(c)
	refs = slices.DeleteFunc(refs, func(row model.SalesPriceChangeRef) bool {
		return !strings.Contains(strings.ToLower(row.Name), q)
	})
	rows := salesPageItems(page, refs)
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	changes, err := model.GetSalesPriceChangesByID(ctx, ids)
	if err != nil {
		salesModelQueryError(c, err)
		return
	}
	page.Items = changes
	common.ApiSuccess(c, page)
}

func GetSalesPriceChangeIDs(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ids, err := model.ListSalesPriceChangeIDs(c.Request.Context(), salesPriceHistoryLimit)
	if err != nil {
		salesModelQueryError(c, err)
		return
	}
	common.ApiSuccess(c, ids)
}
