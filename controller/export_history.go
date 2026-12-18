package controller

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

const (
	exportReceiptHeader = "X-Export-Receipt"
	maxExportReceipt    = 4096
)

// The receipt authenticates a set of filters, never the caller. All replay
// routes run the same authentication and current data scope checks as the original.
func exportCipher(c *gin.Context) (cipher.AEAD, []byte, error) {
	if common.CryptoSecret == "" || c.GetInt("id") <= 0 || c.GetInt("role") <= 0 {
		return nil, nil, errors.New("invalid export context")
	}
	mac := hmac.New(sha256.New, []byte(common.CryptoSecret))
	mac.Write([]byte("new-api/export-history/v1"))
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	path := strings.TrimSuffix(strings.TrimSuffix(c.Request.URL.Path, "/replay"), "/")
	scope := fmt.Sprintf("%d:%d:%s", c.GetInt("id"), c.GetInt("role"), path)
	return aead, []byte(scope), err
}

// Issued alongside successful interactive queries, including a single visible
// page that can be downloaded without an additional round trip.
func attachExportReceipt(c *gin.Context, start, end int64) {
	if c.Query("history") != "1" {
		return
	}
	c.Header("Cache-Control", "private, no-store")
	if start <= 0 || end < start {
		return
	}
	c.Header("X-Export-Range", fmt.Sprintf("%d,%d", start, end))
	aead, scope, err := exportCipher(c)
	if err != nil {
		return
	}
	filters := url.Values{}
	for _, name := range []string{"type", "granularity", "model_name", "group", "username", "token_name", "channel", "user_id", "agent_id", "request_id", "upstream_request_id", "stream_status"} {
		if value := c.Query(name); value != "" {
			filters.Set(name, value)
		}
	}
	filters.Set("period", "custom")
	filters.Set("start_timestamp", strconv.FormatInt(start, 10))
	filters.Set("end_timestamp", strconv.FormatInt(end, 10))
	filters.Set("expires", strconv.FormatInt(time.Now().Add(30*24*time.Hour).Unix(), 10))
	encoded := filters.Encode()
	if base64.RawURLEncoding.EncodedLen(len(encoded)+aead.Overhead()) > maxExportReceipt {
		return
	}
	receipt := aead.Seal(nil, nil, []byte(encoded), scope)
	c.Header(exportReceiptHeader, base64.RawURLEncoding.EncodeToString(receipt))
}

func openExportReceipt(c *gin.Context, receipt string, now time.Time) (url.Values, error) {
	invalid := errors.New("invalid or expired export receipt")
	if len(receipt) == 0 || len(receipt) > maxExportReceipt || c.Request.URL.RawQuery != "" {
		return nil, invalid
	}
	aead, scope, err := exportCipher(c)
	if err != nil {
		return nil, invalid
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(receipt)
	if err != nil {
		return nil, invalid
	}
	plaintext, err := aead.Open(nil, nil, raw, scope)
	if err != nil {
		return nil, invalid
	}
	query, err := url.ParseQuery(string(plaintext))
	if err != nil {
		return nil, invalid
	}
	expires, err := strconv.ParseInt(query.Get("expires"), 10, 64)
	if err != nil || expires <= now.Unix() {
		return nil, invalid
	}
	query.Del("expires")
	query.Set("export", "true")
	query.Set("history", "1")
	return query, nil
}

func ReplayExport(handler gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		query, err := openExportReceipt(c, c.GetHeader(exportReceiptHeader), time.Now())
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "导出记录无效或已过期，请重新筛选"})
			return
		}
		// UserAuth accepts an existing session. Other report guards already check
		// the current account in the database, including status and role.
		if c.FullPath() == "/api/cost_statistics/self/replay" {
			user, err := model.GetUserById(c.GetInt("id"), false)
			if err != nil || user.Role != c.GetInt("role") || user.Status != common.UserStatusEnabled {
				c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "无权重新导出"})
				return
			}
		}
		// Do not put decrypted filters on the original request or into access logs.
		// Copy also gives the report handler an empty Gin query cache.
		replay := c.Copy()
		replay.Writer = c.Writer
		replay.Request = c.Request.Clone(c.Request.Context())
		replay.Request.URL.RawQuery = query.Encode()
		handler(replay)
	}
}
