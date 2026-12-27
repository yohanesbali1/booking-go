package middleware

import (
	"context"

	"antrian-api/internal/dto"

	"github.com/gin-gonic/gin"
)

type PermissionChecker interface {
	Can(ctx context.Context, role, permission string) (bool, error)
}

func RequirePermission(checker PermissionChecker, permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get(ContextRoleKey)
		roleStr, _ := role.(string)
		ok, err := checker.Can(c.Request.Context(), roleStr, permission)
		if err != nil {
			dto.InternalError(c, "database error")
			c.Abort()
			return
		}
		if !ok {
			dto.Forbidden(c, "akses ditolak")
			c.Abort()
			return
		}
		c.Next()
	}
}
