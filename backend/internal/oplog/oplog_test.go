package oplog_test

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/yexca/kano-navi/backend/internal/fault"
	"github.com/yexca/kano-navi/backend/internal/oplog"
	"github.com/yexca/kano-navi/backend/internal/testutil"
)

const hidden = "synthetic-hidden"

func TestEveryRecordIsRedacted(t *testing.T) {
	log := testutil.CaptureLog(t)
	failed := &url.Error{Op: "Get", URL: "https://api.example.test/items?key=" + hidden, Err: errors.New("refused")}
	slog.Error("raw values", "error", failed, "text", "Authorization: Bearer "+hidden)
	oplog.Failure("with a cause", fault.Wrap(errors.New("unavailable"), "", failed), "run", "run-1")
	text := log.String()
	if strings.Contains(text, hidden) || !strings.Contains(text, "run=run-1") || !strings.Contains(text, `cause="unavailable: Get https://api.example.test: refused"`) {
		t.Fatal(text)
	}
}

func TestFailureSkipsCancellationsButNotPanics(t *testing.T) {
	log := testutil.CaptureLog(t)
	oplog.Failure("stopped", nil)
	oplog.Failure("stopped", fault.Wrap(errors.New("unavailable"), "", context.Canceled))
	if text := log.String(); text != "" {
		t.Fatal(text)
	}
	oplog.Failure("stopped", oplog.Protect(func() error { panic(context.Canceled) }))
	if !strings.Contains(log.String(), "stack=") {
		t.Fatalf("log=%q", log.String())
	}
}

func raise(index int) error { return []error{nil}[index] }

func TestProtectTurnsAPanicIntoAnErrorWithItsStack(t *testing.T) {
	log := testutil.CaptureLog(t)
	err := oplog.Protect(func() error { return raise(3) })
	raised, ok := fault.As[*oplog.Panic](err)
	if !ok || err.Error() != "panic" {
		t.Fatalf("err=%v", err)
	}
	// The stack starts where the panic was raised and names no directory.
	if !strings.Contains(raised.Stack, "oplog_test.raise (oplog_test.go:") || strings.ContainsAny(raised.Stack, "\n\\") {
		t.Fatalf("stack=%q", raised.Stack)
	}
	oplog.Failure("work panicked", err)
	if text := log.String(); !strings.Contains(text, "index out of range [3]") || strings.Count(text, "\n") != 1 {
		t.Fatal(text)
	}
	want := errors.New("ordinary")
	if got := oplog.Protect(func() error { return want }); got != want {
		t.Fatalf("got=%v", got)
	}
}

func TestLoopLogsAContinuingFailureOnceAndItsEnd(t *testing.T) {
	log := testutil.CaptureLog(t)
	var loop oplog.Loop
	ctx := context.Background()
	var pass context.Context
	for range 3 {
		if err := loop.Run(ctx, "synthetic", func(ctx context.Context) error { pass = ctx; panic("synthetic") }); err == nil {
			t.Fatal("a panicked pass reported success")
		}
		// What the pass held is released with its context.
		if pass.Err() == nil {
			t.Fatal("the pass's context outlived it")
		}
	}
	if text := log.String(); strings.Count(text, "background loop failed") != 1 || !strings.Contains(text, "loop=synthetic") {
		t.Fatal(text)
	}
	for range 2 {
		if err := loop.Run(ctx, "synthetic", func(context.Context) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if text := log.String(); strings.Count(text, "background loop recovered") != 1 || !strings.Contains(text, "failures=3") {
		t.Fatal(text)
	}
}

func TestLoopStoppingIsNotAFailure(t *testing.T) {
	log := testutil.CaptureLog(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var loop oplog.Loop
	_ = loop.Run(ctx, "synthetic", func(ctx context.Context) error { return errors.New("cut short") })
	if text := log.String(); text != "" {
		t.Fatal(text)
	}
}

func TestThrottleCountsWhatItHoldsBack(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	throttle := oplog.Throttle{Every: time.Minute, Now: func() time.Time { return now }}
	allow := func(key string, wantHeld int, want bool) {
		t.Helper()
		if held, ok := throttle.Allow(key); ok != want || held != wantHeld {
			t.Fatalf("%s: held=%d ok=%v", key, held, ok)
		}
	}
	allow("a", 0, true)
	allow("a", 0, false)
	allow("a", 0, false)
	allow("b", 0, true)
	now = now.Add(time.Minute)
	allow("a", 2, true)
}
