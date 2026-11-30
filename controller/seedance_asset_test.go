package controller

import (
	"bytes"
	"github.com/QuantumNous/new-api/relay/channel/task/doubao"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSeedanceAssetsEndToEnd(t *testing.T) {
	for _, path := range []string{dto.SeedanceAssetsYujingPath, dto.SeedanceAssetsK23Path} {
		t.Run(path, func(t *testing.T) {
			var calls atomic.Int32
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.URL.Path != path || r.Header.Get("Authorization") != "Bearer supplier-key" || r.URL.Query().Get("Version") != dto.SeedanceAssetsVersion {
					t.Error("incorrect supplier request")
					w.WriteHeader(400)
					return
				}
				action := r.URL.Query().Get("Action")
				var body map[string]any
				if r.Method == http.MethodPost {
					if err := common.DecodeJson(r.Body, &body); err != nil {
						t.Error(err)
					}
				}
				result := map[string]any{}
				switch action {
				case "CreateAssetGroup":
					if r.Method != http.MethodPost || body["GroupType"] != "AIGC" {
						t.Error("wrong create group contract")
					}
					result["Id"] = "upstream-group"
				case "GetAssetGroup":
					if path == dto.SeedanceAssetsYujingPath {
						if r.Method != http.MethodGet || r.URL.Query().Get("Id") != "upstream-group" {
							t.Error("wrong get group query")
						}
					} else if r.Method != http.MethodPost || body["Id"] != "upstream-group" {
						t.Error("wrong get group body")
					}
					result["Id"] = "upstream-group"
				case "CreateAsset":
					if body["GroupId"] != "upstream-group" || body["AssetType"] != "Image" {
						t.Error("wrong supplier group or type")
					}
					result["Id"] = "upstream-asset"
				case "GetAsset":
					if path == dto.SeedanceAssetsYujingPath {
						if r.Method != http.MethodGet || r.ContentLength != 0 || r.URL.Query().Get("Id") != "upstream-asset" {
							t.Error("wrong Yujing GET contract")
						}
					} else if r.Method != http.MethodPost || body["Id"] != "upstream-asset" {
						t.Error("wrong K23 POST contract")
					}
					result["Id"], result["Status"] = "upstream-asset", "Active"
				case "DeleteAsset", "DeleteAssetGroup":
					if path == dto.SeedanceAssetsYujingPath {
						_, _ = w.Write([]byte(`{"success":true,"data":null}`))
						return
					}
					if action == "DeleteAssetGroup" {
						result["Id"] = body["Id"]
					}
				default:
					t.Errorf("unexpected upstream action %s", action)
					w.WriteHeader(400)
					return
				}
				data, _ := common.Marshal(map[string]any{"Result": result})
				_, _ = w.Write(data)
			}))
			defer provider.Close()
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
			require.NoError(t, err)
			conn, err := db.DB()
			require.NoError(t, err)
			conn.SetMaxOpenConns(1)
			oldDB, oldCache, oldSQLite := model.DB, common.MemoryCacheEnabled, common.UsingSQLite
			t.Cleanup(func() {
				model.DB, common.MemoryCacheEnabled, common.UsingSQLite = oldDB, oldCache, oldSQLite
				_ = conn.Close()
			})
			initModelListColumnNames(t)
			model.DB, common.MemoryCacheEnabled, common.UsingSQLite = db, false, true
			require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.SeedanceAsset{}))
			channel := model.Channel{Type: constant.ChannelTypeDoubaoVideo, Status: common.ChannelStatusEnabled, Key: "supplier-key", BaseURL: &provider.URL}
			settings := dto.ChannelSettings{RequestPathRewrite: []dto.RequestPathRewriteRule{{TargetPath: path, Conditions: map[string]string{"request_path": dto.SeedanceAssetsRoute}}}}
			channel.SetSetting(settings)
			require.NoError(t, channel.ValidateSettings())
			require.NoError(t, db.Create(&channel).Error)
			require.NoError(t, db.Create(&model.Ability{Model: "seedance-test", Group: "default", ChannelId: channel.Id, Enabled: true}).Error)
			route := gin.New()
			route.POST(dto.SeedanceAssetsRoute+"/:action", func(c *gin.Context) {
				user := 1
				if c.GetHeader("Fixture-User") == "other" {
					user = 2
				}
				c.Set("id", user)
				common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
				SeedanceAssetLibrary(c)
			})
			request := func(action string, body map[string]any, other bool, status int) *httptest.ResponseRecorder {
				t.Helper()
				raw, err := common.Marshal(body)
				require.NoError(t, err)
				req := httptest.NewRequest(http.MethodPost, dto.SeedanceAssetsRoute+"/"+action, bytes.NewReader(raw))
				if other {
					req.Header.Set("Fixture-User", "other")
				}
				rec := httptest.NewRecorder()
				route.ServeHTTP(rec, req)
				require.Equal(t, status, rec.Code, rec.Body.String())
				return rec
			}
			idOf := func(rec *httptest.ResponseRecorder) string {
				t.Helper()
				var data struct {
					Result struct {
						ID string `json:"Id"`
					}
				}
				require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &data))
				return data.Result.ID
			}
			group := idOf(request("CreateAssetGroup", map[string]any{"model": "seedance-test", "Name": "group"}, false, 200))
			require.True(t, strings.HasPrefix(group, model.SeedanceGroupIDPrefix))
			require.Equal(t, group, idOf(request("GetAssetGroup", map[string]any{"Id": group}, false, 200)))
			asset := idOf(request("CreateAsset", map[string]any{"GroupId": group, "URL": "https://example.com/image.jpg", "AssetType": "Image"}, false, 200))
			require.True(t, strings.HasPrefix(asset, model.SeedanceAssetIDPrefix))
			args := map[string]any{"Id": asset}
			request("GetAsset", args, true, 404)
			record := request("GetAsset", args, false, 200)
			require.Contains(t, record.Body.String(), `"Status":"Active"`)
			require.NotContains(t, record.Body.String(), "upstream-asset")
			require.Contains(t, request("ListAssets", map[string]any{}, true, 200).Body.String(), `"Items":[]`)
			require.EqualValues(t, 4, calls.Load())
			request("UpdateAsset", map[string]any{"Id": asset, "Name": "renamed"}, false, 200)
			request("UpdateAssetGroup", map[string]any{"Id": group, "Description": "updated"}, false, 200)
			require.EqualValues(t, 4, calls.Load()) // Display edits remain local for both suppliers.
			require.Contains(t, request("ListAssets", map[string]any{}, false, 200).Body.String(), "renamed")
			require.Contains(t, request("ListAssetGroups", map[string]any{}, false, 200).Body.String(), "updated")
			request("DeleteAssetGroup", map[string]any{"Id": group}, false, 409)

			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Set("id", 1)
			common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
			content := []any{map[string]any{"type": "image_url", "image_url": map[string]any{"url": "asset://" + asset}}}
			video := map[string]any{"model": "seedance-test", "content": content}
			raw, err := common.Marshal(video)
			require.NoError(t, err)
			c.Request = httptest.NewRequest(http.MethodPost, constant.DoubaoVideoTaskPath, bytes.NewReader(raw))
			c.Request.Header.Set("Content-Type", "application/json")
			defer common.CleanupBodyStorage(c)
			require.NoError(t, service.PrepareSeedanceAssetReferences(c))
			filter := service.BuildAsyncTaskChannelFilter(c, "seedance-test")
			require.True(t, filter(&channel))
			rotated := channel
			rotated.Key = "different-key"
			require.False(t, filter(&rotated))
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelId: channel.Id, ChannelBaseUrl: provider.URL, ChannelSetting: settings, ApiKey: channel.Key}}
			info.ChannelType = constant.ChannelTypeDoubaoVideo
			info.UpstreamModelName = "seedance-test"
			info.TaskRelayInfo = &relaycommon.TaskRelayInfo{}
			adaptor := &doubao.TaskAdaptor{}
			adaptor.Init(info)
			require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
			outbound, err := adaptor.BuildRequestBody(c, info)
			require.NoError(t, err)
			encoded, err := io.ReadAll(outbound)
			require.NoError(t, err)
			require.Contains(t, string(encoded), "asset://upstream-asset")
			require.NotContains(t, string(encoded), asset)
			video["input_reference"] = "AsSeT://upstream-asset"
			_, err = service.RewriteSeedanceAssetReferences(c, info, video)
			require.Error(t, err)
			request("DeleteAsset", args, false, 200)
			request("GetAsset", args, false, 404)
			request("DeleteAssetGroup", map[string]any{"Id": group}, false, 200)
		})
	}
}

func TestSeedanceAssetMediaURLValidation(t *testing.T) {
	for _, value := range []string{"http://127.0.0.1/a", "http://[::1]/a", "http://localhost./a", "file:///a", "https://user@example.com/a", "https://example.com:8080/a", "data:image/png;base64,AA", "http://127.1/a"} {
		require.False(t, validSeedanceAssetMediaURL(value), value)
	}
	require.True(t, validSeedanceAssetMediaURL("https://example.com/a?expiry=123"))
}
