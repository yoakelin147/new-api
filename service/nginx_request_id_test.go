package service

import (
	"context"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestTaskBillingRetainsPrivateNginxRequestID(t *testing.T) {
	info := &relaycommon.RelayInfo{NginxRequestId: "gateway-task", UserId: 7, TokenId: 1, TaskRelayInfo: &relaycommon.TaskRelayInfo{}, ChannelMeta: &relaycommon.ChannelMeta{}}
	task := model.InitTask(constant.TaskPlatformSuno, info)
	require.Equal(t, "gateway-task", task.PrivateData.NginxRequestId)
	encoded, err := common.Marshal(task.PrivateData)
	require.NoError(t, err)
	var restored model.TaskPrivateData
	require.NoError(t, common.Unmarshal(encoded, &restored))
	require.Equal(t, "gateway-task", restored.NginxRequestId)
	other := taskBillingOther(task)
	require.Equal(t, "gateway-task", other["admin_info"].(map[string]interface{})["wj_request_id"])
	require.Equal(t, "gateway-task", taskLogContext(context.Background(), task).Value(common.NginxRequestIdKey))
	public, err := common.Marshal(task)
	require.NoError(t, err)
	require.NotContains(t, string(public), "gateway-task")
}
