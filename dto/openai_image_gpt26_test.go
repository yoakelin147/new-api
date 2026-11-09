package dto

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestImageRequestPreservesGPTImage26Fields(t *testing.T) {
	for _, raw := range []string{
		`{"model":"gpt-image-2.6-flare","prompt":"p","complexity":"low","markup":{"image_url":"https://example.invalid/overlay.png"},"svg":{"model":"m"},"frame_count":2,"frame_duration_ms":0}`,
		`{"model":"gpt-image-2.6","prompt":"p","complexity":null,"svg":false,"frame_count":0,"frame_duration_ms":0}`,
		`{"model":"gpt-image-2.6-sunburst","prompt":"p","output_format":"gif","frame_count":9,"frame_duration_ms":200}`,
		`{"model":"gpt-image-1","prompt":"p"}`,
	} {
		var request ImageRequest
		require.NoError(t, common.UnmarshalJsonStr(raw, &request))
		for _, field := range []string{"complexity", "markup", "svg", "frame_count", "frame_duration_ms"} {
			require.NotContains(t, request.Extra, field, "new fields must not fall into the dropped extensions")
		}
		encoded, err := common.Marshal(request)
		require.NoError(t, err)
		require.JSONEq(t, raw, string(encoded))
	}
}
