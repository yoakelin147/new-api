package model

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestParseUserGroupChannelPreferencesSupportsLegacyAndOrderedLists(t *testing.T) {
	for _, encoded := range []string{`{"kimi":2}`, `{"kimi":[2]}`} {
		got, err := ParseUserGroupChannelPreferences(encoded)
		require.NoError(t, err)
		require.Equal(t, map[string][]int{"kimi": {2}}, got)
	}
	got, err := ParseUserGroupChannelPreferences(`{"kimi":[2,1,5],"default":[]}`)
	require.NoError(t, err)
	require.Equal(t, map[string][]int{"kimi": {2, 1, 5}}, got)
	for _, encoded := range []string{`{"kimi":"2"}`, `{"kimi":true}`, `{"kimi":[1.5]}`} {
		_, err := ParseUserGroupChannelPreferences(encoded)
		require.Error(t, err)
	}
}
