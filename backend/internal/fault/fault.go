// Package fault keeps the cause of an error whose message is a fixed text.
//
// Stores and steps report failures as sentinels so that nothing they return
// can carry driver text, paths or addresses into a response, a stored run or
// an alert. Wrap keeps that contract: the wrapped error's message and its
// errors.Is and errors.As matches are the sentinel's alone. Only Describe,
// which the server log and the commands use, prints the cause, and it redacts
// what it prints. As and Cancelled look into the causes without showing them.
package fault

import (
	"context"
	"errors"
)

// caused is an error that keeps a cause its message does not show. The
// causes are deliberately not part of Unwrap: a caller that tests for
// sql.ErrNoRows or a context error keeps seeing the sentinel only.
type caused interface{ Cause() error }

type wrapped struct {
	sentinel error
	detail   string
	cause    error
}

// Wrap reports sentinel, with detail appended to its message when given,
// and keeps cause for Describe. A nil cause is allowed: the error then only
// carries the message.
func Wrap(sentinel error, detail string, cause error) error {
	if detail == "" && cause == nil {
		return sentinel
	}
	return &wrapped{sentinel: sentinel, detail: detail, cause: cause}
}

func (e *wrapped) Error() string {
	if e.detail == "" {
		return e.sentinel.Error()
	}
	return e.sentinel.Error() + ": " + e.detail
}

func (e *wrapped) Unwrap() error { return e.sentinel }
func (e *wrapped) Cause() error  { return e.cause }

// maxDepth bounds how far a chain of errors is followed.
const maxDepth = 16

// children are the errors err wraps, then the cause it keeps.
func children(err error) []error {
	var out []error
	switch e := err.(type) {
	case interface{ Unwrap() error }:
		out = append(out, e.Unwrap())
	case interface{ Unwrap() []error }:
		out = append(out, e.Unwrap()...)
	}
	if e, ok := err.(caused); ok {
		out = append(out, e.Cause())
	}
	return out
}

// find reports whether match holds for err or anything below it, causes
// included.
func find(err error, depth int, match func(error) bool) bool {
	if err == nil || depth > maxDepth {
		return false
	}
	if match(err) {
		return true
	}
	for _, child := range children(err) {
		if find(child, depth+1, match) {
			return true
		}
	}
	return false
}

// As is errors.As that also looks into the causes.
func As[T error](err error) (T, bool) {
	var target T
	ok := find(err, 0, func(e error) bool { return errors.As(e, &target) })
	return target, ok
}

// sqliteInterrupt is SQLite's result code for a statement its context ended.
const sqliteInterrupt = 9

// Cancelled reports an error that only says its context was cancelled, such
// as by a shutdown, an operator or a client that left. A passed deadline is a
// failure, not a cancellation.
func Cancelled(err error) bool {
	return find(err, 0, func(e error) bool {
		if errors.Is(e, context.Canceled) {
			return true
		}
		coded, ok := e.(interface{ Code() int })
		return ok && coded.Code()&255 == sqliteInterrupt
	})
}
