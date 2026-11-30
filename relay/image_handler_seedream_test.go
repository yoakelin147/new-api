package relay

import (
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestSeedream55RejectsUnpricedMultiImageRequests(t *testing.T) {
	require.Nil(t, validateSeedream55Image(common.GetPointer(uint(1)), []byte("false"), []byte(`"disabled"`)))
	for _, err := range []int{
		validateSeedream55Image(common.GetPointer(uint(2)), nil, nil).StatusCode,
		validateSeedream55Image(nil, []byte("true"), nil).StatusCode,
		validateSeedream55Image(nil, nil, []byte(`"auto"`)).StatusCode,
	} {
		require.Equal(t, http.StatusBadRequest, err)
	}
}
