package claude

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/service/relayconvert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestMessagesResponsesCodexSearchExternalAccessControls(t *testing.T) {
	for _, external := range []bool{false, true} {
		t.Run(fmt.Sprintf("external=%t", external), func(t *testing.T) {
			tools := make([]map[string]any, 0, 240)
			for i := 0; i < 239; i++ {
				tools = append(tools, map[string]any{"type": "function", "name": fmt.Sprintf("tool_%d", i), "parameters": map[string]any{"type": "object", "properties": map[string]any{}}})
			}
			tools = append(tools, map[string]any{"type": "web_search", "external_web_access": external})
			raw, err := common.Marshal(tools)
			require.NoError(t, err)
			c, _, _, info := messagesResponsesFixture(t, "", "application/json", true)
			converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: "claude-opus-5-5", Input: []byte(`"hello"`), Reasoning: &dto.Reasoning{Effort: "high"}, Tools: raw})
			require.NoError(t, err)
			body, err := common.Marshal(converted)
			require.NoError(t, err)
			require.Equal(t, int64(240), gjson.GetBytes(body, "tools.#").Int())
			require.Equal(t, "web_search_20250305", gjson.GetBytes(body, "tools.239.type").String())
			require.Equal(t, "web_search", gjson.GetBytes(body, "tools.239.name").String())
			require.Equal(t, external, gjson.GetBytes(raw, "239.external_web_access").Bool())
		})
	}
}

func TestMessagesResponsesOfficialRequestCoverage(t *testing.T) {
	for _, sample := range []struct{ name, input, tools, expected string }{
		{"tool-between-text", `[{"role":"user","content":"hello"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Before..."}]},{"type":"function_call","call_id":"call1","name":"lookup","arguments":"{}"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"After..."}]},{"type":"function_call_output","call_id":"call1","output":"ok"}]`, `[{"type":"function","name":"lookup"}]`, `"type":"tool_use"`},
		{"text-file", `[{"role":"user","content":[{"type":"input_file","filename":"test.txt","file_data":"data:text/plain;base64,aGVsbG8="}]}]`, `[]`, `"type":"document"`},
		{"tool-image-result", `[{"role":"user","content":"hello"},{"type":"function_call","call_id":"call1","name":"lookup","arguments":"{}"},{"type":"function_call_output","call_id":"call1","output":[{"type":"input_image","image_url":"data:image/png;base64,aGVsbG8="}]}]`, `[{"type":"function","name":"lookup"}]`, `"type":"image"`},
		{"additional-tools", `[{"role":"user","content":"hello"},{"type":"additional_tools","tools":[{"type":"function","name":"lookup","parameters":{"type":"object","properties":{}}}]}]`, `[]`, `"name":"lookup"`},
		{"hosted-search", `"hello"`, `[{"type":"web_search"}]`, `"type":"web_search_20250305"`},
	} {
		t.Run(sample.name, func(t *testing.T) {
			c, _, _, info := messagesResponsesFixture(t, "", "application/json", false)
			converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: "claude-opus-4-6", Input: []byte(sample.input), Tools: []byte(sample.tools)})
			require.NoError(t, err)
			body, err := common.Marshal(converted)
			require.NoError(t, err)
			require.Contains(t, string(body), sample.expected)
		})
	}
}

func TestMessagesResponsesOfficialPauseTurn(t *testing.T) {
	body := strings.ReplaceAll(messagesResponseJSON, `"stop_reason":"tool_use"`, `"stop_reason":"pause_turn"`)
	c, rec, resp, info := messagesResponsesFixture(t, body, "application/json", false)
	_, err := (&Adaptor{}).DoResponse(c, resp, info)
	require.Nil(t, err)
	require.Equal(t, "incomplete", gjson.Get(rec.Body.String(), "status").String())
}

func TestMessagesResponsesOfficialCodexRetry(t *testing.T) {
	c, _, _, info := messagesResponsesFixture(t, "", "application/json", false)
	converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: "claude-opus-4-6", Reasoning: &dto.Reasoning{Effort: "high"}, Input: []byte(`[{"role":"user","content":"hello"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"partial response"}]}]`)})
	require.NoError(t, err)
	require.Len(t, converted.(*dto.ClaudeRequest).Messages, 1)
}

const messagesHostedSearchJSON = `{"id":"msg_search","type":"message","role":"assistant","model":"claude-opus-4-6","content":[{"type":"server_tool_use","id":"srv1","name":"web_search","input":{"query":"hello"}},{"type":"web_search_tool_result","tool_use_id":"srv1","content":[{"type":"web_search_result","url":"https://example.com","title":"Example","encrypted_content":"opaque"}]},{"type":"text","text":"Answer","citations":[{"type":"web_search_result_location","url":"https://example.com","title":"Example","encrypted_index":"index","cited_text":"Answer"}]}],"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":6,"server_tool_use":{"web_search_requests":2}}}`

const messagesHostedSearchSSE = `data: {"type":"message_start","message":{"id":"msg_search","model":"claude-opus-4-6","usage":{"input_tokens":10,"output_tokens":0}}}

data: {"type":"content_block_start","index":0,"content_block":{"type":"server_tool_use","id":"srv1","name":"web_search","input":{}}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"query\":\"hello\"}"}}

data: {"type":"content_block_stop","index":0}

data: {"type":"content_block_start","index":1,"content_block":{"type":"web_search_tool_result","tool_use_id":"srv1","content":[{"type":"web_search_result","url":"https://example.com","title":"Example","encrypted_content":"opaque"}]}}

data: {"type":"content_block_stop","index":1}

data: {"type":"content_block_start","index":2,"content_block":{"type":"text","text":"Answer","citations":[{"type":"web_search_result_location","url":"https://example.com","title":"Example","encrypted_index":"index","cited_text":"Answer"}]}}

data: {"type":"content_block_stop","index":2}

data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":6,"server_tool_use":{"web_search_requests":2}}}

data: {"type":"message_stop"}

`

func TestMessagesResponsesOfficialHostedSearch(t *testing.T) {
	for _, sample := range []struct{ body, mime string }{{messagesHostedSearchJSON, "application/json"}, {messagesHostedSearchSSE, "text/event-stream"}} {
		for _, stream := range []bool{false, true} {
			c, rec, resp, info := messagesResponsesFixture(t, sample.body, sample.mime, stream)
			_, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: info.UpstreamModelName, Input: []byte(`"hello"`), Tools: []byte(`[{"type":"web_search"}]`)})
			require.NoError(t, err)
			_, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
			require.Nil(t, apiErr)
			out := rec.Body.String()
			require.Contains(t, out, `"type":"web_search_call"`)
			require.Contains(t, out, `"status":"completed"`)
			require.Contains(t, out, `"type":"url_citation"`)
			require.Equal(t, 2, c.GetInt("claude_web_search_requests"))
			if stream {
				require.Contains(t, out, "event: response.completed")
			}
		}
	}
}

func TestMessagesResponsesHostedSearchDirectCaller(t *testing.T) {
	for _, sample := range []struct{ body, mime string }{{messagesHostedSearchJSON, "application/json"}, {messagesHostedSearchSSE, "text/event-stream"}} {
		for _, stream := range []bool{false, true} {
			body := strings.Replace(sample.body, `"type":"server_tool_use","id":"srv1"`, `"type":"server_tool_use","caller":{"type":"direct"},"id":"srv1"`, 1)
			c, rec, resp, info := messagesResponsesFixture(t, body, sample.mime, stream)
			_, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
			require.Nil(t, apiErr)
			require.Contains(t, rec.Body.String(), `"type":"web_search_call"`)
			require.Contains(t, rec.Body.String(), `"type":"url_citation"`)
			if stream {
				require.Contains(t, rec.Body.String(), "event: response.completed")
			}
			require.Equal(t, 2, c.GetInt("claude_web_search_requests"))
		}
	}
}

func TestMessagesResponsesHostedProgramCallerIsNotDropped(t *testing.T) {
	const caller = `{"type":"code_execution_20260120","tool_id":"srv_code"}`
	body := strings.Replace(messagesHostedSearchSSE, `"type":"server_tool_use","id":"srv1"`, `"type":"server_tool_use","caller":`+caller+`,"id":"srv1"`, 1)
	c, rec, resp, info := messagesResponsesFixture(t, body, "text/event-stream", true)
	_, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
	require.NotNil(t, apiErr)
	require.Contains(t, apiErr.Error(), "caller provenance")
	require.Contains(t, rec.Body.String(), "event: response.failed")
	require.NotContains(t, rec.Body.String(), "event: response.completed")
}

func TestMessagesResponsesHostedSignedHistory(t *testing.T) {
	for _, signed := range []bool{false, true} {
		body := messagesHostedSearchJSON
		if signed {
			body = strings.Replace(body, `"content":[`, `"content":[{"type":"thinking","thinking":"plan","signature":"original"},`, 1)
		}
		c, rec, resp, info := messagesResponsesFixture(t, body, "application/json", false)
		_, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: info.UpstreamModelName, Input: []byte(`"hello"`), Tools: []byte(`[{"type":"web_search"}]`)})
		require.NoError(t, err)
		_, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
		require.Nil(t, apiErr)
		var output []map[string]any
		require.NoError(t, common.UnmarshalJsonStr(gjson.Get(rec.Body.String(), "output").Raw, &output))
		input := append([]map[string]any{{"role": "user", "content": "hello"}}, output...)
		input = append(input, map[string]any{"role": "user", "content": "continue"})
		raw, err := common.Marshal(input)
		require.NoError(t, err)
		_, err = (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: info.UpstreamModelName, Input: raw, Tools: []byte(`[{"type":"web_search"}]`)})
		require.NoError(t, err)
		// Changing the public tool action must not replay a different private continuation.
		for _, item := range input {
			if item["type"] == "web_search_call" {
				item["action"] = map[string]any{"type": "search", "query": "changed"}
			}
		}
		raw, err = common.Marshal(input)
		require.NoError(t, err)
		_, err = (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: info.UpstreamModelName, Input: raw, Tools: []byte(`[{"type":"web_search"}]`)})
		require.ErrorContains(t, err, "hosted tool content was changed")
	}
}

func TestMessagesResponsesUnrepresentableToolsAndInvalidToolUsage(t *testing.T) {
	c, _, _, info := messagesResponsesFixture(t, "", "application/json", false)
	_, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: info.UpstreamModelName, Input: []byte(`"hello"`), Tools: []byte(`[{"type":"file_search","vector_store_ids":["vs1"]}]`)})
	require.ErrorContains(t, err, "hosted tool")
	for _, count := range []string{"-1", "3000000000"} {
		body := strings.Replace(messagesHostedSearchJSON, `"web_search_requests":2`, `"web_search_requests":`+count, 1)
		c, _, resp, info := messagesResponsesFixture(t, body, "application/json", false)
		_, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
		require.NotNil(t, apiErr)
		require.Zero(t, c.GetInt("claude_web_search_requests"))
	}
}

func TestMessagesResponsesSignedEmptyThinkingHistory(t *testing.T) {
	encoded, err := relayconvert.EncodeClaudeAssistantContent("claude-opus-4-6", []json.RawMessage{[]byte(`{"type":"thinking","thinking":"","signature":"original"}`)})
	require.NoError(t, err)
	input, err := common.Marshal([]map[string]any{{"role": "user", "content": "first"}, {"type": "reasoning", "encrypted_content": encoded}, {"role": "user", "content": "next"}})
	require.NoError(t, err)
	c, _, _, info := messagesResponsesFixture(t, "", "application/json", false)
	converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: "claude-opus-4-6", Input: input})
	require.NoError(t, err)
	request := converted.(*dto.ClaudeRequest)
	require.Equal(t, []string{"user", "assistant", "user"}, []string{request.Messages[0].Role, request.Messages[1].Role, request.Messages[2].Role})
	data, err := common.Marshal(request.Messages[1].Content)
	require.NoError(t, err)
	require.Contains(t, string(data), `"signature":"original"`)
}
