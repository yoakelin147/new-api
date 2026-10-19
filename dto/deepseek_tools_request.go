package dto

import (
	"encoding/json"

	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

// DeepSeekToolsRequest keeps the original payload, including unknown fields.
// Model is a routing name; it is never injected into the upstream body.
type DeepSeekToolsRequest struct {
	Model   string          `json:"model,omitempty"`
	RawBody json.RawMessage `json:"-"`
}

func (r *DeepSeekToolsRequest) GetTokenCountMeta() *types.TokenCountMeta {
	return &types.TokenCountMeta{TokenType: types.TokenTypeTokenizer}
}

func (r *DeepSeekToolsRequest) IsStream(*gin.Context) bool { return false }

func (r *DeepSeekToolsRequest) SetModelName(name string) { r.Model = name }
