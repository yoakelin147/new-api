package service

import (
	"path"
	"strings"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/shopspring/decimal"
)

func geminiSearchCharge(info *relaycommon.RelayInfo) ToolCallItem {
	if info.GeminiSearchQueryCount <= 0 {
		return ToolCallItem{}
	}
	modelName := info.OriginModelName
	if info.ChannelMeta != nil && info.UpstreamModelName != "" {
		modelName = info.UpstreamModelName
	}
	modelName = path.Base(strings.ToLower(strings.TrimSpace(modelName)))
	name, count := "google_search", info.GeminiSearchQueryCount
	if strings.HasPrefix(modelName, "gemini-2.5") || strings.HasPrefix(modelName, "gemini-2.0") || strings.HasPrefix(modelName, "gemini-1.5") {
		name, count = "google_search_grounded_prompt", 1
	}
	return ToolCallItem{Name: name, CallCount: count, PricePer1K: operation_setting.GetToolPriceForModel(name, info.OriginModelName)}
}

func geminiSearchQuota(charge ToolCallItem, groupRatio float64) decimal.Decimal {
	if charge.CallCount <= 0 || charge.PricePer1K <= 0 || groupRatio <= 0 {
		return decimal.Zero
	}
	return decimal.NewFromFloat(charge.PricePer1K).Mul(decimal.NewFromInt(int64(charge.CallCount))).Div(decimal.NewFromInt(1000)).
		Mul(decimal.NewFromFloat(groupRatio)).Mul(decimal.NewFromFloat(common.QuotaPerUnit))
}

func appendGeminiSearchLogInfo(other map[string]any, item ToolCallItem) {
	if item.CallCount <= 0 {
		return
	}
	tools, _ := other["tool_usage"].(map[string]any)
	if tools == nil {
		tools = make(map[string]any)
		other["tool_usage"] = tools
	}
	tools[item.Name] = map[string]any{"call_count": item.CallCount, "price": item.PricePer1K}
	// Keep the Web Search breakdown readable in both existing console themes.
	if other["web_search"] != true {
		other["web_search"] = true
		other["web_search_call_count"] = item.CallCount
		other["web_search_price"] = item.PricePer1K
	}
}
