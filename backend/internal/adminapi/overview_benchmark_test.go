package adminapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/yexca/kano-navi/backend/internal/adminauth"
	"github.com/yexca/kano-navi/backend/internal/jobs"
	bilisource "github.com/yexca/kano-navi/backend/internal/source/bilibili"
	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
	"github.com/yexca/kano-navi/backend/internal/testutil"
)

// openOverview opens the runtime database, read pool included, over the
// synthetic overview fixture.
func openOverview(tb testing.TB, posts int) (*sqlite.Store, http.Handler, time.Time) {
	tb.Helper()
	store, err := sqlite.OpenStandalone(filepath.Join(tb.TempDir(), "database", "kano.sqlite"))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { store.Close() })
	testutil.SeedOverview(tb, store.DB(), posts)
	config, err := adminauth.NewConfig("development", "", "")
	if err != nil {
		tb.Fatal(err)
	}
	auth, err := adminauth.New(config)
	if err != nil {
		tb.Fatal(err)
	}
	now := time.Date(2026, 10, 11, 3, 0, 0, 0, time.UTC)
	handler := New(Options{
		Store: store, Auth: auth, Runs: &jobs.QueueManager{Store: store}, XHandles: []string{"synthetic_one"},
		Bilibili: &bilisource.Adapter{Options: bilisource.Options{Account: "10001"}}, Now: func() time.Time { return now },
	})
	return store, handler, now
}

// BenchmarkOverviewSynthetic times the polled overview request and its two
// aggregate reads over 17,500 synthetic posts.
func BenchmarkOverviewSynthetic(b *testing.B) {
	store, handler, now := openOverview(b, 17500)
	ctx := context.Background()
	b.Run("Request", func(b *testing.B) {
		for b.Loop() {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/admin/overview", nil))
			if w.Code != http.StatusOK {
				b.Fatalf("overview=%d %s", w.Code, w.Body)
			}
		}
	})
	b.Run("Counts", func(b *testing.B) {
		for b.Loop() {
			if _, err := store.AdminCounts(ctx, "2026-10-11"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Backlog", func(b *testing.B) {
		for b.Loop() {
			if _, err := store.AdminBacklog(ctx, now); err != nil {
				b.Fatal(err)
			}
		}
	})
}
