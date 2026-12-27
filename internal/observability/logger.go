package observability

import (
	"context"
	"io"
	"log/slog"
	"os"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	otelcontext "go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/trace"
)

type LoggerConfig struct {
	Enabled  bool
	Dir      string
	Prefix   string
	Stdout   bool
	Service  string
	Env      string
	Location *time.Location
	// OTelProvider is optional; when set, logs are also exported via OpenTelemetry.
	OTelProvider otelcontext.LoggerProvider
}

// NewLogger builds a JSON slog logger that fans out to:
//   - a daily rotating file (logs/antrian-YYYY-MM-DD.log) when Enabled
//   - stdout when Stdout is true (or when file logging is disabled)
//   - OpenTelemetry logs via otelslog when OTelProvider is set
//
// trace_id and span_id from the context are attached to every record.
func NewLogger(cfg LoggerConfig) (*slog.Logger, io.Closer, error) {
	if cfg.Dir == "" {
		cfg.Dir = "./logs"
	}
	if cfg.Prefix == "" {
		cfg.Prefix = "antrian"
	}
	if cfg.Service == "" {
		cfg.Service = "antrian-api"
	}
	if cfg.Location == nil {
		cfg.Location = time.FixedZone("WIB", 7*60*60)
	}

	var writers []io.Writer
	var closers []io.Closer
	if cfg.Enabled {
		daily, err := NewDailyFileWriter(cfg.Dir, cfg.Prefix, cfg.Location)
		if err != nil {
			return nil, nil, err
		}
		writers = append(writers, daily)
		closers = append(closers, daily)
	}
	if cfg.Stdout || !cfg.Enabled {
		writers = append(writers, os.Stdout)
	}

	base := slog.NewJSONHandler(io.MultiWriter(writers...), &slog.HandlerOptions{Level: slog.LevelInfo})
	handlers := []slog.Handler{base}
	if cfg.OTelProvider != nil {
		handlers = append(handlers, otelslog.NewHandler(cfg.Service, otelslog.WithLoggerProvider(cfg.OTelProvider)))
	}
	logger := slog.New(newTraceContextHandler(newMultiHandler(handlers...))).
		With("service", cfg.Service, "env", cfg.Env)

	return logger, multiCloser(closers), nil
}

type multiHandler []slog.Handler

func newMultiHandler(handlers ...slog.Handler) slog.Handler { return multiHandler(handlers) }

func (m multiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, h := range m {
		if h.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (m multiHandler) Handle(ctx context.Context, r slog.Record) error {
	var firstErr error
	for _, h := range m {
		if h.Enabled(ctx, r.Level) {
			if err := h.Handle(ctx, r.Clone()); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func (m multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := make(multiHandler, len(m))
	for i, h := range m {
		out[i] = h.WithAttrs(attrs)
	}
	return out
}

func (m multiHandler) WithGroup(name string) slog.Handler {
	out := make(multiHandler, len(m))
	for i, h := range m {
		out[i] = h.WithGroup(name)
	}
	return out
}

type traceContextHandler struct{ next slog.Handler }

func newTraceContextHandler(next slog.Handler) slog.Handler {
	return traceContextHandler{next: next}
}

func (h traceContextHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h traceContextHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
	}
	return h.next.Handle(ctx, r)
}

func (h traceContextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return traceContextHandler{next: h.next.WithAttrs(attrs)}
}

func (h traceContextHandler) WithGroup(name string) slog.Handler {
	return traceContextHandler{next: h.next.WithGroup(name)}
}

type multiCloser []io.Closer

func (m multiCloser) Close() error {
	var first error
	for _, c := range m {
		if err := c.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}
