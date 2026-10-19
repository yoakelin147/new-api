package helper

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// DeepSeek validates query/url and optional parameters. Keep the JSON intact.
func GetAndValidateDeepSeekToolsRequest(c *gin.Context) (*dto.DeepSeekToolsRequest, error) {
	request := &dto.DeepSeekToolsRequest{}
	if err := common.UnmarshalBodyReusable(c, request); err != nil {
		return nil, err
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return nil, err
	}
	request.RawBody, err = storage.Bytes()
	if err != nil {
		return nil, err
	}
	if !gjson.ValidBytes(request.RawBody) || common.GetJsonType(request.RawBody) != "object" {
		return nil, errors.New("request body must be a JSON object")
	}
	return request, nil
}
