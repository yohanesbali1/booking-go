package handler

import (
	"net/http"
	"strings"

	"antrian-api/internal/dto"
	"antrian-api/internal/service"

	"github.com/gin-gonic/gin"
)

type RBACHandler struct {
	Service *service.RBACService
}

func NewRBACHandler(s *service.RBACService) *RBACHandler { return &RBACHandler{Service: s} }

func (h *RBACHandler) ListRoles(c *gin.Context) {
	roles, err := h.Service.ListRoles(c.Request.Context())
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "ok", roles)
}

func (h *RBACHandler) CreateRole(c *gin.Context) {
	var req struct {
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "name wajib diisi", nil)
		return
	}
	name, err := h.Service.CreateRole(c.Request.Context(), req.Name)
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusCreated, "role dibuat", gin.H{"name": name})
}

func (h *RBACHandler) DeleteRole(c *gin.Context) {
	name := strings.TrimSpace(c.Param("name"))
	if err := h.Service.DeleteRole(c.Request.Context(), name); err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "role dihapus", gin.H{"name": name})
}

func (h *RBACHandler) ListPermissions(c *gin.Context) {
	perms, err := h.Service.ListPermissions(c.Request.Context())
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "ok", perms)
}

func (h *RBACHandler) CreatePermission(c *gin.Context) {
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "code wajib diisi", nil)
		return
	}
	code, err := h.Service.CreatePermission(c.Request.Context(), req.Code)
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusCreated, "permission dibuat", gin.H{"code": code})
}

func (h *RBACHandler) DeletePermission(c *gin.Context) {
	code := strings.TrimSpace(c.Param("code"))
	if err := h.Service.DeletePermission(c.Request.Context(), code); err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "permission dihapus", gin.H{"code": code})
}

func (h *RBACHandler) RolePermissions(c *gin.Context) {
	perms, err := h.Service.RolePermissions(c.Request.Context(), c.Param("name"))
	if err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "ok", perms)
}

func (h *RBACHandler) Grant(c *gin.Context) {
	var req service.RolePermissionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "role dan permission wajib diisi", nil)
		return
	}
	if err := h.Service.Grant(c.Request.Context(), req.Role, req.Permission); err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "permission diberikan", req)
}

func (h *RBACHandler) Revoke(c *gin.Context) {
	var req service.RolePermissionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "role dan permission wajib diisi", nil)
		return
	}
	if err := h.Service.Revoke(c.Request.Context(), req.Role, req.Permission); err != nil {
		handleAppError(c, err)
		return
	}
	dto.Success(c, http.StatusOK, "permission dicabut", req)
}
