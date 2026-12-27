package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"antrian-api/internal/model"
	"antrian-api/internal/util"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type AuthService struct {
	DB     *gorm.DB
	Secret []byte
}

func NewAuthService(db *gorm.DB, secret []byte) *AuthService {
	return &AuthService{DB: db, Secret: secret}
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validatePassword(password string) bool {
	return len(password) >= 8 && len([]byte(password)) <= 72
}

func (s *AuthService) Register(ctx context.Context, email, password string) (string, error) {
	email = normalizeEmail(email)
	if !strings.Contains(email, "@") || !validatePassword(password) {
		return "", NewAppError(ErrInvalidInput, "email atau password tidak valid (8-72 karakter)")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	// allow register only when no active user with same email exists
	var count int64
	if err := s.DB.WithContext(ctx).Model(&model.User{}).Where("email = ? AND deleted_at IS NULL", email).Count(&count).Error; err != nil {
		return "", err
	}
	if count > 0 {
		return "", NewAppError(ErrEmailExists, "email sudah terdaftar")
	}
	user := model.User{Email: email, PasswordHash: string(hash), Role: "customer"}
	if err := s.DB.WithContext(ctx).Create(&user).Error; err != nil {
		slog.ErrorContext(ctx, "auth register failed", "email", email, "error", err)
		return "", err
	}
	slog.InfoContext(ctx, "auth register success", "user_id", user.ID, "email", email)
	return email, nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (string, error) {
	email = normalizeEmail(email)
	if !strings.Contains(email, "@") || !validatePassword(password) {
		slog.WarnContext(ctx, "auth login rejected: invalid input", "email", email)
		return "", NewAppError(ErrInvalidCredentials, "email atau password salah")
	}
	var user model.User
	err := s.DB.WithContext(ctx).Where("email = ? AND deleted_at IS NULL", email).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.WarnContext(ctx, "auth login rejected: user not found or deleted", "email", email)
			return "", NewAppError(ErrInvalidCredentials, "email atau password salah")
		}
		slog.ErrorContext(ctx, "auth login db error", "email", email, "error", err)
		return "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		slog.WarnContext(ctx, "auth login rejected: wrong password", "user_id", user.ID, "email", email)
		return "", NewAppError(ErrInvalidCredentials, "email atau password salah")
	}
	token, err := util.GenerateToken(s.Secret, user.ID, user.Role)
	if err != nil {
		slog.ErrorContext(ctx, "auth token generation failed", "user_id", user.ID, "error", err)
		return "", err
	}
	slog.InfoContext(ctx, "auth login success", "user_id", user.ID, "email", email, "role", user.Role)
	return token, nil
}
