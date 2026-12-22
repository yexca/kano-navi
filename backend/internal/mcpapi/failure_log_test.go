package mcpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/yexca/kano-navi/backend/internal/testutil"
)

func TestAFailedToolLogsItsCauseAndAnswersAFixedText(t *testing.T) {
	log := testutil.CaptureLog(t)
	handler, store := newHandler(t, nil)
	if _, err := store.DB().Exec(`ALTER TABLE app_settings RENAME TO synthetic_settings`); err != nil {
		t.Fatal(err)
	}
	if text := toolErrorText(t, post(t, handler, toolCall("health_read", map[string]any{}))); text != string(failureSnapshot) {
		t.Fatalf("answer=%q", text)
	}
	if text := log.String(); !strings.Contains(text, "mcp tool failed: health_read") || !strings.Contains(text, "no such table: app_settings") {
		t.Fatal(text)
	}
}

func TestAPanickedRequestIsLoggedAndNotShown(t *testing.T) {
	log := testutil.CaptureLog(t)
	h := &handler{}
	status, body := h.serve(nil, map[string]any{"jsonrpc": "2.0", "id": "1", "method": "tools/call", "params": map[string]any{"name": "health_read", "arguments": map[string]any{}}}, false)
	if status != http.StatusInternalServerError || !strings.Contains(string(body), "MCP request failed") || strings.Contains(string(body), "nil pointer") {
		t.Fatalf("status=%d body=%s", status, body)
	}
	if text := log.String(); !strings.Contains(text, "mcp request panicked") || !strings.Contains(text, "nil pointer") {
		t.Fatal(text)
	}
}
