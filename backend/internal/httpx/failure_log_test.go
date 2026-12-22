package httpx_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yexca/kano-navi/backend/internal/fault"
	"github.com/yexca/kano-navi/backend/internal/httpx"
	"github.com/yexca/kano-navi/backend/internal/testutil"
)

func TestAFailedRequestLogsItsCauseAndAnswersTheCodeAlone(t *testing.T) {
	log := testutil.CaptureLog(t)
	unavailable := errors.New("synthetic store unavailable")
	for range 3 {
		w := httptest.NewRecorder()
		httpx.DatabaseUnavailable(w, fault.Wrap(unavailable, "query failed", errors.New("synthetic cause one")))
		if w.Code != 503 || strings.TrimSpace(w.Body.String()) != `{"error":"database_unavailable"}` {
			t.Fatalf("status=%d body=%s", w.Code, w.Body)
		}
	}
	w := httptest.NewRecorder()
	httpx.WriteError(w, fault.Wrap(unavailable, "", errors.New("synthetic cause two")))
	if w.Code != 500 || strings.TrimSpace(w.Body.String()) != `{"error":"internal_error"}` {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
	// A client that left is not a failure.
	httpx.DatabaseUnavailable(httptest.NewRecorder(), fault.Wrap(unavailable, "", context.Canceled))
	text := log.String()
	if strings.Count(text, "synthetic cause one") != 1 || strings.Count(text, "synthetic cause two") != 1 || strings.Count(text, "\n") != 2 {
		t.Fatal(text)
	}
}
