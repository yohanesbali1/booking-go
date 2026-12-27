package handler

import (
	"errors"
	"net/http"
	"strings"

	"antrian-api/internal/dto"
	"antrian-api/internal/service"

	"github.com/gin-gonic/gin"
)

type AuthHandler struct {
	Service *service.AuthService
}

func NewAuthHandler(s *service.AuthService) *AuthHandler {
	return &AuthHandler{Service: s}
}

func (h *AuthHandler) Register(c *gin.Context) {
	var req dto.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "email atau password tidak valid (8-72 karakter)", nil)
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	// pastikan batas byte bcrypt dijaga eksplisit
	if len([]byte(req.Password)) > 72 {
		dto.BadRequest(c, "email atau password tidak valid (8-72 karakter)", nil)
		return
	}
	email, err := h.Service.Register(c.Request.Context(), email, req.Password)
	if err != nil {
		var appErr *service.AppError
		if errors.As(err, &appErr) {
			switch {
			case errors.Is(appErr.Err, service.ErrEmailExists):
				dto.Conflict(c, appErr.Message)
				return
			case errors.Is(appErr.Err, service.ErrInvalidInput):
				dto.BadRequest(c, appErr.Message, nil)
				return
			}
		}
		dto.InternalError(c, "database error")
		return
	}
	dto.Success(c, http.StatusCreated, "register berhasil", dto.RegisterResource{Email: email})
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "email atau password tidak valid (8-72 karakter)", nil)
		return
	}
	if len([]byte(req.Password)) > 72 {
		dto.Unauthorized(c, "email atau password salah")
		return
	}
	token, err := h.Service.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		var appErr *service.AppError
		if errors.As(err, &appErr) && errors.Is(appErr.Err, service.ErrInvalidCredentials) {
			dto.Unauthorized(c, appErr.Message)
			return
		}
		dto.InternalError(c, "gagal login")
		return
	}
	dto.Success(c, http.StatusOK, "login berhasil", dto.AuthTokenResource{Token: token})
}
