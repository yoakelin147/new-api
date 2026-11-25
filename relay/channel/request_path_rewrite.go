package channel

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/dto"
)

// RewriteRequestPath changes only the upstream path. A task submit rule also
// matches its corresponding polling path, retaining the escaped upstream ID.
func RewriteRequestPath(rules []dto.RequestPathRewriteRule, requestPath, requestURL, taskID string) (string, error) {
	var target string
	for _, rule := range rules {
		if len(rule.Conditions) == 0 {
			continue
		}
		matched := true
		for condition, value := range rule.Conditions {
			if condition != "request_path" {
				matched = false
				break
			}
			source := strings.TrimSpace(value)
			matched = source == requestPath || (taskID != "" && source == strings.TrimSuffix(requestPath, "/{task_id}"))
			if !matched {
				break
			}
		}
		if matched {
			target = rule.TargetPath
			break
		}
	}
	if target == "" {
		return requestURL, nil
	}
	target = strings.TrimSpace(target)
	if !strings.HasPrefix(target, "/") {
		return "", fmt.Errorf("request path rewrite target must start with '/'")
	}
	if strings.Contains(target, "{task_id}") && taskID == "" {
		return "", fmt.Errorf("request path rewrite requires an upstream task ID")
	}
	if taskID != "" {
		path, query, hasQuery := strings.Cut(target, "?")
		if strings.Contains(target, "{task_id}") {
			path = strings.ReplaceAll(path, "{task_id}", url.PathEscape(taskID))
			query = strings.ReplaceAll(query, "{task_id}", url.QueryEscape(taskID))
		} else {
			path = strings.TrimRight(path, "/") + "/" + url.PathEscape(taskID)
		}
		target = path
		if hasQuery {
			target += "?" + query
		}
	}
	targetURL, err := url.ParseRequestURI(target)
	if err != nil || targetURL.IsAbs() || targetURL.Host != "" || targetURL.Fragment != "" {
		return "", fmt.Errorf("invalid request path rewrite target %q", target)
	}
	upstreamURL, err := url.Parse(requestURL)
	if err != nil {
		return "", fmt.Errorf("parse upstream request url failed: %w", err)
	}
	upstreamURL.Path = targetURL.Path
	upstreamURL.RawPath = targetURL.RawPath
	upstreamURL.RawQuery = targetURL.RawQuery
	return upstreamURL.String(), nil
}
