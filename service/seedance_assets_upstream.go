package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
)

func seedanceSupplierAssetRequest(base string, rule dto.RequestPathRewriteRule, action, id string) (string, string, error) {
	upstream, err := rule.SeedanceAssetTarget()
	if err != nil {
		return "", "", err
	}
	target, err := url.Parse(base)
	if err != nil || target.Host == "" || target.User != nil || target.Fragment != "" || target.RawQuery != "" || (target.Scheme != "http" && target.Scheme != "https") {
		return "", "", fmt.Errorf("invalid asset supplier URL")
	}
	query := url.Values{"Action": {action}, "Version": {dto.SeedanceAssetsVersion}}
	method := http.MethodPost
	if action == "GetAsset" || action == "GetAssetGroup" {
		if rule.AssetQueryMethod == http.MethodGet || (rule.AssetQueryMethod == "" && rule.TargetPath == dto.SeedanceAssetsYujingPath) {
			method = http.MethodGet
			query.Set("Id", id)
		}
	}
	target.RawPath = strings.TrimRight(target.EscapedPath(), "/") + upstream.EscapedPath()
	target.Path = strings.TrimRight(target.Path, "/") + upstream.Path
	target.RawQuery = query.Encode()
	return method, target.String(), nil
}

type SeedanceSupplierAssetResult struct {
	ID     string `json:"Id"`
	Status string `json:"Status"`
}

// CallSeedanceAssetSupplier sends one request to the configured channel, never to the media URL.
func CallSeedanceAssetSupplier(ctx context.Context, ch *model.Channel, action string, body map[string]any) (SeedanceSupplierAssetResult, int, error) {
	var result SeedanceSupplierAssetResult
	settings := ch.GetSetting()
	id, _ := body["Id"].(string)
	method, target, err := seedanceSupplierAssetRequest(ch.GetBaseURL(), settings.SeedanceAssetRewrite(), action, id)
	if err != nil {
		return result, 0, err
	}
	var payload io.Reader
	if method == http.MethodPost {
		data, err := common.Marshal(body)
		if err != nil {
			return result, 0, err
		}
		payload = bytes.NewReader(data)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, target, payload)
	if err != nil {
		return result, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(ch.Key))
	req.Header.Set("Accept", "application/json")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	client, err := NewProxyHttpClient(settings.Proxy)
	if err != nil {
		return result, 0, err
	}
	direct := *client
	direct.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := direct.Do(req)
	if err != nil {
		return result, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return result, resp.StatusCode, fmt.Errorf("supplier rejected asset operation")
	}
	const limit = 256 << 10
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(raw) > limit {
		return result, 0, fmt.Errorf("invalid supplier response size")
	}
	var envelope struct {
		ResponseMetadata *struct {
			Error *struct{ Code, Message string }
		}
		Result  *SeedanceSupplierAssetResult
		Success *bool
	}
	if err := common.Unmarshal(raw, &envelope); err != nil {
		return result, 0, err
	}
	if envelope.ResponseMetadata != nil && envelope.ResponseMetadata.Error != nil {
		return result, 0, fmt.Errorf("supplier returned an asset error")
	}
	if envelope.Success != nil && !*envelope.Success {
		return result, 0, fmt.Errorf("supplier returned an asset error")
	}
	if envelope.Result != nil {
		result = *envelope.Result
	} else if envelope.Success == nil || !*envelope.Success || !strings.HasPrefix(action, "Delete") {
		return result, 0, fmt.Errorf("missing supplier result")
	}
	return result, resp.StatusCode, nil
}
