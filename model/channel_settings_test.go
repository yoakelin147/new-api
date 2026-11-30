package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/stretchr/testify/require"
)

func TestChannelValidateRequestPathRewriteSettings(t *testing.T) {
	validSetting := `{"request_path_rewrite":[{"conditions":{"request_path":"/v1/messages"},"target_path":"/apps/anthropic/v1/messages"}]}`
	channel := &Channel{Setting: common.GetPointer(validSetting)}

	require.NoError(t, channel.ValidateSettings())
	for _, path := range []string{"/v1/tools/search", "/v1/tools/fetch", "/api/v3/contents/generations/tasks", "/api/v3/contents/generations/tasks/{task_id}"} {
		setting := dto.ChannelSettings{DeepSeekToolCompatibility: true, RequestPathRewrite: []dto.RequestPathRewriteRule{{Conditions: map[string]string{"request_path": path}, TargetPath: "/custom"}}}
		encoded, err := common.Marshal(setting)
		require.NoError(t, err)
		channel.Setting = common.GetPointer(string(encoded))
		require.NoError(t, channel.ValidateSettings())
		require.Equal(t, setting, channel.GetSetting())
	}

	invalidCondition := `{"request_path_rewrite":[{"conditions":{"request_path":"/v1/messages","client_type":"sdk"},"target_path":"/messages"}]}`
	channel.Setting = common.GetPointer(invalidCondition)
	require.ErrorContains(t, channel.ValidateSettings(), "unsupported condition")

	invalidTarget := `{"request_path_rewrite":[{"conditions":{"request_path":"/v1/messages"},"target_path":"https://attacker.example/messages"}]}`
	channel.Setting = common.GetPointer(invalidTarget)
	require.ErrorContains(t, channel.ValidateSettings(), "target_path")

	invalidPath := `{"request_path_rewrite":[{"conditions":{"request_path":"/v1/unknown"},"target_path":"/custom"}]}`
	channel.Setting = common.GetPointer(invalidPath)
	require.ErrorContains(t, channel.ValidateSettings(), "conditions.request_path")
	channel.Setting = common.GetPointer(`{"request_path_rewrite":[{"conditions":{"request_path":"/api/v3/contents/generations/tasks"},"target_path":"/seedance/{task_id}"}]}`)
	require.ErrorContains(t, channel.ValidateSettings(), "only for the polling")
}

func TestChannelValidateSeedanceAssetRewrite(t *testing.T) {
	for _, tc := range []struct {
		name, target, method string
		channelType          int
		multiKey, valid      bool
	}{
		{"new supplier", "/partners/v2/material-library/", "GET", constant.ChannelTypeDoubaoVideo, false, true},
		{"no trailing slash", "/seedance/assets", "POST", constant.ChannelTypeDoubaoVideo, false, true},
		{"legacy", "/seedance-gateway", "", constant.ChannelTypeDoubaoVideo, false, true},
		{"absolute URL", "https://example.com/assets", "GET", constant.ChannelTypeDoubaoVideo, false, false},
		{"network path", "//example.com/assets", "GET", constant.ChannelTypeDoubaoVideo, false, false},
		{"query", "/assets?Action=DeleteAsset", "GET", constant.ChannelTypeDoubaoVideo, false, false},
		{"fragment", "/assets#fragment", "GET", constant.ChannelTypeDoubaoVideo, false, false},
		{"invalid method", "/assets", "PUT", constant.ChannelTypeDoubaoVideo, false, false},
		{"multiple keys", "/assets", "GET", constant.ChannelTypeDoubaoVideo, true, false},
		{"wrong channel", "/assets", "GET", constant.ChannelTypeOpenAI, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings := dto.ChannelSettings{RequestPathRewrite: []dto.RequestPathRewriteRule{{
				TargetPath: tc.target, AssetQueryMethod: tc.method, Conditions: map[string]string{"request_path": dto.SeedanceAssetsRoute},
			}}}
			channel := Channel{Type: tc.channelType, ChannelInfo: ChannelInfo{IsMultiKey: tc.multiKey}}
			channel.SetSetting(settings)
			if tc.valid {
				require.NoError(t, channel.ValidateSettings())
				require.Equal(t, tc.target, channel.GetSetting().SeedanceAssetSupplierPath())
			} else {
				require.Error(t, channel.ValidateSettings())
			}
		})
	}
}
