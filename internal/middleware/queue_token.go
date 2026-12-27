package middleware

import (
	"context"
	"errors"
	"strings"

	"antrian-api/internal/dto"
	"antrian-api/internal/service"

	"github.com/gin-gonic/gin"
)

const (
	ContextQueueSessionKey = "queue_session_id"
	ContextQueueTokenKey   = "queue_token"
)

type QueueAccessChecker interface {
	Validate(ctx context.Context, token string, userID int64) (dto.ValidateResource, error)
}

// QueueToken mewajibkan token Dragonfly yang valid + cocok dengan user di JWT.
func QueueToken(checker QueueAccessChecker) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := strings.TrimSpace(c.GetHeader("X-Queue-Token"))
		if token == "" {
			token = strings.TrimSpace(c.Query("token"))
		}
		if token == "" {
			dto.Unauthorized(c, "X-Queue-Token wajib diisi")
			c.Abort()
			return
		}
		v, err := checker.Validate(c.Request.Context(), token, UserID(c))
		if err != nil {
			switch {
			case errors.Is(err, service.ErrForbidden):
				dto.Forbidden(c, err.Error())
			case errors.Is(err, service.ErrUnavailable):
				dto.ServiceUnavailable(c, err.Error())
			default:
				dto.Unauthorized(c, "token antrean tidak valid atau sudah expired")
			}
			c.Abort()
			return
		}
		c.Set(ContextQueueSessionKey, v.SessionID)
		c.Set(ContextQueueTokenKey, token)
		c.Next()
	}
}

func QueueSessionID(c *gin.Context) string {
	v, _ := c.Get(ContextQueueSessionKey)
	s, _ := v.(string)
	return s
}

func QueueTokenValue(c *gin.Context) string {
	v, _ := c.Get(ContextQueueTokenKey)
	s, _ := v.(string)
	return s
}
