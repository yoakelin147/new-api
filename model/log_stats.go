package model

import (
	"github.com/QuantumNous/new-api/types"
	"github.com/tidwall/gjson"
	"time"
)

func filterLogType(logType int) []int {
	if logType == LogTypeUnknown {
		return nil
	}
	return []int{logType}
}

func getAdminLogs(state *LogReadState, filter logFilter, offset, limit int) ([]*Log, int64, error) {
	logs, total, err := queryLogs(state, filter, offset, limit, logOrderCreated)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]int, 0, len(logs))
	for _, log := range logs {
		if log.ChannelId != 0 {
			ids = append(ids, log.ChannelId)
		}
	}
	names, err := getChannelNamesByIds(ids)
	if err != nil {
		return nil, 0, err
	}
	for _, log := range logs {
		log.ChannelName = names[log.ChannelId]
	}
	return logs, total, nil
}

func sumLogQuota(state *LogReadState, filter logFilter) (stat Stat, err error) {
	filter.Types = []int{LogTypeConsume, LogTypeRefund}
	err = forEachLogs(state, filter, func(log Log) error {
		if log.Type == LogTypeRefund {
			if gjson.Get(log.Other, types.AgentLogField+".agent_id").Int() > 0 {
				stat.Quota -= log.Quota
			}
			return nil
		}
		stat.Quota += log.Quota
		return nil
	})
	if err != nil {
		return stat, err
	}
	filter.Types = []int{LogTypeConsume}
	filter.Start = time.Now().Add(-60 * time.Second).Unix()
	filter.End = 0
	err = forEachLogs(state, filter, func(log Log) error {
		if !gjson.Get(log.Other, "agent_task_settlement").Bool() {
			stat.Rpm++
		}
		stat.Tpm += log.PromptTokens + log.CompletionTokens
		return nil
	})
	return stat, err
}
