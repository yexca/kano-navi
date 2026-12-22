package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yexca/kano-navi/backend/internal/testutil"
)

const overviewToday = "2026-10-11"

func openOverviewFixture(t *testing.T) (*Store, time.Time) {
	t.Helper()
	store, err := OpenStandalone(filepath.Join(t.TempDir(), "database", "kano.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	testutil.SeedOverview(t, store.db, 3000)
	return store, time.Date(2026, 10, 11, 3, 0, 0, 0, time.UTC)
}

// The polled aggregates start from states and indexes; each must still count
// exactly the rows its rule holds for when every post is judged by it.
func TestAdminOverviewCountsMatchTheirRules(t *testing.T) {
	store, now := openOverviewFixture(t)
	ctx := context.Background()
	counts, err := store.AdminCounts(ctx, overviewToday)
	if err != nil {
		t.Fatal(err)
	}
	backlog, err := store.AdminBacklog(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	translationFailed := TranslatedPostSQL("p") + ` AND ` + TranslationFailedSQL(TranslationOwnerPost, "p")
	posts := `SELECT COUNT(*) FROM posts p LEFT JOIN post_llm_states s ON s.post_id=p.id WHERE `
	for name, tc := range map[string]struct {
		got  int
		rule string
	}{
		"posts":              {counts.Posts, posts + `p.deleted_at IS NULL`},
		"failedPosts":        {counts.FailedPosts, posts + `p.deleted_at IS NULL AND (s.status='failed' OR (` + translationFailed + `))`},
		"failedTranslations": {counts.FailedTranslations, posts + translationFailed},
		"extraction":         {backlog.Extraction, posts + postQueuedSQL("extraction")},
		"postRefresh":        {backlog.PostRefresh, posts + postQueuedSQL("refresh")},
		"postTranslation":    {backlog.PostTranslation, posts + postQueuedSQL("translation")},
	} {
		var want int
		if err := store.db.QueryRow(tc.rule).Scan(&want); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if want == 0 || tc.got != want {
			t.Errorf("%s=%d, its rule holds for %d", name, tc.got, want)
		}
	}
	reader := store.Reader()
	if again, err := reader.AdminCounts(ctx, overviewToday); err != nil || again != counts {
		t.Errorf("reader counts=%+v err=%v, want %+v", again, err, counts)
	}
	if again, err := reader.AdminBacklog(ctx, now); err != nil || again != backlog {
		t.Errorf("reader backlog=%+v err=%v, want %+v", again, err, backlog)
	}
}

// The console polls these reads, so none of them may walk the posts table.
func TestAdminOverviewCountsNeverWalkThePosts(t *testing.T) {
	store, now := openOverviewFixture(t)
	backlog, args := adminBacklogSQL(now)
	for name, steps := range map[string][]string{
		"counts":  queryPlan(t, store.db, adminCountsSQL(overviewToday), overviewToday),
		"backlog": queryPlan(t, store.db, backlog, args...),
	} {
		for _, step := range steps {
			if step == "SCAN posts" || step == "SCAN p" {
				t.Errorf("%s walk the posts: %s", name, strings.Join(steps, "; "))
			}
		}
	}
	if plan := strings.Join(queryPlan(t, store.db, backlog, args...), "; "); !strings.Contains(plan, "posts_refresh_requested_idx") {
		t.Errorf("the refresh requests do not use their index: %s", plan)
	}
}

func TestReaderSeesCommitsAndRefusesWrites(t *testing.T) {
	store, err := OpenStandalone(filepath.Join(t.TempDir(), "database", "kano.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	reader := store.Reader()
	if reader.DB() == store.DB() || reader.Reader().DB() != reader.DB() || reader.Writable() {
		t.Fatal("the reader must be a read-only view of the pool")
	}
	if err = reader.SaveLiveProbeSettings(ctx, LiveProbeSettings{Enabled: true, IntervalMinutes: 5}); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("a write through the reader: %v", err)
	}
	if _, err = reader.DB().Exec(`DELETE FROM app_settings`); err == nil {
		t.Fatal("the read pool accepted a write")
	}
	if err = store.SaveLiveProbeSettings(ctx, LiveProbeSettings{Enabled: false, IntervalMinutes: 5}); err != nil {
		t.Fatal(err)
	}
	if settings, err := reader.LiveProbeSettings(ctx); err != nil || settings.Enabled {
		t.Fatalf("settings=%+v err=%v, want the committed write", settings, err)
	}
	// A store without a pool reads through its own connections.
	snapshot, err := OpenReadOnly(testutil.NewSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	if snapshot.Reader() != snapshot {
		t.Fatal("a store without a pool must be its own reader")
	}
}
