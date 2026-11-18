package billingexpr

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/expr-lang/expr/ast"
	"github.com/tidwall/gjson"
)

// VideoConfig declares request/usage mappings inside the billing expression.
// The seventh video() argument is the cost expression; no prices live here.
type VideoConfig struct {
	UsageField              string
	ReservedTokens          int
	RequestResolutionField  string
	ResponseResolutionField string
	ReferenceVideoField     string
	DefaultResolution       string
}

var videoFieldPath = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*$`)

func ParseVideoConfig(expression string) (*VideoConfig, error) {
	program, err := CompileFromCache(expression)
	if err != nil {
		return nil, err
	}
	return videoConfigFromNode(program.Node())
}

func videoConfigFromNode(node ast.Node) (*VideoConfig, error) {
	var config *VideoConfig
	var parseErr error
	ast.Find(node, func(node ast.Node) bool {
		call, ok := node.(*ast.CallNode)
		if !ok {
			return false
		}
		callee, ok := call.Callee.(*ast.IdentifierNode)
		if !ok || callee.Value != "video" {
			return false
		}
		if config != nil || len(call.Arguments) != 7 {
			parseErr = fmt.Errorf("use exactly one video() declaration with seven arguments")
			return false
		}
		values := make([]string, 6)
		for _, index := range []int{0, 2, 3, 4, 5} {
			value, ok := call.Arguments[index].(*ast.StringNode)
			if !ok {
				parseErr = fmt.Errorf("video() field mappings must be literal strings")
				return false
			}
			values[index] = value.Value
		}
		var reserve float64
		switch value := call.Arguments[1].(type) {
		case *ast.IntegerNode:
			reserve = float64(value.Value)
		case *ast.FloatNode:
			reserve = value.Value
		default:
			parseErr = fmt.Errorf("video() reserved tokens must be a literal integer")
			return false
		}
		if reserve < 0 || reserve > 2147483647 || math.Trunc(reserve) != reserve {
			parseErr = fmt.Errorf("video() reserved tokens must be between 0 and 2147483647")
			return false
		}
		for _, path := range values[:5] {
			if path != "" && !videoFieldPath.MatchString(path) {
				parseErr = fmt.Errorf("video() mappings must use dot-separated field paths")
				return false
			}
		}
		if strings.TrimSpace(values[5]) == "" || values[5] != strings.ToLower(strings.TrimSpace(values[5])) {
			parseErr = fmt.Errorf("video() default resolution must be non-empty and lowercase")
			return false
		}
		config = &VideoConfig{UsageField: values[0], ReservedTokens: int(reserve), RequestResolutionField: values[2], ResponseResolutionField: values[3], ReferenceVideoField: values[4], DefaultResolution: values[5]}
		return false
	})
	return config, parseErr
}

// FreezeTaskRequestInput stores only scalar fields actually used by an async
// expression. Prompts, media bodies and authentication headers never persist.
func FreezeTaskRequestInput(expression string, input RequestInput) (RequestInput, error) {
	program, err := CompileFromCache(expression)
	if err != nil {
		return RequestInput{}, err
	}
	frozen := RequestInput{EvaluatedAt: input.EvaluatedAt, Video: input.Video, Params: map[string]any{}, Headers: map[string]string{}}
	var captureErr error
	ast.Find(program.Node(), func(node ast.Node) bool {
		call, ok := node.(*ast.CallNode)
		if !ok {
			return false
		}
		callee, ok := call.Callee.(*ast.IdentifierNode)
		if !ok || (callee.Value != "param" && callee.Value != "header") {
			return false
		}
		if len(call.Arguments) != 1 {
			captureErr = fmt.Errorf("invalid async expression field reference")
			return false
		}
		path, ok := call.Arguments[0].(*ast.StringNode)
		if !ok {
			captureErr = fmt.Errorf("async expressions require literal param/header paths")
			return false
		}
		key := strings.ToLower(strings.TrimSpace(path.Value))
		if callee.Value == "header" {
			if strings.Contains(key, "auth") || strings.Contains(key, "cookie") || strings.Contains(key, "key") || strings.Contains(key, "secret") || strings.Contains(key, "token") {
				captureErr = fmt.Errorf("async expressions cannot persist credential headers")
				return false
			}
			value := normalizeHeaders(input.Headers)[key]
			if len(value) > 4096 {
				captureErr = fmt.Errorf("async expression header exceeds 4096 bytes")
				return false
			}
			frozen.Headers[key] = value
		} else {
			value := gjson.GetBytes(input.Body, path.Value)
			for _, part := range strings.Split(strings.ToLower(path.Value), ".") {
				if part == "key" || part == "api_key" || part == "api-key" || part == "apikey" || part == "access_token" || part == "refresh_token" || part == "authorization" || part == "token" || part == "password" || part == "secret" || part == "cookie" {
					captureErr = fmt.Errorf("async expressions cannot persist credential parameters")
					return false
				}
			}
			if existing, exists := input.Params[path.Value]; exists {
				raw, err := common.Marshal(existing)
				if err != nil {
					captureErr = err
					return false
				}
				value = gjson.ParseBytes(raw)
			}
			if value.Type == gjson.String {
				for _, prefix := range []string{"prompt", "input", "messages", "content", "image", "images", "audio", "video"} {
					if path.Value == prefix || strings.HasPrefix(path.Value, prefix+".") {
						captureErr = fmt.Errorf("async expression cannot persist prompt or media fields")
						return false
					}
				}
			}
			if value.IsArray() || value.IsObject() || len(value.Raw) > 4096 || (value.Type == gjson.String && strings.HasPrefix(value.String(), "data:")) {
				captureErr = fmt.Errorf("async expression params must be scalar fields, not prompts or media")
				return false
			}
			frozen.Params[path.Value] = value.Value()
		}
		return false
	})
	if captureErr != nil {
		return RequestInput{}, captureErr
	}
	// A round trip detaches map values before the asynchronous worker receives them.
	raw, err := common.Marshal(frozen)
	if err != nil {
		return RequestInput{}, err
	}
	err = common.Unmarshal(raw, &frozen)
	return frozen, err
}
