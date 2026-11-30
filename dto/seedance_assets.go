package dto

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	SeedanceAssetsRoute   = "/v1/seedance/assets"
	SeedanceAssetsVersion = "2024-01-01"
	// Only for compatibility with saved rules that predate the method setting.
	SeedanceAssetsYujingPath = "/seedance-gateway"
)

// SeedanceAssetTarget validates the operator-configured relative endpoint without changing its trailing slash.
func (rule RequestPathRewriteRule) SeedanceAssetTarget() (*url.URL, error) {
	path := strings.TrimSpace(rule.TargetPath)
	target, err := url.ParseRequestURI(path)
	if err != nil || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || target.IsAbs() || target.Host != "" || strings.ContainsAny(path, "?#\\{}") || strings.HasPrefix(target.Path, "//") || strings.ContainsAny(target.Path, "\\\r\n\t\x00") {
		return nil, fmt.Errorf("素材库上游请求路径必须以 / 开头，且不能包含域名、查询参数、片段或占位符")
	}
	switch rule.AssetQueryMethod {
	case "", http.MethodGet, http.MethodPost:
		return target, nil
	default:
		return nil, fmt.Errorf("素材查询请求方式仅支持 GET 或 POST")
	}
}

func (s ChannelSettings) SeedanceAssetRewrite() RequestPathRewriteRule {
	for _, rule := range s.RequestPathRewrite {
		if len(rule.Conditions) == 1 && strings.TrimSpace(rule.Conditions["request_path"]) == SeedanceAssetsRoute {
			if _, err := rule.SeedanceAssetTarget(); err == nil {
				rule.TargetPath = strings.TrimSpace(rule.TargetPath)
				return rule
			}
			break
		}
	}
	return RequestPathRewriteRule{}
}

func (s ChannelSettings) SeedanceAssetSupplierPath() string {
	return s.SeedanceAssetRewrite().TargetPath
}
