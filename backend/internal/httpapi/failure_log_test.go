package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yexca/kano-navi/backend/internal/testutil"
)

func TestAnUnavailableSnapshotIsLoggedAndNotShown(t *testing.T) {
	log := testutil.CaptureLog(t)
	f := newStreamFixture(t)
	testutil.Exec(t, f.path, `ALTER TABLE app_settings RENAME TO synthetic_settings`)
	response := request(t, f.handler, http.MethodGet, "/api/dashboard/revision")
	if response.Code != http.StatusServiceUnavailable || response.Body.String() != `{"error":"database_unavailable"}` {
		t.Fatalf("status=%d body=%s", response.Code, response.Body)
	}
	if text := log.String(); !strings.Contains(text, "request failed: database_unavailable") || !strings.Contains(text, "no such table: app_settings") {
		t.Fatal(text)
	}
}

func TestTheRevisionWatcherSurvivesAPanickedRead(t *testing.T) {
	log := testutil.CaptureLog(t)
	reads := 0
	hub := newRevisionHub(func(context.Context) (int64, error) {
		reads++
		if reads == 1 {
			panic("synthetic read")
		}
		return 8, nil
	})
	hub.interval = time.Millisecond
	updates, ok := hub.subscribe()
	if !ok {
		t.Fatal("no stream")
	}
	defer hub.unsubscribe(updates)
	select {
	case revision := <-updates:
		if revision != 8 {
			t.Fatalf("revision=%d", revision)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the watcher stopped")
	}
	if text := log.String(); !strings.Contains(text, `loop="revision stream"`) || !strings.Contains(text, "synthetic read") {
		t.Fatal(text)
	}
}
