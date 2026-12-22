package adminapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// The overview is polled while a run writes, so it answers from the last
// committed state while a transaction holds the only writer connection, and
// shows the write once it commits.
func TestOverviewReadsWhileTheWriterIsHeld(t *testing.T) {
	store, handler, _ := openOverview(t, 500)
	if _, err := store.DB().Exec(`INSERT INTO workflow_runs(id,workflow_id,status,trigger_source,execution_source,created_at,started_at) VALUES('run-active','synthetic','running','operator','operator','2026-10-11T02:59:00.000Z','2026-10-11T02:59:00.000Z')`); err != nil {
		t.Fatal(err)
	}
	read := func() string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/admin/overview", nil))
			done <- w
		}()
		// The bound is for a blocked read, not a timing.
		select {
		case w := <-done:
			if w.Code != http.StatusOK {
				t.Fatalf("overview=%d %s", w.Code, w.Body)
			}
			return w.Body.String()
		case <-time.After(30 * time.Second):
			t.Fatal("the overview waits for the writer connection")
			return ""
		}
	}
	before := read()
	tx, err := store.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`INSERT INTO app_settings(key,value,updated_at) VALUES('visitor_region_enabled','1','2026-10-11T00:00:00.000Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(`UPDATE posts SET deleted_at='2026-10-11T00:00:00.000Z'`); err != nil {
		t.Fatal(err)
	}
	if held := read(); held != before {
		t.Fatalf("overview under a held writer differs:\n%s\n%s", held, before)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if after := read(); after == before {
		t.Fatal("the overview does not show the committed write")
	}
}
