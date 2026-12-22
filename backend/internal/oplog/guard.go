package oplog

import (
	"context"
	"fmt"
	"log/slog"
	"path"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/yexca/kano-navi/backend/internal/fault"
)

// Panic is a recovered panic. Its message is fixed, since the value may
// quote stored data; the log describes the value and where it was raised.
type Panic struct {
	value any
	// Stack lists the calls that led to the panic, innermost first.
	Stack string
}

func (p *Panic) Error() string { return "panic" }

// Cause is what was raised.
func (p *Panic) Cause() error {
	if err, ok := p.value.(error); ok {
		return err
	}
	return fmt.Errorf("%v", p.value)
}

// Recovered wraps the value recover returned. Call it in the deferred
// function itself, so the stack still holds the frames that panicked.
func Recovered(value any) *Panic { return &Panic{value: value, Stack: stack()} }

// maxFrames bounds a recorded stack.
const maxFrames = 24

// stack is the panicking calls as "function (file:line)", without arguments
// or directories, on one line.
func stack() string {
	counters := make([]uintptr, 64)
	frames := runtime.CallersFrames(counters[:runtime.Callers(3, counters)])
	var calls []string
	for {
		frame, more := frames.Next()
		if frame.Function == "runtime.gopanic" {
			// Everything above it is the recovery itself.
			calls = nil
		} else if frame.Function != "" {
			calls = append(calls, fmt.Sprintf("%s (%s:%d)", path.Base(frame.Function), path.Base(frame.File), frame.Line))
		}
		if !more {
			break
		}
	}
	if len(calls) > maxFrames {
		calls = append(calls[:maxFrames], "…")
	}
	return strings.Join(calls, " < ")
}

// Protect runs fn and returns its error, or a *Panic when it panicked. The
// caller logs it. Work that may hold database rows or a transaction takes a
// context that ends when fn returns, as Loop.Run gives it, so a panic does
// not keep the connection.
func Protect(fn func() error) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = Recovered(value)
		}
	}()
	return fn()
}

// Failure writes an error record for err: message, its cause, and the stack
// when it is a panic. A cancellation is not a failure and writes nothing.
func Failure(message string, err error, attrs ...any) {
	raised, panicked := fault.As[*Panic](err)
	if err == nil || !panicked && fault.Cancelled(err) {
		return
	}
	attrs = append(attrs, Cause(err))
	if panicked {
		attrs = append(attrs, slog.String("stack", raised.Stack))
	}
	slog.Error(message, attrs...)
}

// loopEvery is how often one loop's continuing failure is logged.
const loopEvery = 10 * time.Minute

// Loop guards the passes of one periodic background loop: a pass that
// panicked fails like one that returned an error, and the loop goes on. A
// failure is logged when it starts and then at most every ten minutes, with
// the number held back; the first pass that works afterwards is logged too.
//
// The zero value is ready for use.
type Loop struct {
	throttle Throttle
	mu       sync.Mutex
	failing  bool
	failures int
}

// Run runs one pass of the loop called name and returns its error. The context
// fn gets ends with the pass, which releases what a panicked pass still held.
func (l *Loop) Run(ctx context.Context, name string, fn func(context.Context) error) error {
	pass, cancel := context.WithCancel(ctx)
	defer cancel()
	err := Protect(func() error { return fn(pass) })
	if _, panicked := err.(*Panic); !panicked && ctx.Err() != nil {
		// The loop is stopping.
		return err
	}
	l.report(name, err)
	return err
}

func (l *Loop) report(name string, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err == nil {
		if l.failing {
			slog.Info("background loop recovered", "loop", name, "failures", l.failures)
		}
		l.failing, l.failures = false, 0
		return
	}
	l.failures++
	l.throttle.Every = loopEvery
	if suppressed, ok := l.throttle.Allow(name); ok {
		l.failing = true
		Failure("background loop failed", err, "loop", name, "suppressed", suppressed)
	}
}
