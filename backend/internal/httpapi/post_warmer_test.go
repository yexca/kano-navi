package httpapi

import (
	"context"
	"testing"
	"time"

	"github.com/yexca/kano-navi/backend/internal/testutil"
)

// The posts page's opening reads as the browser sends them.
var openingPaths = []string{"/api/posts?page=1&pageSize=20", "/api/posts/months", "/api/posts?page=2&pageSize=20"}

// keptReads counts the prepared reads of a revision.
func keptReads(cache *postReadCache, revision int64) int {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.revision != revision {
		return 0
	}
	return len(cache.entries)
}

// The warmer computes the opening reads at once after a start, and again once
// a new revision has stood for the quiet period; a revision that keeps moving
// waits. A post stored without a new revision shows which answers were
// computed before it.
func TestPostWarmerPreparesTheOpeningReads(t *testing.T) {
	p := newCachedPosts(t)
	warmer := p.handler.(*Handler).PostWarmer()
	ctx := context.Background()
	start := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	pass := func(after time.Duration) {
		t.Helper()
		if err := warmer.pass(ctx, start.Add(after)); err != nil {
			t.Fatal(err)
		}
	}
	kept := func() int { return keptReads(warmer.handler.postReads, warmer.revision) }

	pass(0)
	if kept() != len(openingPaths) {
		t.Fatalf("%d reads kept after a start, want %d", kept(), len(openingPaths))
	}
	p.addPost("post-second", "2026-10-02T03:00:00Z")
	if lists(p.read(openingPaths[0], ""), "post-second") {
		t.Fatal("the browser's first page was not the prepared one")
	}

	p.bumpRevision()
	pass(10 * time.Second)
	pass(13 * time.Second)
	p.bumpRevision()
	pass(14 * time.Second)
	pass(18 * time.Second)
	if kept() != 0 {
		t.Fatal("a revision that had not settled was computed")
	}
	pass(19 * time.Second)
	if kept() != len(openingPaths) {
		t.Fatalf("%d reads kept once the revision settled, want %d", kept(), len(openingPaths))
	}
	p.addPost("post-third", "2026-10-03T03:00:00Z")
	for _, path := range openingPaths {
		p.read(path, "")
	}
	if page := p.read(openingPaths[0], ""); !lists(page, "post-second") || lists(page, "post-third") {
		t.Fatalf("the first page was not prepared at the settled revision: %s", page.Body)
	}
	if kept() != len(openingPaths) {
		t.Fatal("an opening read was not among the prepared ones")
	}
}

// A failed attempt is tried again after another quiet period, and the loop
// stops with the server.
func TestPostWarmerRetriesAndStops(t *testing.T) {
	p := newCachedPosts(t)
	warmer := p.handler.(*Handler).PostWarmer()
	ctx := context.Background()
	start := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	testutil.Exec(t, p.path, `ALTER TABLE posts RENAME TO posts_away`)
	if err := warmer.pass(ctx, start); err == nil || warmer.warm {
		t.Fatalf("a failed attempt counted as prepared: %v", err)
	}
	testutil.Exec(t, p.path, `ALTER TABLE posts_away RENAME TO posts`)
	if err := warmer.pass(ctx, start.Add(time.Second)); err != nil || warmer.warm {
		t.Fatalf("a failed attempt was retried at once: %v", err)
	}
	if err := warmer.pass(ctx, start.Add(warmer.quiet)); err != nil || !warmer.warm {
		t.Fatalf("a failed attempt was not retried: %v", err)
	}

	p = newCachedPosts(t)
	p.bumpRevision()
	handler := p.handler.(*Handler)
	running := handler.PostWarmer()
	running.interval = time.Millisecond
	running.Start()
	running.Start()
	for deadline := time.Now().Add(5 * time.Second); keptReads(handler.postReads, 1) < len(openingPaths); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the running warmer prepared nothing")
		}
	}
	running.Stop()
	running.Stop()
}
