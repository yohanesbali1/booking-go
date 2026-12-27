package middleware

import (
	"strconv"
	"strings"

	"antrian-api/internal/dto"
	"antrian-api/internal/util"

	"github.com/gin-gonic/gin"
)

const (
	ContextUserIDKey = "user_id"
	ContextRoleKey   = "role"
)

func Auth(secret []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, found := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !found || strings.TrimSpace(raw) == "" {
			dto.Unauthorized(c, "token tidak valid")
			c.Abort()
			return
		}
		claims, err := util.ParseToken(secret, raw)
		if err != nil {
			dto.Unauthorized(c, "token tidak valid")
			c.Abort()
			return
		}
		id, err := strconv.ParseInt(claims.Subject, 10, 64)
		if err != nil {
			dto.Unauthorized(c, "token tidak valid")
			c.Abort()
			return
		}
		c.Set(ContextUserIDKey, id)
		c.Set(ContextRoleKey, claims.Role)
		c.Next()
	}
}

func UserID(c *gin.Context) int64 {
	v, _ := c.Get(ContextUserIDKey)
	id, _ := v.(int64)
	return id
}

func AbortWithJSON(c *gin.Context, code int, message string) {
	c.AbortWithStatusJSON(code, dto.Response{Success: false, Message: message})
}
