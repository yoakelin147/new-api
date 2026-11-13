package common

import (
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestNormalizeNginxRequestID(t *testing.T) {
	for _, value := range []string{"", "4de6ef5b89ef295d5af13db7ba9aeae7", "gw_1:abc-123.def"} {
		require.Equal(t, value, NormalizeNginxRequestID(value))
	}
	require.Equal(t, "abc", NormalizeNginxRequestID(" abc "))
	for _, value := range []string{"bad\nlog", "bad|log", "bad id", "中文", strings.Repeat("a", 129)} {
		require.Empty(t, NormalizeNginxRequestID(value))
	}
}
