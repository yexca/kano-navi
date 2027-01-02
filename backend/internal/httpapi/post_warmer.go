package httpapi

import (
	"context"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/yexca/kano-navi/backend/internal/oplog"
)

const (
	// postPageSize is how many posts the posts page reads at a time. Keep in
	// step with timelinePageSizes in src/dashboard/archive-query.ts: a page of
	// another size is another read.
	postPageSize = 20
	// postWarmInterval is how often the warmer reads the revision, which is
	// the only signal that covers a write by another process.
	postWarmInterval = 2 * time.Second
	// postWarmQuiet is how long the revision stands before the warmer
	// computes, since one workflow run advances it several times.
	postWarmQuiet = 5 * time.Second
)

// PostWarmer computes the reads the posts page opens with once a new revision
// settles, so the first visitor after an update finds them prepared. It works
// on the local database only.
type PostWarmer struct {
	handler  *Handler
	interval time.Duration
	quiet    time.Duration

	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// The loop's own state: the revision it last read, since when it stands
	// (or since when its last attempt failed), and whether its reads are kept.
	known    bool
	revision int64
	since    time.Time
	warm     bool
}

// PostWarmer returns the handler's warmer, which Start runs.
func (h *Handler) PostWarmer() *PostWarmer {
	return &PostWarmer{handler: h, interval: postWarmInterval, quiet: postWarmQuiet}
}

func (w *PostWarmer) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		var loop oplog.Loop
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()
		for {
			_ = loop.Run(ctx, "post warming", func(ctx context.Context) error {
				return w.pass(ctx, time.Now())
			})
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

// Stop ends the loop after the read it is computing.
func (w *PostWarmer) Stop() {
	w.mu.Lock()
	cancel := w.cancel
	w.cancel = nil
	w.mu.Unlock()
	if cancel != nil {
		cancel()
		w.wg.Wait()
	}
}

// pass reads the revision and computes its reads once it has stood for the
// quiet period; the first revision after a start does not wait. A failed
// attempt waits for another quiet period.
func (w *PostWarmer) pass(ctx context.Context, now time.Time) error {
	revision, err := w.handler.store.GetDashboardRevision(ctx)
	if err != nil {
		return err
	}
	switch {
	case !w.known:
		w.known, w.revision = true, revision
	case revision != w.revision:
		w.revision, w.since, w.warm = revision, now, false
		return nil
	case w.warm || now.Sub(w.since) < w.quiet:
		return nil
	}
	w.since = now
	for _, read := range w.handler.openingPostReads() {
		if err = ctx.Err(); err != nil {
			return err
		}
		if _, err = w.handler.cachedPostRead(ctx, revision, read); err != nil {
			return err
		}
	}
	w.warm = true
	return nil
}

// openingPostReads are the reads the posts page sends as it opens: the newest
// posts, the month index, and the second page, which it asks for as soon as
// the first one shows.
func (h *Handler) openingPostReads() []postRead {
	page := func(number int) postRead {
		return h.postsRead(url.Values{"page": {strconv.Itoa(number)}, "pageSize": {strconv.Itoa(postPageSize)}})
	}
	return []postRead{page(1), h.postMonthsRead(""), page(2)}
}
