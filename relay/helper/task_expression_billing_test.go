package helper

import (
	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVideoTaskExpressionPrechargeAndProtocolScope(t *testing.T) {
	saved := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error { saved[key] = value; return nil }))
	t.Cleanup(func() { require.NoError(t, config.GlobalConfig.LoadFromDB(saved)) })
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{"billing_setting.billing_mode": `{"video-test":"tiered_expr"}`, "billing_setting.billing_expr": `{"video-test":"video(\"auto\",0,\"\",\"\",\"\",\"480p\", video_has_reference ? tier(\"with\",c*22) : tier(\"without\",c*37))"}`}))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{"model":"video-test","prompt":"private prompt","seconds":"4","resolution":"480p"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("async_video_expression", true)
	c.Set("task_request", relaycommon.TaskSubmitReq{Duration: 4})
	t.Cleanup(func() { common.CleanupBodyStorage(c) })
	info := &relaycommon.RelayInfo{OriginModelName: "video-test", UsingGroup: "default", UserGroup: "default"}
	price, err := ModelPriceHelperPerCall(c, info)
	require.NoError(t, err)
	require.Equal(t, 710955, price.Quota)
	require.Equal(t, 38430, price.VideoTokenBilling.EstimatedTokens)
	raw, err := common.Marshal(price.VideoTokenBilling)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "private prompt")
	_, err = ModelPriceHelper(c, info, 100, &types.TokenCountMeta{})
	require.Error(t, err)
}
