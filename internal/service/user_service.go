package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"antrian-api/internal/model"

	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type UserService struct {
	DB *gorm.DB
}

func NewUserService(db *gorm.DB) *UserService {
	return &UserService{DB: db}
}

func normalizeRole(role string) string {
	return strings.ToLower(strings.TrimSpace(role))
}

func (s *UserService) SetUserRole(ctx context.Context, userID int64, role string) (model.User, error) {
	role = normalizeRole(role)
	if userID <= 0 || role == "" {
		return model.User{}, NewAppError(ErrInvalidInput, "data role tidak valid")
	}

	// ensure role exists for a clean 400 (FK would also protect this)
	var roleCount int64
	if err := s.DB.WithContext(ctx).Table("roles").Where("name = ?", role).Count(&roleCount).Error; err != nil {
		return model.User{}, err
	}
	if roleCount == 0 {
		return model.User{}, NewAppError(ErrInvalidInput, "role tidak ditemukan")
	}

	var user model.User
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.User{}).Where("id = ? AND deleted_at IS NULL", userID).Update("role", role)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return NewAppError(ErrNotFound, "user tidak ditemukan")
		}
		return tx.First(&user, userID).Error
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return model.User{}, NewAppError(ErrInvalidInput, "role tidak ditemukan")
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.User{}, NewAppError(ErrNotFound, "user tidak ditemukan")
		}
		return model.User{}, err
	}
	slog.InfoContext(ctx, "user role updated", "user_id", user.ID, "email", user.Email, "role", user.Role)
	return user, nil
}

func (s *UserService) List(ctx context.Context) ([]model.User, error) {
	var users []model.User
	if err := s.DB.WithContext(ctx).Where("deleted_at IS NULL").Order("id asc").Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

func (s *UserService) GetByID(ctx context.Context, id int64) (model.User, error) {
	var user model.User
	if err := s.DB.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", id).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.User{}, NewAppError(ErrNotFound, "user tidak ditemukan")
		}
		return model.User{}, err
	}
	return user, nil
}

func (s *UserService) Create(ctx context.Context, name, email, password, role string) (model.User, error) {
	email = normalizeEmail(email)
	role = normalizeRole(role)
	name = strings.TrimSpace(name)
	if !strings.Contains(email, "@") || !validatePassword(password) || role == "" {
		return model.User{}, NewAppError(ErrInvalidInput, "data user tidak valid")
	}
	var roleCount int64
	if err := s.DB.WithContext(ctx).Table("roles").Where("name = ?", role).Count(&roleCount).Error; err != nil {
		return model.User{}, err
	}
	if roleCount == 0 {
		return model.User{}, NewAppError(ErrInvalidInput, "role tidak ditemukan")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return model.User{}, err
	}
	user := model.User{Name: name, Email: email, PasswordHash: string(hash), Role: role}
	if err := s.DB.WithContext(ctx).Create(&user).Error; err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			slog.WarnContext(ctx, "user create rejected: email exists", "email", email)
			return model.User{}, NewAppError(ErrEmailExists, "email sudah terdaftar")
		}
		slog.ErrorContext(ctx, "user create failed", "email", email, "error", err)
		return model.User{}, err
	}
	slog.InfoContext(ctx, "user created", "user_id", user.ID, "email", email, "role", role)
	return user, nil
}

func (s *UserService) Update(ctx context.Context, id int64, name, email, password, role string, allowRole bool) (model.User, error) {
	email = normalizeEmail(email)
	name = strings.TrimSpace(name)
	if id <= 0 || !strings.Contains(email, "@") {
		return model.User{}, NewAppError(ErrInvalidInput, "data user tidak valid")
	}
	updates := map[string]any{"name": name, "email": email, "updated_at": time.Now()}
	if password != "" {
		if !validatePassword(password) {
			return model.User{}, NewAppError(ErrInvalidInput, "password tidak valid (8-72 karakter)")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return model.User{}, err
		}
		updates["password_hash"] = string(hash)
	}
	if allowRole {
		role = normalizeRole(role)
		if role == "" {
			return model.User{}, NewAppError(ErrInvalidInput, "role wajib diisi")
		}
		var roleCount int64
		if err := s.DB.WithContext(ctx).Table("roles").Where("name = ?", role).Count(&roleCount).Error; err != nil {
			return model.User{}, err
		}
		if roleCount == 0 {
			return model.User{}, NewAppError(ErrInvalidInput, "role tidak ditemukan")
		}
		updates["role"] = role
	}

	res := s.DB.WithContext(ctx).Model(&model.User{}).Where("id = ? AND deleted_at IS NULL", id).Updates(updates)
	if res.Error != nil {
		var pgErr *pgconn.PgError
		if errors.As(res.Error, &pgErr) && pgErr.Code == "23505" {
			return model.User{}, NewAppError(ErrEmailExists, "email sudah terdaftar")
		}
		return model.User{}, res.Error
	}
	if res.RowsAffected == 0 {
		return model.User{}, NewAppError(ErrNotFound, "user tidak ditemukan")
	}
	slog.InfoContext(ctx, "user updated", "user_id", id, "email", email, "role_changed", allowRole)
	return s.GetByID(ctx, id)
}

func (s *UserService) SoftDelete(ctx context.Context, id int64) error {
	res := s.DB.WithContext(ctx).Model(&model.User{}).Where("id = ? AND deleted_at IS NULL", id).Updates(map[string]any{"deleted_at": time.Now(), "updated_at": time.Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return NewAppError(ErrNotFound, "user tidak ditemukan")
	}
	slog.InfoContext(ctx, "user soft deleted", "user_id", id)
	return nil
}
