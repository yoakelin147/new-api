package doubao

import (
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

func (a *TaskAdaptor) templateContext(info *relaycommon.RelayInfo) relaycommon.AsyncTaskTemplateContext {
	ctx := a.templateCtx
	ctx.UpstreamModel = ctx.Model
	if info != nil {
		if info.UpstreamModelName != "" {
			ctx.UpstreamModel = info.UpstreamModelName
		}
		if info.TaskRelayInfo != nil {
			ctx.TaskID = info.PublicTaskID
		}
	}
	return ctx
}

func (a *TaskAdaptor) applyTemplate(body map[string]any, info *relaycommon.RelayInfo) (map[string]any, error) {
	if a.template == nil {
		return body, nil
	}
	method := strings.ToUpper(strings.TrimSpace(a.template.Method))
	if method != "" && method != "POST" && method != "GET" {
		return nil, fmt.Errorf("Seedance async template method must be POST or GET")
	}
	body = relaycommon.ApplyAsyncTaskTemplateToBody(body, *a.template, a.templateContext(info))
	// Template mappings can introduce quantities outside the validated native DTO.
	for _, parent := range []string{"", "parameters", "metadata"} {
		values := body
		if parent != "" {
			values, _ = body[parent].(map[string]any)
		}
		for _, field := range []string{"duration", "seconds"} {
			value, exists := values[field]
			if !exists || value == nil {
				continue
			}
			encoded, err := common.Marshal(value)
			if err != nil {
				return nil, err
			}
			var duration dto.IntValue
			if common.Unmarshal(encoded, &duration) != nil || (duration != -1 && (duration <= 0 || duration > relaycommon.MaxTaskDurationSeconds)) {
				return nil, fmt.Errorf("template %s must be -1 or an integer between 1 and %d", strings.TrimPrefix(parent+"."+field, "."), relaycommon.MaxTaskDurationSeconds)
			}
		}
	}
	return body, nil
}
