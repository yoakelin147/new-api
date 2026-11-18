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
	info := &relaycommon.RelayInfo{RequestId: "local-task", NginxRequestId: "gateway-task", UserId: 7, TokenId: 1, TaskRelayInfo: &relaycommon.TaskRelayInfo{}, ChannelMeta: &relaycommon.ChannelMeta{}}
	task := model.InitTask(constant.TaskPlatformSuno, info)
	require.Equal(t, "gateway-task", task.PrivateData.NginxRequestId)
	encoded, err := common.Marshal(task.PrivateData)
	require.NoError(t, err)
	var restored model.TaskPrivateData
	require.NoError(t, common.Unmarshal(encoded, &restored))
	require.Equal(t, "gateway-task", restored.NginxRequestId)
	require.Equal(t, "local-task", restored.RequestId)
	other := taskBillingOther(task)
	require.Equal(t, "gateway-task", other["admin_info"].(map[string]interface{})["wj_request_id"])
	require.Equal(t, "gateway-task", taskLogContext(context.Background(), task).Value(common.NginxRequestIdKey))
	withGateway := context.WithValue(context.Background(), common.NginxRequestIdKey, "gateway-task")
	require.Equal(t, "local-task", taskLogContext(withGateway, task).Value(common.RequestIdKey))
	public, err := common.Marshal(task)
	require.NoError(t, err)
	require.NotContains(t, string(public), "gateway-task")
	require.NotContains(t, string(public), "local-task")
}

func TestTaskBillingLogsPreserveAuditAcrossSettlementAndRefund(t *testing.T) {
	truncate(t)
	seedUser(t, 707, 10000000)
	task := &model.Task{SubmitTime: 100, FinishTime: 235, PrivateData: model.TaskPrivateData{
		RequestId: "local-video", UpstreamRequestId: "upstream-video", RequestPath: "/v1/videos", NginxRequestId: "wj-video",
	}}
	for _, logType := range []int{model.LogTypeConsume, model.LogTypeRefund} {
		model.RecordTaskBillingLog(model.RecordTaskBillingLogParams{Task: task, UserId: 707, LogType: logType, Other: map[string]interface{}{"task_id": "video-task"}})
	}
	task.FinishTime = 90
	model.RecordTaskBillingLog(model.RecordTaskBillingLogParams{Task: task, UserId: 707, LogType: model.LogTypeConsume})
	var logs []model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ?", 707).Order("id").Find(&logs).Error)
	require.Len(t, logs, 3)
	for _, log := range logs {
		require.Equal(t, "local-video", log.RequestId)
		require.Equal(t, "upstream-video", log.UpstreamRequestId)
		other, err := common.StrToMap(log.Other)
		require.NoError(t, err)
		require.Equal(t, "/v1/videos", other["request_path"])
		require.Equal(t, "wj-video", other["admin_info"].(map[string]interface{})["wj_request_id"])
	}
	require.Equal(t, 135, logs[0].UseTime)
	require.Equal(t, 135, logs[1].UseTime)
	require.Zero(t, logs[2].UseTime)
}
