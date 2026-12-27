package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AppPort                   string
	DatabaseURL               string
	RedisAddr                 string
	RedisPassword             string
	JWTSecret                 string
	QueueMaxWaiting           int
	QueueCallTTLMin           int
	RBACCacheTTLSeconds       int
	BookingTokenTTLSeconds    int
	QueueMaxActive            int
	QueueLeaseSeconds         int
	QueueEstimateSeconds      int
	CartTTLMinutes            int
	WorkerIntervalSeconds     int
	CartExpiryIntervalSeconds int

	LogEnabled   bool
	LogDir       string
	LogPrefix    string
	LogToStdout  bool
	LogTimezone  string
	OTELEnabled  bool
	OTELService  string
	OTELEnv      string
	OTELEndpoint string
	OTELInsecure bool
}

func Load() (Config, error) {
	cfg := Config{
		AppPort:                   getEnv("APP_PORT", "8080"),
		DatabaseURL:               os.Getenv("DATABASE_URL"),
		RedisAddr:                 os.Getenv("REDIS_ADDR"),
		RedisPassword:             os.Getenv("REDIS_PASSWORD"),
		JWTSecret:                 os.Getenv("JWT_SECRET"),
		QueueMaxWaiting:           getEnvInt("QUEUE_MAX_WAITING", 10),
		QueueCallTTLMin:           getEnvInt("QUEUE_CALL_TTL_MINUTES", 5),
		RBACCacheTTLSeconds:       getEnvInt("RBAC_CACHE_TTL_SECONDS", 300),
		BookingTokenTTLSeconds:    getEnvInt("BOOKING_TOKEN_TTL_SECONDS", 300),
		QueueMaxActive:            getEnvInt("QUEUE_MAX_ACTIVE", 100),
		QueueLeaseSeconds:         getEnvInt("QUEUE_LEASE_SECONDS", 60),
		QueueEstimateSeconds:      getEnvInt("QUEUE_ESTIMATE_SECONDS_PER_USER", 300),
		CartTTLMinutes:            getEnvInt("CART_TTL_MINUTES", 10),
		WorkerIntervalSeconds:     getEnvInt("WORKER_INTERVAL_SECONDS", 2),
		CartExpiryIntervalSeconds: getEnvInt("CART_EXPIRY_INTERVAL_SECONDS", 5),
		LogEnabled:                getEnvBool("LOG_ENABLED", true),
		LogDir:                    getEnv("LOG_DIR", "./logs"),
		LogPrefix:                 getEnv("LOG_PREFIX", "antrian"),
		LogToStdout:               getEnvBool("LOG_TO_STDOUT", true),
		LogTimezone:               getEnv("LOG_TIMEZONE", "Asia/Jakarta"),
		OTELEnabled:               getEnvBool("OTEL_ENABLED", false),
		OTELService:               getEnv("OTEL_SERVICE_NAME", "antrian-api"),
		OTELEnv:                   getEnv("OTEL_RESOURCE_ENV", "local"),
		OTELEndpoint:              getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", "localhost:4317"),
		OTELInsecure:              getEnvBool("OTEL_EXPORTER_OTLP_INSECURE", true),
	}
	if cfg.QueueMaxWaiting <= 0 {
		cfg.QueueMaxWaiting = 10
	}
	if cfg.QueueCallTTLMin <= 0 {
		cfg.QueueCallTTLMin = 5
	}
	if cfg.RBACCacheTTLSeconds <= 0 {
		cfg.RBACCacheTTLSeconds = 300
	}
	if cfg.BookingTokenTTLSeconds <= 0 {
		cfg.BookingTokenTTLSeconds = 300
	}
	if cfg.QueueMaxActive <= 0 {
		cfg.QueueMaxActive = 100
	}
	if cfg.QueueLeaseSeconds <= 0 {
		cfg.QueueLeaseSeconds = 60
	}
	if cfg.QueueEstimateSeconds <= 0 {
		cfg.QueueEstimateSeconds = 300
	}
	if cfg.CartTTLMinutes <= 0 {
		cfg.CartTTLMinutes = 10
	}
	if cfg.WorkerIntervalSeconds <= 0 {
		cfg.WorkerIntervalSeconds = 2
	}
	if cfg.CartExpiryIntervalSeconds <= 0 {
		cfg.CartExpiryIntervalSeconds = 5
	}
	missing := make([]string, 0, 4)
	for k, v := range map[string]string{
		"DATABASE_URL":   cfg.DatabaseURL,
		"REDIS_ADDR":     cfg.RedisAddr,
		"REDIS_PASSWORD": cfg.RedisPassword,
		"JWT_SECRET":     cfg.JWTSecret,
	} {
		if v == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("env wajib diisi: %v", missing)
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func getEnvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
