package service

import (
	"fmt"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"net/http"
)

func PrepareGroupChainReservation(c *gin.Context, info *relaycommon.RelayInfo, quota int) *types.NewAPIError {
	if quota < 0 {
		return types.NewErrorWithStatusCode(fmt.Errorf("invalid group-chain reservation quota"), types.ErrorCodeModelPriceError, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	if (len(GetTokenGroupChain(c)) == 0 && info.AgentPrice == nil && !info.AgentWallet) || info.PriceData.FreeModel {
		return nil
	}
	if info.Billing == nil {
		return PreConsumeBilling(c, quota, info)
	}
	if err := info.Billing.Reserve(quota); err != nil {
		return types.NewError(err, types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry())
	}
	info.FinalPreConsumedQuota = info.Billing.GetPreConsumedQuota()
	return nil
}
