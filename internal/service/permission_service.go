package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type PermissionService struct {
	DB       *gorm.DB
	RDB      *redis.Client
	CacheTTL time.Duration
}

func NewPermissionService(db *gorm.DB, rdb *redis.Client, cacheTTL time.Duration) *PermissionService {
	if cacheTTL <= 0 {
		cacheTTL = 5 * time.Minute
	}
	return &PermissionService{DB: db, RDB: rdb, CacheTTL: cacheTTL}
}

func rbacCacheKey(role string) string { return "rbac:perm:" + role }

func (s *PermissionService) Can(ctx context.Context, role, permission string) (bool, error) {
	if role == "" || permission == "" {
		return false, nil
	}
	key := rbacCacheKey(role)
	if perms, ok, err := s.getCached(ctx, key); err == nil && ok {
		return perms[permission], nil
	}

	perms, err := s.loadRolePermissions(ctx, role)
	if err != nil {
		return false, err
	}
	// best-effort cache fill; DB remains source of truth
	_ = s.setCached(ctx, key, perms)
	return perms[permission], nil
}

func (s *PermissionService) loadRolePermissions(ctx context.Context, role string) (map[string]bool, error) {
	var codes []string
	err := s.DB.WithContext(ctx).Table("role_permissions").
		Where("role_name = ?", role).
		Pluck("permission_code", &codes).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(codes))
	for _, c := range codes {
		out[c] = true
	}
	return out, nil
}

func (s *PermissionService) getCached(ctx context.Context, key string) (map[string]bool, bool, error) {
	if s.RDB == nil {
		return nil, false, nil
	}
	b, err := s.RDB.Get(ctx, key).Bytes()
	if err != nil {
		if err == redis.Nil {
			return nil, false, nil
		}
		return nil, false, err
	}
	var codes []string
	if err := json.Unmarshal(b, &codes); err != nil {
		return nil, false, err
	}
	out := make(map[string]bool, len(codes))
	for _, c := range codes {
		out[c] = true
	}
	return out, true, nil
}

func (s *PermissionService) setCached(ctx context.Context, key string, perms map[string]bool) error {
	if s.RDB == nil {
		return nil
	}
	codes := make([]string, 0, len(perms))
	for c, ok := range perms {
		if ok {
			codes = append(codes, c)
		}
	}
	b, err := json.Marshal(codes)
	if err != nil {
		return err
	}
	return s.RDB.Set(ctx, key, b, s.CacheTTL).Err()
}

func (s *PermissionService) InvalidateRoleCache(ctx context.Context, role string) error {
	if s.RDB == nil || role == "" {
		return nil
	}
	return s.RDB.Del(ctx, rbacCacheKey(role)).Err()
}

// RefreshRoleCacheAsync reloads role permissions from DB and warms Redis cache in background.
func (s *PermissionService) RefreshRoleCacheAsync(role string) {
	if s.RDB == nil || role == "" {
		return
	}
	go func(r string) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(context.Background()), 5*time.Second)
		defer cancel()
		perms, err := s.loadRolePermissions(ctx, r)
		if err != nil {
			slog.ErrorContext(ctx, "rbac cache refresh load failed", "role", r, "error", err)
			return
		}
		if err := s.setCached(ctx, rbacCacheKey(r), perms); err != nil {
			slog.ErrorContext(ctx, "rbac cache refresh set failed", "role", r, "error", err)
		}
	}(role)
}
