package observability

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// DailyFileWriter writes to a new log file each calendar day (prefix-YYYY-MM-DD.log).
// On the first write after midnight it closes the previous file and opens a new one.
type DailyFileWriter struct {
	dir    string
	prefix string
	loc    *time.Location

	mu      sync.Mutex
	curDay  string
	file    *os.File
	nowFunc func() time.Time
}

func NewDailyFileWriter(dir, prefix string, loc *time.Location) (*DailyFileWriter, error) {
	if loc == nil {
		loc = time.Local
	}
	w := &DailyFileWriter{dir: dir, prefix: prefix, loc: loc, nowFunc: time.Now}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := w.rotateIfNeeded(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *DailyFileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.rotateIfNeeded(); err != nil {
		return 0, err
	}
	return w.file.Write(p)
}

func (w *DailyFileWriter) rotateIfNeeded() error {
	day := w.nowFunc().In(w.loc).Format("2006-01-02")
	if w.file != nil && day == w.curDay {
		return nil
	}
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	name := fmt.Sprintf("%s-%s.log", w.prefix, day)
	path := filepath.Join(w.dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	w.file = f
	w.curDay = day
	return nil
}

func (w *DailyFileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}
