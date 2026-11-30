package service

import (
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/dto"
	"github.com/stretchr/testify/require"
)

func TestSeedanceAssetSupplierRequest(t *testing.T) {
	for _, tc := range []struct{ path, configured, action, method, query string }{
		{dto.SeedanceAssetsYujingPath, "", "GetAsset", http.MethodGet, "Action=GetAsset&Id=asset-demo&Version=2024-01-01"},
		{dto.SeedanceAssetsYujingPath, "", "GetAssetGroup", http.MethodGet, "Action=GetAssetGroup&Id=asset-demo&Version=2024-01-01"},
		{"/seedance/assets/", "", "GetAsset", http.MethodPost, "Action=GetAsset&Version=2024-01-01"},
		{dto.SeedanceAssetsYujingPath, "", "CreateAsset", http.MethodPost, "Action=CreateAsset&Version=2024-01-01"},
		{"/custom/v2/assets/", http.MethodGet, "GetAsset", http.MethodGet, "Action=GetAsset&Id=asset-demo&Version=2024-01-01"},
		{"/custom/v2/assets", http.MethodPost, "GetAssetGroup", http.MethodPost, "Action=GetAssetGroup&Version=2024-01-01"},
		{"/custom/v2/assets/", http.MethodGet, "DeleteAsset", http.MethodPost, "Action=DeleteAsset&Version=2024-01-01"},
		{dto.SeedanceAssetsYujingPath, http.MethodPost, "GetAsset", http.MethodPost, "Action=GetAsset&Version=2024-01-01"},
		{"/custom/v2/assets", "", "GetAsset", http.MethodPost, "Action=GetAsset&Version=2024-01-01"},
	} {
		method, uri, err := seedanceSupplierAssetRequest("https://example.com", dto.RequestPathRewriteRule{TargetPath: tc.path, AssetQueryMethod: tc.configured}, tc.action, "asset-demo")
		require.NoError(t, err)
		require.Equal(t, tc.method, method)
		require.Equal(t, "https://example.com"+tc.path+"?"+tc.query, uri)
	}
}
