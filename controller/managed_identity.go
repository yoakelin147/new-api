package controller

import (
	"crypto/hmac"
	"encoding/base64"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// The public username is the indexed lookup key. Only the MAC depends on the
// internal ID, so reassignment of a username cannot retarget a stale action.
func accountRef(viewerID, id int, username string) string {
	mac := common.GenerateHMAC(fmt.Sprintf("managed-account:v1:%d:%d:%s", viewerID, id, username))
	return "u_" + base64.RawURLEncoding.EncodeToString([]byte(username)) + "." + mac[:32]
}

// References identify a subject, not a permission. The existing ownership and
// sales assignment checks still run after resolution, including in batch writes.
func accountIDs(c *gin.Context, refs []string) ([]int, error) {
	if len(refs) == 0 || len(refs) > model.MaxAgentCustomerBatchIDs {
		return nil, errInvalidManagedUserId
	}
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		name, tag, ok := strings.Cut(ref, ".")
		if !ok || !strings.HasPrefix(name, "u_") || len(name) > 128 || len(tag) != 32 {
			return nil, errInvalidManagedUserId
		}
		decoded, err := base64.RawURLEncoding.DecodeString(name[2:])
		if err != nil || len(decoded) == 0 {
			return nil, errInvalidManagedUserId
		}
		names = append(names, string(decoded))
	}
	var users []model.User
	if err := model.DB.WithContext(c.Request.Context()).Select("id", "username").Where("username IN ?", names).Find(&users).Error; err != nil {
		return nil, err
	}
	byName := make(map[string]int, len(users))
	for _, user := range users {
		byName[user.Username] = user.Id
	}
	ids := make([]int, len(names))
	for i, name := range names {
		id := byName[name]
		if id <= 0 || !hmac.Equal([]byte(refs[i]), []byte(accountRef(c.GetInt("id"), id, name))) {
			return nil, errInvalidManagedUserId
		}
		ids[i] = id
	}
	return ids, nil
}

func managedAccountID(c *gin.Context, raw string) (int, error) {
	if strings.HasPrefix(raw, "u_") {
		ids, err := accountIDs(c, []string{raw})
		if err != nil {
			return 0, err
		}
		return ids[0], nil
	}
	// Existing API clients may still submit an authorized numeric ID.
	return strconv.Atoi(raw)
}

func sendManagedSubjects(c *gin.Context, subjects []model.ManagedCustomerSummary) {
	if c.GetInt("role") >= common.RoleAdminUser {
		common.ApiSuccess(c, subjects)
		return
	}
	type subject struct {
		model.ManagedCustomerSummary
		Ref string `json:"id"`
	}
	items := make([]subject, 0, len(subjects))
	for _, s := range subjects {
		items = append(items, subject{s, accountRef(c.GetInt("id"), s.Id, s.Username)})
	}
	common.ApiSuccess(c, items)
}

var auditUserNumber = regexp.MustCompile(`(?i)\s*[（(]\s*(?:user[ _-]?)?id\s*[:：]\s*#?\d+\s*[)）]`)

// Redact the response copy only. The administrator audit trail stays intact.
func hideManagedLogIDs(logs []*model.Log) {
	for _, log := range logs {
		log.UserId = 0
		if log.Type == model.LogTypeManage {
			log.Content = auditUserNumber.ReplaceAllString(log.Content, "")
		}
		if log.Other == "" {
			continue
		}
		other, err := common.StrToMap(log.Other)
		if err != nil || other == nil {
			log.Other = "{}"
			continue
		}
		removeIdentityFields(other)
		log.Other = common.MapToJsonStr(other)
	}
}

func removeIdentityFields(value any) {
	switch fields := value.(type) {
	case map[string]any:
		for key, field := range fields {
			switch strings.ToLower(key) {
			case "id", "user_id", "uid", "userid", "agent_id", "admin_id", "customer_id", "sales_user_ids", "operator_id", "manager_user_id", "customer_user_id", "target_user_id":
				delete(fields, key)
			default:
				removeIdentityFields(field)
			}
		}
	case []any:
		for _, field := range fields {
			removeIdentityFields(field)
		}
	}
}
