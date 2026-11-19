package model_setting

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestValidateResponsesToMessagesPolicy(t *testing.T) {
	require.NoError(t, ValidateResponsesToMessagesPolicyJSON(`{}`))
	require.NoError(t, ValidateResponsesToMessagesPolicyJSON(`{"enabled":true,"channel_ids":[24],"model_patterns":[" ^claude-.*$ "]}`))
	for _, raw := range []string{`{"enabled":true}`, `{"enabled":true,"all_channels":true,"model_patterns":["("]}`, `{"channel_ids":[-1]}`, `{"channel_ids":["24"]}`} {
		require.Error(t, ValidateResponsesToMessagesPolicyJSON(raw))
	}
}
