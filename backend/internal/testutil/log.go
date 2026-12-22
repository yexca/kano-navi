package testutil

import (
	"bytes"
	"log"
	"log/slog"
	"sync"
	"testing"

	"github.com/yexca/kano-navi/backend/internal/oplog"
)

// Log is a captured server log.
type Log struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *Log) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *Log) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

// CaptureLog collects the server log until the test ends, redacted as the
// service writes it. The logger is the process's, so such a test does not
// run in parallel.
func CaptureLog(t testing.TB) *Log {
	t.Helper()
	captured := &Log{}
	previous, writer, flags := slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(oplog.New(captured))
	t.Cleanup(func() {
		slog.SetDefault(previous)
		log.SetOutput(writer)
		log.SetFlags(flags)
	})
	return captured
}
