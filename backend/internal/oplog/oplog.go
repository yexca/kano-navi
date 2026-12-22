// Package oplog is the server log of failures: structured records on
// standard error, beside the request log on standard output. Its records
// describe errors through fault.Describe, so they name causes without
// credentials, address paths or queries, or directories.
package oplog

import (
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/yexca/kano-navi/backend/internal/fault"
)

// Setup makes the server log the process's default logger. net/http reports
// a handler's panic through the standard logger, which joins it as warnings.
func Setup() {
	slog.SetLogLoggerLevel(slog.LevelWarn)
	slog.SetDefault(New(os.Stderr))
}

// New is a logger that writes one text record per line to w. Every value
// passes through the redaction, whatever the caller did with it.
func New(w io.Writer) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
		switch attr.Value.Kind() {
		case slog.KindString:
			attr.Value = slog.StringValue(fault.Redact(attr.Value.String()))
		case slog.KindAny:
			if err, ok := attr.Value.Any().(error); ok {
				attr.Value = slog.StringValue(fault.Describe(err))
			}
		}
		return attr
	}}))
}

// Cause is the attribute that names why a record was written.
func Cause(err error) slog.Attr { return slog.String("cause", fault.Describe(err)) }

// Throttle lets one record per key through in each period, so a failure that
// repeats with every request or tick stays visible without filling the log.
type Throttle struct {
	// Every is the period; a minute when unset.
	Every time.Duration
	// Now is the clock; time.Now when nil.
	Now  func() time.Time
	mu   sync.Mutex
	seen map[string]*throttled
}

type throttled struct {
	at         time.Time
	suppressed int
}

// maxThrottled bounds the keys one Throttle remembers.
const maxThrottled = 256

// Allow reports whether a record for key may be written, and how many were
// held back since the last one.
func (t *Throttle) Allow(key string) (suppressed int, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	every, now := t.Every, time.Now()
	if every <= 0 {
		every = time.Minute
	}
	if t.Now != nil {
		now = t.Now()
	}
	if entry := t.seen[key]; entry != nil && now.Sub(entry.at) < every {
		entry.suppressed++
		return 0, false
	} else if entry != nil {
		suppressed = entry.suppressed
	}
	if t.seen == nil || len(t.seen) >= maxThrottled {
		t.seen = map[string]*throttled{}
	}
	t.seen[key] = &throttled{at: now}
	return suppressed, true
}
