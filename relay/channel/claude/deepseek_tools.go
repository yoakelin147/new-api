package claude

import (
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

func observeDeepSeekClaudeTools(info *relaycommon.RelayInfo, response *dto.ClaudeResponse) {
	if info == nil || info.DeepSeekToolUsage == nil {
		return
	}
	block := response.ContentBlock
	if response.Type == "content_block_start" && block != nil && block.Type == "web_search_tool_result" {
		if results, ok := block.Content.([]any); ok && len(results) > 0 {
			info.DeepSeekToolCalls["deepseek_search"]++
		}
	}
	for _, block := range response.Content {
		if block.Type == "web_search_tool_result" {
			if results, ok := block.Content.([]any); ok && len(results) > 0 {
				info.DeepSeekToolCalls["deepseek_search"]++
			}
		}
	}
	usage := response.Usage
	if response.Message != nil && response.Message.Usage != nil {
		usage = response.Message.Usage
	}
	if usage != nil && usage.ServerToolUse != nil {
		info.DeepSeekToolCalls["deepseek_search"] = max(0, usage.ServerToolUse.WebSearchRequests)
		info.DeepSeekToolCalls["deepseek_fetch"] = max(0, usage.ServerToolUse.WebFetchRequests)
	}
}
