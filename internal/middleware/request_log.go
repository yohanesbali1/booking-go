package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"runtime/debug"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel/trace"

	"github.com/gin-gonic/gin"
)

type loggerContextKey struct{}

// LoggerFromContext returns the request-scoped logger, or slog.Default().
func LoggerFromContext(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(loggerContextKey{}).(*slog.Logger); ok && l != nil {
		return l
	}
	return slog.Default()
}

// WithLogger attaches a logger to the context.
func WithLogger(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerContextKey{}, l)
}

// RequestLogger logs every HTTP request as one structured JSON event and
// optionally creates an OpenTelemetry span via otelgin. Sensitive headers,
// request bodies, and JWTs are never logged.
func RequestLogger(logger *slog.Logger, serviceName string, otelEnabled bool) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	otelHandler := otelgin.Middleware(serviceName)

	return func(c *gin.Context) {
		start := time.Now()
		reqID := c.GetHeader("X-Request-ID")
		if reqID == "" {
			reqID = newRequestID()
		}
		c.Header("X-Request-ID", reqID)

		reqLogger := logger.With("request_id", reqID, "method", c.Request.Method, "path", c.Request.URL.Path)
		ctx := WithLogger(c.Request.Context(), reqLogger)
		c.Request = c.Request.WithContext(ctx)

		if otelEnabled {
			otelHandler(c)
		} else {
			c.Next()
		}

		sc := trace.SpanContextFromContext(c.Request.Context())
		status := c.Writer.Status()
		attrs := []any{
			"request_id", reqID,
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"route", c.FullPath(),
			"status", status,
			"latency_ms", time.Since(start).Milliseconds(),
			"ip", c.ClientIP(),
			"user_agent", c.Request.UserAgent(),
			"request_size", c.Request.ContentLength,
			"response_size", c.Writer.Size(),
		}
		if v, ok := c.Get(ContextUserIDKey); ok {
			attrs = append(attrs, "user_id", v)
		}
		if v, ok := c.Get(ContextRoleKey); ok {
			attrs = append(attrs, "role", v)
		}
		if sc.IsValid() {
			attrs = append(attrs, "trace_id", sc.TraceID().String(), "span_id", sc.SpanID().String())
		}
		if len(c.Errors) > 0 {
			attrs = append(attrs, "errors", c.Errors.String())
		}

		level := slog.LevelInfo
		msg := "http request"
		if status >= 500 {
			level = slog.LevelError
			msg = "http request error"
		} else if status >= 400 {
			level = slog.LevelWarn
		}
		reqLogger.LogAttrs(c.Request.Context(), level, msg, toAttrs(attrs)...)
	}
}

// RecoveryWithLogger recovers panics and logs them with request context.
func RecoveryWithLogger(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		sc := trace.SpanContextFromContext(c.Request.Context())
		attrs := []slog.Attr{
			slog.String("method", c.Request.Method),
			slog.String("path", c.Request.URL.Path),
			slog.Any("panic", recovered),
			slog.String("stack", string(debug.Stack())),
		}
		if sc.IsValid() {
			attrs = append(attrs, slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
		}
		logger.LogAttrs(c.Request.Context(), slog.LevelError, "panic recovered", attrs...)
		c.AbortWithStatus(500)
	})
}

func newRequestID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return time.Now().Format("20060102150405.000000000")
	}
	return hex.EncodeToString(b)
}

func toAttrs(kv []any) []slog.Attr {
	out := make([]slog.Attr, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		key, _ := kv[i].(string)
		out = append(out, slog.Any(key, kv[i+1]))
	}
	return out
}
