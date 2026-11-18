package types

import "github.com/QuantumNous/new-api/pkg/billingexpr"

type VideoTokenPriceRow struct {
	Resolution string  `json:"resolution"`
	NoVideo    float64 `json:"no_video"`
	HasVideo   float64 `json:"has_video"`
}

type VideoTokenPricingConfig struct {
	UsageField              string               `json:"usage_field"`
	Prices                  []VideoTokenPriceRow `json:"prices"`
	DefaultResolution       string               `json:"default_resolution,omitempty"`
	RequestResolutionField  string               `json:"request_resolution_field,omitempty"`
	ResponseResolutionField string               `json:"response_resolution_field,omitempty"`
	ReferenceVideoField     string               `json:"reference_video_field,omitempty"`
	ReservedTokens          int                  `json:"reserved_tokens,omitempty"`
}

// VideoTokenBilling freezes the selling prices and requested video parameters
// until the asynchronous task's final usage has been settled.
type VideoTokenBilling struct {
	ExpressionSnapshot *billingexpr.BillingSnapshot `json:"expression_snapshot,omitempty"`
	ExpressionRequest  *billingexpr.RequestInput    `json:"expression_request,omitempty"`
	MatchedTier        string                       `json:"matched_tier,omitempty"`
	Pricing            VideoTokenPricingConfig      `json:"pricing"`
	Resolution         string                       `json:"resolution"`
	HasVideo           bool                         `json:"has_video"`
	EstimatedTokens    int                          `json:"estimated_tokens"`
	EstimatedWidth     int                          `json:"estimated_width"`
	EstimatedHeight    int                          `json:"estimated_height"`
	OutputSeconds      int                          `json:"output_seconds"`
	UnitPrice          float64                      `json:"unit_price"`
	Tokens             int                          `json:"tokens,omitempty"`
	TokensSource       string                       `json:"tokens_source,omitempty"`
	ActualWidth        int                          `json:"actual_width,omitempty"`
	ActualHeight       int                          `json:"actual_height,omitempty"`
	InputSeconds       float64                      `json:"input_seconds,omitempty"`
	ActualSeconds      float64                      `json:"actual_seconds,omitempty"`
	FPS                float64                      `json:"fps,omitempty"`
	PrechargedQuota    int                          `json:"precharged_quota"`
	ActualQuota        int                          `json:"actual_quota,omitempty"`
	Settled            bool                         `json:"settled,omitempty"`
	TokenName          string                       `json:"token_name,omitempty"`
}
