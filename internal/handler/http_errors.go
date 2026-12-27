package handler

import (
	"errors"

	"antrian-api/internal/dto"
	"antrian-api/internal/service"

	"github.com/gin-gonic/gin"
)

func handleAppError(c *gin.Context, err error) {
	var appErr *service.AppError
	if errors.As(err, &appErr) {
		switch {
		case errors.Is(appErr.Err, service.ErrInvalidInput):
			dto.BadRequest(c, appErr.Message, nil)
			return
		case errors.Is(appErr.Err, service.ErrInvalidCredentials):
			dto.Unauthorized(c, appErr.Message)
			return
		case errors.Is(appErr.Err, service.ErrForbidden):
			dto.Forbidden(c, appErr.Message)
			return
		case errors.Is(appErr.Err, service.ErrNotFound):
			dto.NotFound(c, appErr.Message)
			return
		case errors.Is(appErr.Err, service.ErrConflict), errors.Is(appErr.Err, service.ErrEmailExists):
			dto.Conflict(c, appErr.Message)
			return
		case errors.Is(appErr.Err, service.ErrUnavailable):
			dto.ServiceUnavailable(c, appErr.Message)
			return
		}
	}
	dto.InternalError(c, "database error")
}
