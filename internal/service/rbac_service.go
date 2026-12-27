package service

import (
	"context"
	"strings"

	"gorm.io/gorm"
)

type RBACService struct {
	DB                *gorm.DB
	PermissionService *PermissionService
}

func NewRBACService(db *gorm.DB, perms *PermissionService) *RBACService {
	return &RBACService{DB: db, PermissionService: perms}
}

func cleanCode(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func (s *RBACService) ListRoles(ctx context.Context) ([]string, error) {
	var out []string
	err := s.DB.WithContext(ctx).Table("roles").Order("name asc").Pluck("name", &out).Error
	return out, err
}

func (s *RBACService) CreateRole(ctx context.Context, name string) (string, error) {
	name = cleanCode(name)
	if name == "" || len(name) > 64 {
		return "", NewAppError(ErrInvalidInput, "nama role tidak valid")
	}
	res := s.DB.WithContext(ctx).Exec(`INSERT INTO roles(name) VALUES (?) ON CONFLICT (name) DO NOTHING`, name)
	if res.Error != nil {
		return "", res.Error
	}
	if res.RowsAffected == 0 {
		return "", NewAppError(ErrConflict, "role sudah ada")
	}
	return name, nil
}

func (s *RBACService) DeleteRole(ctx context.Context, name string) error {
	name = cleanCode(name)
	if name == "admin" || name == "customer" {
		return NewAppError(ErrConflict, "role sistem tidak bisa dihapus")
	}
	var used int64
	if err := s.DB.WithContext(ctx).Table("users").Where("role = ? AND deleted_at IS NULL", name).Count(&used).Error; err != nil {
		return err
	}
	if used > 0 {
		return NewAppError(ErrConflict, "role masih dipakai user")
	}
	res := s.DB.WithContext(ctx).Exec(`DELETE FROM roles WHERE name = ?`, name)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return NewAppError(ErrNotFound, "role tidak ditemukan")
	}
	s.invalidate(name)
	return nil
}

func (s *RBACService) ListPermissions(ctx context.Context) ([]string, error) {
	var out []string
	err := s.DB.WithContext(ctx).Table("permissions").Order("code asc").Pluck("code", &out).Error
	return out, err
}

func (s *RBACService) CreatePermission(ctx context.Context, code string) (string, error) {
	code = cleanCode(code)
	if code == "" || len(code) > 128 || !strings.Contains(code, ":") {
		return "", NewAppError(ErrInvalidInput, "format permission harus resource:action")
	}
	res := s.DB.WithContext(ctx).Exec(`INSERT INTO permissions(code) VALUES (?) ON CONFLICT (code) DO NOTHING`, code)
	if res.Error != nil {
		return "", res.Error
	}
	if res.RowsAffected == 0 {
		return "", NewAppError(ErrConflict, "permission sudah ada")
	}
	return code, nil
}

func (s *RBACService) DeletePermission(ctx context.Context, code string) error {
	code = cleanCode(code)
	res := s.DB.WithContext(ctx).Exec(`DELETE FROM permissions WHERE code = ?`, code)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return NewAppError(ErrNotFound, "permission tidak ditemukan")
	}
	s.invalidateAll()
	return nil
}

func (s *RBACService) RolePermissions(ctx context.Context, role string) ([]string, error) {
	role = cleanCode(role)
	var out []string
	err := s.DB.WithContext(ctx).Table("role_permissions").Where("role_name = ?", role).Order("permission_code asc").Pluck("permission_code", &out).Error
	return out, err
}

type RolePermissionRequest struct {
	Role       string `json:"role"`
	Permission string `json:"permission"`
}

func (s *RBACService) Grant(ctx context.Context, role, permission string) error {
	role, permission = cleanCode(role), cleanCode(permission)
	if role == "" || permission == "" {
		return NewAppError(ErrInvalidInput, "role dan permission wajib diisi")
	}
	res := s.DB.WithContext(ctx).Exec(`INSERT INTO role_permissions(role_name, permission_code)
		SELECT ?, ? WHERE EXISTS (SELECT 1 FROM roles WHERE name = ?) AND EXISTS (SELECT 1 FROM permissions WHERE code = ?)
		ON CONFLICT DO NOTHING`, role, permission, role, permission)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return NewAppError(ErrConflict, "role/permission tidak ditemukan atau mapping sudah ada")
	}
	s.invalidate(role)
	return nil
}

func (s *RBACService) Revoke(ctx context.Context, role, permission string) error {
	role, permission = cleanCode(role), cleanCode(permission)
	res := s.DB.WithContext(ctx).Exec(`DELETE FROM role_permissions WHERE role_name = ? AND permission_code = ?`, role, permission)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return NewAppError(ErrNotFound, "mapping tidak ditemukan")
	}
	s.invalidate(role)
	return nil
}

func (s *RBACService) invalidate(role string) {
	if s.PermissionService == nil {
		return
	}
	s.PermissionService.RefreshRoleCacheAsync(role)
}

func (s *RBACService) invalidateAll() {
	if s.PermissionService == nil {
		return
	}
	roles, err := s.ListRoles(context.Background())
	if err != nil {
		return
	}
	for _, r := range roles {
		s.invalidate(r)
	}
}
