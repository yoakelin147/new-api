package claude

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestMessagesResponsesCodexNamespaceRequest(t *testing.T) {
	c, _, _, info := messagesResponsesFixture(t, "", "application/json", false)
	request := dto.OpenAIResponsesRequest{
		Model: "claude-opus-4-6",
		Input: []byte(`[{"role":"user","content":"hello"}]`),
		Tools: []byte(`[
			{"type":"namespace","name":"functions","description":"Local tools","tools":[{"type":"function","name":"exec_command","parameters":{"type":"object","properties":{"cmd":{"type":"string"}}},"strict":false}]},
			{"type":"namespace","name":"crm","description":"Customer tools","tools":[{"type":"function","name":"lookup","parameters":{"type":"object","properties":{}}}]},
			{"type":"namespace","name":"files","description":"File tools","tools":[{"type":"custom","name":"apply_patch","format":{"type":"text"}}]}
		]`),
	}
	converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, request)
	require.NoError(t, err)
	body, err := common.Marshal(converted)
	require.NoError(t, err)
	require.Equal(t, []string{"exec_command", "crm__lookup", "files__apply_patch"}, []string{
		gjson.GetBytes(body, "tools.0.name").String(), gjson.GetBytes(body, "tools.1.name").String(), gjson.GetBytes(body, "tools.2.name").String(),
	})
	require.False(t, gjson.GetBytes(body, "tools.0.strict").Bool())
	require.True(t, gjson.GetBytes(body, "tools.0.strict").Exists())
	require.Contains(t, gjson.GetBytes(body, "tools.1.description").String(), "Customer tools")
	require.Equal(t, "string", gjson.GetBytes(body, "tools.2.input_schema.properties.input.type").String())
	require.JSONEq(t, `[{"role":"user","content":"hello"}]`, string(request.Input))
	require.Equal(t, "namespace", gjson.GetBytes(request.Tools, "0.type").String())
}

func TestMessagesResponsesNamespaceReturnAndSignedHistory(t *testing.T) {
	for _, kind := range []string{"function", "custom"} {
		for _, mime := range []string{"application/json", "text/event-stream"} {
			for _, stream := range []bool{false, true} {
				t.Run(kind+"/"+mime+"/"+map[bool]string{false: "json", true: "stream"}[stream], func(t *testing.T) {
					body := messagesResponseJSON
					if mime == "text/event-stream" {
						body = messagesResponseSSE
					}
					body = strings.ReplaceAll(body, `"name":"lookup"`, `"name":"crm__lookup"`)
					definition := `{"type":"function","name":"lookup","parameters":{"type":"object","properties":{"q":{"type":"string"}}}}`
					if kind == "custom" {
						definition = `{"type":"custom","name":"lookup"}`
						body = strings.ReplaceAll(body, `"input":{"q":"a"}`, `"input":{"input":"patch"}`)
						body = strings.ReplaceAll(body, `"partial_json":"{\"q\":"`, `"partial_json":"{\"input\":"`)
					}
					c, rec, resp, info := messagesResponsesFixture(t, body, mime, stream)
					tools := []byte(`[{"type":"namespace","name":"crm","description":"CRM","tools":[` + definition + `]}]`)
					_, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: info.UpstreamModelName, Input: []byte(`"hello"`), Tools: tools})
					require.NoError(t, err)
					_, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
					require.Nil(t, apiErr)
					var responseJSON string
					if stream {
						for _, line := range strings.Split(rec.Body.String(), "\n") {
							if !strings.HasPrefix(line, "data: ") {
								continue
							}
							frame := strings.TrimPrefix(line, "data: ")
							if gjson.Get(frame, "item.type").String() == kind+"_call" || gjson.Get(frame, "item.type").String() == "custom_tool_call" {
								require.Equal(t, "crm", gjson.Get(frame, "item.namespace").String())
								require.Equal(t, "lookup", gjson.Get(frame, "item.name").String())
							}
							if gjson.Get(frame, "type").String() == "response.completed" {
								responseJSON = gjson.Get(frame, "response").Raw
							}
						}
					} else {
						responseJSON = rec.Body.String()
					}
					require.NotEmpty(t, responseJSON)
					var output []map[string]any
					require.NoError(t, common.UnmarshalJsonStr(gjson.Get(responseJSON, "output").Raw, &output))
					found := false
					for _, item := range output {
						if item["call_id"] == "call1" {
							found = true
							require.Equal(t, "crm", item["namespace"])
							require.Equal(t, "lookup", item["name"])
						}
					}
					require.True(t, found)
					// Replay the exact visible output, including the signed thinking envelope.
					input := append([]map[string]any{{"role": "user", "content": "hello"}}, output...)
					input = append(input, map[string]any{"type": "function_call_output", "call_id": "call1", "output": "ok"})
					raw, err := common.Marshal(input)
					require.NoError(t, err)
					_, err = (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: info.UpstreamModelName, Input: raw, Tools: tools})
					require.NoError(t, err)
				})
			}
		}
	}
}

func TestMessagesResponsesNamespaceChoiceAndInvalidTools(t *testing.T) {
	for _, namespace := range []string{"functions", "crm"} {
		c, _, _, info := messagesResponsesFixture(t, "", "application/json", false)
		converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{
			Model:      "claude-opus-4-6",
			Input:      []byte(`"hello"`),
			Tools:      []byte(`[{"type":"namespace","name":"` + namespace + `","description":"Tools","tools":[{"type":"function","name":"lookup"}]}]`),
			ToolChoice: []byte(`{"type":"function","namespace":"` + namespace + `","name":"lookup"}`),
		})
		require.NoError(t, err)
		name := "lookup"
		if namespace == "crm" {
			name = "crm__lookup"
		}
		data, err := common.Marshal(converted)
		require.NoError(t, err)
		require.Equal(t, name, gjson.GetBytes(data, "tool_choice.name").String())
	}
	c, _, _, info := messagesResponsesFixture(t, "", "application/json", false)
	converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: "claude-opus-4-6", Input: []byte(`"hello"`), Tools: []byte(`[
		{"type":"function","name":"lookup"},
		{"type":"namespace","name":"crm","tools":[{"type":"function","name":"lookup"}]},
		{"type":"namespace","name":"files","tools":[{"type":"function","name":"lookup"}]}
	]`)})
	require.NoError(t, err)
	data, err := common.Marshal(converted)
	require.NoError(t, err)
	require.Equal(t, []string{"lookup", "crm__lookup", "files__lookup"}, []string{
		gjson.GetBytes(data, "tools.0.name").String(), gjson.GetBytes(data, "tools.1.name").String(), gjson.GetBytes(data, "tools.2.name").String(),
	})
	for _, tools := range []string{
		`[{"type":"namespace","tools":[]}]`,
		`[{"type":"namespace","name":"crm","tools":{}}]`,
		`[{"type":"namespace","name":"crm","tools":[null]}]`,
		`[{"type":"namespace","name":"crm","tools":[{"type":"web_search"}]}]`,
		`[{"type":"namespace","name":"crm","tools":[{"type":"function","name":"lookup"},{"type":"custom","name":"lookup"}]}]`,
		`[{"type":"function","name":"crm__lookup"},{"type":"namespace","name":"crm","tools":[{"type":"function","name":"lookup"}]}]`,
		`[{"type":"namespace","name":"functions","tools":[{"type":"function","name":"lookup"}]},{"type":"function","name":"lookup"}]`,
		`[{"type":"namespace","name":"crm","tools":[{"type":"function","name":"` + strings.Repeat("a", 128) + `"}]}]`,
	} {
		c, _, _, info := messagesResponsesFixture(t, "", "application/json", false)
		_, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: "claude-opus-4-6", Input: []byte(`"hello"`), Tools: []byte(tools)})
		require.Error(t, err, tools)
	}
}

func TestMessagesResponsesCodexDefaultNamespaceOutput(t *testing.T) {
	c, rec, resp, info := messagesResponsesFixture(t, messagesResponseJSON, "application/json", false)
	_, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{Model: info.UpstreamModelName, Input: []byte(`"hello"`), Tools: []byte(`[{"type":"namespace","name":"functions","description":"Tools","tools":[{"type":"function","name":"lookup"}]}]`)})
	require.NoError(t, err)
	_, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
	require.Nil(t, apiErr)
	found := false
	for _, item := range gjson.Get(rec.Body.String(), "output").Array() {
		if item.Get("type").String() == "function_call" {
			found = true
			require.Equal(t, "lookup", item.Get("name").String())
			require.False(t, item.Get("namespace").Exists())
		}
	}
	require.True(t, found)
}
