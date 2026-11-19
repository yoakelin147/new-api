package relayconvert

import (
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/setting/model_setting"
)

func ShouldChatCompletionsUseResponsesPolicy(policy model_setting.ChatCompletionsToResponsesPolicy, channelID int, channelType int, model string) bool {
	if !policy.IsChannelEnabled(channelID, channelType) {
		return false
	}
	return matchAnyRegex(policy.ModelPatterns, model)
}

func ShouldChatCompletionsUseResponsesGlobal(channelID int, channelType int, model string) bool {
	return ShouldChatCompletionsUseResponsesPolicy(
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy,
		channelID,
		channelType,
		model,
	)
}

func ShouldResponsesUseChatCompletionsGlobal(channelID int, channelType int, model string) bool {
	return ShouldChatCompletionsUseResponsesPolicy(
		model_setting.GetGlobalSettings().ResponsesToChatCompletionsPolicy,
		channelID,
		channelType,
		model,
	)
}

func ShouldMessagesUseChatCompletionsGlobal(channelID int, channelType int, model string) bool {
	return ShouldChatCompletionsUseResponsesPolicy(
		model_setting.GetGlobalSettings().MessagesToChatCompletionsPolicy,
		channelID,
		channelType,
		model,
	)
}

func ShouldResponsesUseMessagesGlobal(channelID int, channelType int, model string) bool {
	if channelType != constant.ChannelTypeOpenAI && channelType != constant.ChannelTypeAnthropic {
		return false
	}
	return ShouldChatCompletionsUseResponsesPolicy(model_setting.GetGlobalSettings().ResponsesToMessagesPolicy, channelID, channelType, model)
}
