package relayconvert

import (
	"testing"

	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/stretchr/testify/require"
)

func TestShouldMessagesUseChatCompletionsGlobalDefaultsDisabled(t *testing.T) {
	settings := model_setting.GetGlobalSettings()
	original := settings.MessagesToChatCompletionsPolicy
	settings.MessagesToChatCompletionsPolicy = model_setting.ChatCompletionsToResponsesPolicy{
		Enabled:     false,
		AllChannels: true,
	}
	t.Cleanup(func() { settings.MessagesToChatCompletionsPolicy = original })

	require.False(t, ShouldMessagesUseChatCompletionsGlobal(25, 25, "kimi-k3"))
}

func TestResponsesToMessagesPolicyScopeAndWhitespace(t *testing.T) {
	settings := model_setting.GetGlobalSettings()
	previous := settings.ResponsesToMessagesPolicy
	t.Cleanup(func() { settings.ResponsesToMessagesPolicy = previous })
	settings.ResponsesToMessagesPolicy = model_setting.ChatCompletionsToResponsesPolicy{Enabled: true, ChannelIDs: []int{24}, ModelPatterns: []string{" ^claude-.*$ "}}
	require.True(t, ShouldResponsesUseMessagesGlobal(24, 1, "claude-opus-5-5"))
	require.True(t, ShouldResponsesUseMessagesGlobal(24, 14, "claude-opus-5-5"))
	require.False(t, ShouldResponsesUseMessagesGlobal(25, 1, "claude-opus-5-5"))
	require.False(t, ShouldResponsesUseMessagesGlobal(24, 3, "claude-opus-5-5"))
	require.False(t, ShouldResponsesUseMessagesGlobal(24, 1, "gpt-6-sol"))
}

func TestShouldMessagesUseChatCompletionsGlobalUsesConfiguredScope(t *testing.T) {
	settings := model_setting.GetGlobalSettings()
	original := settings.MessagesToChatCompletionsPolicy
	settings.MessagesToChatCompletionsPolicy = model_setting.ChatCompletionsToResponsesPolicy{
		Enabled:       true,
		ChannelIDs:    []int{25},
		ModelPatterns: []string{"^kimi-k3$"},
	}
	t.Cleanup(func() { settings.MessagesToChatCompletionsPolicy = original })

	require.True(t, ShouldMessagesUseChatCompletionsGlobal(25, 25, "kimi-k3"))
	require.False(t, ShouldMessagesUseChatCompletionsGlobal(26, 25, "kimi-k3"))
	require.False(t, ShouldMessagesUseChatCompletionsGlobal(25, 25, "kimi-k2.5"))
}
