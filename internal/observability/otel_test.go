package observability

import (
	"context"
	"testing"
	"time"
)

func TestInitOTelFailOpenWithUnreachableCollector(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	lp, shutdown, err := InitOTel(ctx, OTelConfig{
		Enabled:     true,
		ServiceName: "antrian-api-test",
		Env:         "test",
		Endpoint:    "localhost:43999",
		Insecure:    true,
	})
	if err != nil {
		t.Fatalf("init should not fail when collector is down: %v", err)
	}
	if lp == nil {
		t.Fatal("expected logger provider")
	}
	if err := shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestNormalizeOTLPEndpoint(t *testing.T) {
	cases := []struct {
		in, want string
		insecure bool
	}{
		{"", "http://localhost:4317", true},
		{"", "https://localhost:4317", false},
		{"otel-collector:4317", "http://otel-collector:4317", true},
		{"https://otlp.example.com:4317", "https://otlp.example.com:4317", true},
	}
	for _, tc := range cases {
		if got := normalizeOTLPEndpoint(tc.in, tc.insecure); got != tc.want {
			t.Fatalf("normalizeOTLPEndpoint(%q,%v)=%q want %q", tc.in, tc.insecure, got, tc.want)
		}
	}
}
