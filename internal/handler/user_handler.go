package handler

import (
	"fmt"
	"net/http"

	"antrian-api/internal/dto"
	"antrian-api/internal/middleware"
	"antrian-api/internal/service"

	"github.com/gin-gonic/gin"
)

type UserHandler struct {
	Service           *service.UserService
	PermissionService *service.PermissionService
}

func NewUserHandler(s *service.UserService, p *service.PermissionService) *UserHandler {
	return &UserHandler{Service: s, PermissionService: p}
}

func (h *UserHandler) SetRole(c *gin.Context) {
	targetID, err := parseInt64Param(c, "id")
	if err != nil || targetID <= 0 {
		dto.BadRequest(c, "id tidak valid", nil)
		return
	}
	var req dto.SetUserRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "role wajib diisi", nil)
		return
	}

	// prevent admin lockout by changing own role
	if middleware.UserID(c) == targetID {
		dto.BadRequest(c, "tidak bisa mengubah role akun sendiri", nil)
		return
	}

	user, err := h.Service.SetUserRole(c.Request.Context(), targetID, req.Role)
	if err != nil {
		handleAppError(c, err)
		return
	}

	// async permission cache warm-up for target role (non-blocking; DB remains source of truth)
	if h.PermissionService != nil {
		h.PermissionService.RefreshRoleCacheAsync(user.Role)
	}

	dto.Success(c, http.StatusOK, "role berhasil diperbarui", dto.UserRoleResource{
		ID:    user.ID,
		Email: user.Email,
		Role:  user.Role,
	})
}

func (h *UserHandler) List(c *gin.Context) {
	users, err := h.Service.List(c.Request.Context())
	if err != nil {
		handleAppError(c, err)
		return
	}
	out := make([]dto.UserResource, 0, len(users))
	for _, u := range users {
		out = append(out, dto.UserResource{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role})
	}
	dto.Success(c, http.StatusOK, "ok", out)
}

func (h *UserHandler) GetByID(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	u, err := h.Service.GetByID(c.Request.Context(), id)
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "ok", dto.UserResource{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role})
}

func (h *UserHandler) Create(c *gin.Context) {
	var req dto.CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "data user tidak valid", nil)
		return
	}
	u, err := h.Service.Create(c.Request.Context(), req.Name, req.Email, req.Password, req.Role)
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusCreated, "user dibuat", dto.UserResource{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role})
}

func (h *UserHandler) Update(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req dto.UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "data user tidak valid", nil)
		return
	}
	u, err := h.Service.Update(c.Request.Context(), id, req.Name, req.Email, req.Password, req.Role, req.Role != "")
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "user diperbarui", dto.UserResource{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role})
}

func (h *UserHandler) Delete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if middleware.UserID(c) == id {
		dto.BadRequest(c, "tidak bisa menghapus akun sendiri", nil)
		return
	}
	if err := h.Service.SoftDelete(c.Request.Context(), id); err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "user dihapus", gin.H{"id": id})
}

func (h *UserHandler) Me(c *gin.Context) {
	u, err := h.Service.GetByID(c.Request.Context(), middleware.UserID(c))
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "ok", dto.UserResource{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role})
}

func (h *UserHandler) UpdateMe(c *gin.Context) {
	var req dto.UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "data profile tidak valid", nil)
		return
	}
	// keep email required by service; if empty, load current
	current, err := h.Service.GetByID(c.Request.Context(), middleware.UserID(c))
	if err != nil {
		handleAppError(c, err)
		return
	}
	email := req.Email
	if email == "" {
		email = current.Email
	}
	name := req.Name
	if name == "" {
		name = current.Name
	}
	u, err := h.Service.Update(c.Request.Context(), middleware.UserID(c), name, email, req.Password, "", false)
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "profile diperbarui", dto.UserResource{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role})
}

func (h *UserHandler) DeleteMe(c *gin.Context) {
	if err := h.Service.SoftDelete(c.Request.Context(), middleware.UserID(c)); err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "akun dihapus", gin.H{"id": middleware.UserID(c)})
}

func parseInt64Param(c *gin.Context, _ string) (int64, error) {
	id, ok := parseID(c)
	if !ok {
		return 0, fmt.Errorf("invalid id")
	}
	return id, nil
}
