package middleware

import (
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// PersonalAccessTokenAuth derives identity only from the profile access token.
// Session cookies and relay API keys do not authorize this endpoint.
func PersonalAccessTokenAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"success": false, "message": "a personal access token is required"})
			return
		}
		user, err := model.ValidateAccessToken(raw)
		if err != nil {
			common.SysError("personal access token validation failed: " + err.Error())
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "authentication is temporarily unavailable"})
			return
		}
		if user == nil || user.Id <= 0 || !validUserInfo(user.Username, user.Role) || user.Role < common.RoleCommonUser {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"success": false, "message": "invalid personal access token"})
			return
		}
		if user.Status != common.UserStatusEnabled {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"success": false, "message": "user is disabled"})
			return
		}
		if header := c.GetHeader("New-Api-User"); header != "" && header != strconv.Itoa(user.Id) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"success": false, "message": "user ID does not match the personal access token"})
			return
		}
		c.Set("id", user.Id)
		c.Set("username", user.Username)
		c.Set("role", user.Role)
		c.Set("group", user.Group)
		c.Set("use_access_token", true)
		c.Next()
	}
}
