package common

import (
	"errors"
	"net/http"

	"github.com/QuantumNous/new-api/types"
	"github.com/tidwall/gjson"
)

// Hosted search cannot survive a conversion to Chat's function-only tools.
func (info *RelayInfo) ValidateDeepSeekChatConversion(tools []byte) error {
	if info.DeepSeekToolUsage == nil {
		return nil
	}
	for _, tool := range gjson.ParseBytes(tools).Array() {
		kind := tool.Get("type").String()
		if kind == "web_search" || kind == "web_search_preview" {
			return types.NewErrorWithStatusCode(errors.New("DeepSeek hosted web_search requires native Responses; disable Responses to Chat conversion for this model"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
	}
	return nil
}

func (info *RelayInfo) EnableDeepSeekTools() {
	info.DeepSeekToolCalls = make(map[string]int)
	info.DeepSeekToolCallIDs = make(map[string]bool)
	info.DeepSeekToolUsage = deepSeekResponsesToolUsage
}

// A terminal response replaces per-item counts. Empty output cannot disprove
// completed items delivered earlier, so retain them on interrupted streams.
func deepSeekResponsesToolUsage(raw []byte) map[string]int {
	output := gjson.GetBytes(raw, "output")
	if !output.Exists() {
		output = gjson.GetBytes(raw, "response.output")
	}
	if !output.IsArray() || len(output.Array()) == 0 {
		return nil
	}
	counts := map[string]int{"deepseek_search": 0, "deepseek_fetch": 0}
	seen := make(map[string]bool)
	for _, item := range output.Array() {
		if item.Get("type").String() != "web_search_call" || item.Get("status").String() != "completed" {
			continue
		}
		id := item.Get("id").String()
		if id != "" && seen[id] {
			continue
		}
		if id != "" {
			seen[id] = true
		}
		key := "deepseek_search"
		if item.Get("action.type").String() == "open_page" {
			key = "deepseek_fetch"
		}
		counts[key]++
	}
	return counts
}

// ObserveDeepSeekResponsesTools is active only when the DeepSeek adaptor sets
// its hook. Completed item IDs avoid duplicate charging before terminal usage.
func (info *RelayInfo) ObserveDeepSeekResponsesTools(raw []byte) {
	if info == nil || info.DeepSeekToolUsage == nil {
		return
	}
	if counts := info.DeepSeekToolUsage(raw); counts != nil {
		info.DeepSeekToolCalls = counts
		return
	}
	if gjson.GetBytes(raw, "type").String() != "response.output_item.done" {
		return
	}
	item := gjson.GetBytes(raw, "item")
	if item.Get("type").String() != "web_search_call" || item.Get("status").String() != "completed" {
		return
	}
	id := item.Get("id").String()
	if id == "" {
		id = gjson.GetBytes(raw, "output_index").Raw
	}
	if info.DeepSeekToolCallIDs[id] {
		return
	}
	info.DeepSeekToolCallIDs[id] = true
	key := "deepseek_search"
	if item.Get("action.type").String() == "open_page" {
		key = "deepseek_fetch"
	}
	info.DeepSeekToolCalls[key]++
}
