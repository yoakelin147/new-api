package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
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
