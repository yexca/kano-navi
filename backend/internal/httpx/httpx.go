// Package httpx holds the small response helpers shared by admin feature
// modules so each one reports errors with the same stable wire shape.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/yexca/kano-navi/backend/internal/fault"
	"github.com/yexca/kano-navi/backend/internal/jsonbody"
	"github.com/yexca/kano-navi/backend/internal/oplog"
)

// AdminPrefix is the mount point of the operator API.
const AdminPrefix = "/api/admin"

// Route is one operator endpoint. Path is relative to AdminPrefix and may use
// http.ServeMux wildcards such as {id}; handlers read them with PathValue.
type Route struct {
	Method  string
	Path    string
	Handler http.HandlerFunc
}

// AdminModule contributes a group of /api/admin routes. The router has
// already authenticated the session and applied the origin guard.
type AdminModule interface {
	AdminRoutes() []Route
}

// NewAdminMux registers routes under AdminPrefix. Unknown paths and methods
// answer with the JSON error shape instead of the plain-text mux defaults.
func NewAdminMux(groups ...[]Route) http.Handler {
	mux := http.NewServeMux()
	for _, routes := range groups {
		for _, route := range routes {
			mux.HandleFunc(route.Method+" "+AdminPrefix+route.Path, route.Handler)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler, pattern := mux.Handler(r)
		if pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		// The fallback reports 404 or 405 (with Allow); keep its status and
		// Allow header but answer in JSON.
		probe := &statusProbe{header: http.Header{}}
		handler.ServeHTTP(probe, r)
		if probe.status == http.StatusMethodNotAllowed {
			MethodNotAllowed(w, probe.header.Get("Allow"))
			return
		}
		WriteCode(w, http.StatusNotFound, "not_found")
	})
}

type statusProbe struct {
	header http.Header
	status int
}

func (p *statusProbe) Header() http.Header         { return p.header }
func (p *statusProbe) Write(b []byte) (int, error) { return len(b), nil }
func (p *statusProbe) WriteHeader(status int)      { p.status = status }

// ReadOnly reports a write against a database opened without write access.
func ReadOnly(w http.ResponseWriter) {
	WriteCode(w, http.StatusServiceUnavailable, "read_only")
}

// InputError is an operator-facing validation failure. Its message is safe to
// return: it never contains stored secrets, SQL, paths or provider payloads.
type InputError struct{ Message string }

func (e *InputError) Error() string { return e.Message }

func Invalid(format string, args ...any) *InputError {
	return &InputError{Message: fmt.Sprintf(format, args...)}
}

func WriteJSON(w http.ResponseWriter, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		status = http.StatusInternalServerError
		body = []byte(`{"error":"internal_error"}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func WriteCode(w http.ResponseWriter, status int, code string) {
	WriteJSON(w, status, map[string]string{"error": code})
}

func MethodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	WriteCode(w, http.StatusMethodNotAllowed, "method_not_allowed")
}

// repeated holds back a failure that every request of a poll meets again.
var repeated oplog.Throttle

// LogFailure records why a request failed, at most once a minute for the
// same cause. The response carries only a code, so this is where its cause
// is kept; a client that left is not a failure.
func LogFailure(message string, err error) {
	if err == nil {
		return
	}
	if suppressed, ok := repeated.Allow(message + "\x00" + fault.Describe(err)); ok {
		oplog.Failure(message, err, "suppressed", suppressed)
	}
}

// Unavailable answers 503 with code and logs err, which the response does
// not show.
func Unavailable(w http.ResponseWriter, code string, err error) {
	LogFailure("request failed: "+code, err)
	WriteCode(w, http.StatusServiceUnavailable, code)
}

// DatabaseUnavailable answers a failed read or write of the database.
func DatabaseUnavailable(w http.ResponseWriter, err error) {
	Unavailable(w, "database_unavailable", err)
}

// InternalError answers 500 internal_error and logs err.
func InternalError(w http.ResponseWriter, err error) {
	LogFailure("request failed: internal_error", err)
	WriteCode(w, http.StatusInternalServerError, "internal_error")
}

// WriteError maps a handler error to the admin wire contract: validation
// failures keep their message, everything else is a fixed code whose cause
// is logged.
func WriteError(w http.ResponseWriter, err error) {
	var input *InputError
	switch {
	case errors.As(err, &input):
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_input", "message": input.Message})
	case errors.Is(err, jsonbody.ErrLarge):
		WriteCode(w, http.StatusRequestEntityTooLarge, "request_too_large")
	case errors.Is(err, jsonbody.ErrInvalid):
		WriteCode(w, http.StatusBadRequest, "invalid_json")
	default:
		InternalError(w, err)
	}
}

// Body reads a bounded JSON object. An absent body is an empty object, which
// matches express.json leaving request.body as {}.
func Body(w http.ResponseWriter, r *http.Request) (map[string]json.RawMessage, error) {
	if r.Body == nil || r.Body == http.NoBody || r.ContentLength == 0 {
		return map[string]json.RawMessage{}, nil
	}
	return jsonbody.Object(w, r)
}
