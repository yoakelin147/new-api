package reasoning

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestDeepSeekThinkingModifiers(t *testing.T) {
	for _, tc := range []struct{ name, base, thinking, effort string }{
		{"deepseek-flash-low", "deepseek-flash", "enabled", "low"},
		{"deepseek-flash-none@effort:max", "deepseek-flash", "enabled", "max"},
		{"deepseek-v4-pro@effort:low@thinking:off", "deepseek-v4-pro", "enabled", "low"},
		{"deepseek-flash@thinking:8192", "deepseek-flash", "enabled", "medium"},
		{"deepseek-flash@thinking:0", "deepseek-flash", "disabled", ""},
		{"deepseek-flash@thinking:on", "deepseek-flash", "enabled", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, thinking, effort, applied, err := ParseDeepSeekThinking(tc.name)
			require.NoError(t, err)
			require.True(t, applied)
			require.Equal(t, []string{tc.base, tc.thinking, tc.effort}, []string{base, thinking, effort})
		})
	}
	for _, invalid := range []string{"deepseek-flash@effort:invalid", "deepseek-flash@thinking:-1", "deepseek-flash@thinking:9999999999999999999", "deepseek-flash@effort:low@effort:max"} {
		_, _, _, _, err := ParseDeepSeekThinking(invalid)
		require.Error(t, err, invalid)
	}
	base, _, _, applied, err := ParseDeepSeekThinking("gpt-5.5-low")
	require.NoError(t, err)
	require.False(t, applied)
	require.Equal(t, "gpt-5.5-low", base)
}
