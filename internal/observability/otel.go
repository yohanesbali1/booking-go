package observability

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	otellog "go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

type OTelConfig struct {
	Enabled     bool
	ServiceName string
	Env         string
	Endpoint    string
	Insecure    bool
}

// InitOTel configures OTLP gRPC trace + log exporters, the global TracerProvider,
// LoggerProvider, and W3C propagators. It returns the LoggerProvider so slog can
// bridge into OTel logs, plus a shutdown function for graceful flushing.
// The exporters connect lazily, so an unavailable collector never blocks startup.
func InitOTel(ctx context.Context, cfg OTelConfig) (otellog.LoggerProvider, func(context.Context) error, error) {
	if !cfg.Enabled {
		return nil, func(context.Context) error { return nil }, nil
	}
	if cfg.ServiceName == "" {
		cfg.ServiceName = "antrian-api"
	}
	if cfg.Env == "" {
		cfg.Env = "local"
	}
	endpoint := normalizeOTLPEndpoint(cfg.Endpoint, cfg.Insecure)

	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(cfg.ServiceName),
			semconv.DeploymentEnvironment(cfg.Env),
		),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("otel resource: %w", err)
	}

	traceOpts := []otlptracegrpc.Option{otlptracegrpc.WithEndpointURL(endpoint)}
	logOpts := []otlploggrpc.Option{otlploggrpc.WithEndpointURL(endpoint)}
	if cfg.Insecure {
		traceOpts = append(traceOpts, otlptracegrpc.WithInsecure())
		logOpts = append(logOpts, otlploggrpc.WithInsecure())
	}

	traceExporter, err := otlptracegrpc.New(ctx, traceOpts...)
	if err != nil {
		return nil, nil, fmt.Errorf("otel trace exporter: %w", err)
	}
	logExporter, err := otlploggrpc.New(ctx, logOpts...)
	if err != nil {
		_ = traceExporter.Shutdown(ctx)
		return nil, nil, fmt.Errorf("otel log exporter: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExporter),
		sdktrace.WithResource(res),
	)
	lp := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logExporter)),
		sdklog.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	otel.SetLoggerProvider(lp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))

	shutdown := func(shutdownCtx context.Context) error {
		c, cancel := context.WithTimeout(shutdownCtx, 5*time.Second)
		defer cancel()
		var firstErr error
		if err := lp.Shutdown(c); err != nil {
			firstErr = err
		}
		if err := tp.Shutdown(c); err != nil && firstErr == nil {
			firstErr = err
		}
		return firstErr
	}
	return lp, shutdown, nil
}

func normalizeOTLPEndpoint(endpoint string, insecure bool) string {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		if insecure {
			return "http://localhost:4317"
		}
		return "https://localhost:4317"
	}
	if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
		return endpoint
	}
	scheme := "https://"
	if insecure {
		scheme = "http://"
	}
	if _, err := url.Parse(scheme + endpoint); err == nil {
		return scheme + endpoint
	}
	return endpoint
}
