package observability

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDailyFileWriterCreatesNewFilePerDay(t *testing.T) {
	dir := t.TempDir()
	loc := time.FixedZone("WIB", 7*60*60)
	w, err := NewDailyFileWriter(dir, "antrian", loc)
	if err != nil {
		t.Fatalf("new writer: %v", err)
	}
	day1 := time.Date(2026, 12, 27, 10, 0, 0, 0, loc)
	day2 := time.Date(2026, 12, 28, 0, 5, 0, 0, loc)
	current := day1
	w.nowFunc = func() time.Time { return current }

	if _, err := w.Write([]byte("line-day-1\n")); err != nil {
		t.Fatalf("write day 1: %v", err)
	}
	current = day2
	if _, err := w.Write([]byte("line-day-2\n")); err != nil {
		t.Fatalf("write day 2: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	b1, err := os.ReadFile(filepath.Join(dir, "antrian-2026-12-27.log"))
	if err != nil {
		t.Fatalf("read day 1 file: %v", err)
	}
	b2, err := os.ReadFile(filepath.Join(dir, "antrian-2026-12-28.log"))
	if err != nil {
		t.Fatalf("read day 2 file: %v", err)
	}
	if strings.TrimSpace(string(b1)) != "line-day-1" || strings.TrimSpace(string(b2)) != "line-day-2" {
		t.Fatalf("unexpected contents: day1=%q day2=%q", b1, b2)
	}
}

func TestNewLoggerWritesJSONWithTraceContext(t *testing.T) {
	dir := t.TempDir()
	logger, closer, err := NewLogger(LoggerConfig{
		Enabled: true,
		Dir:     dir,
		Prefix:  "test",
		Service: "antrian-api",
		Env:     "test",
	})
	if err != nil {
		t.Fatalf("new logger: %v", err)
	}
	defer closer.Close()

	logger.InfoContext(t.Context(), "test event", "user_id", int64(42))
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 log file, got %v err=%v", entries, err)
	}
	b, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	line := string(b)
	for _, want := range []string{"test event", `"service":"antrian-api"`, `"user_id":42`} {
		if !strings.Contains(line, want) {
			t.Fatalf("log missing %q: %s", want, line)
		}
	}
}
