package adminapi

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/yexca/kano-navi/backend/internal/httpx"
	"github.com/yexca/kano-navi/backend/internal/oplog"
	ytsource "github.com/yexca/kano-navi/backend/internal/source/youtube"
)

func (a *api) ytdlpStatus(w http.ResponseWriter, r *http.Request) {
	if a.YoutubeYTDLP == nil {
		httpx.WriteJSON(w, http.StatusOK, ytsource.YTDLPStatus{})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, a.YoutubeYTDLP.Status(r.Context()))
}

// ytdlpUpdates runs one yt-dlp update at a time. An update outlives the
// request that started it, so a request made while one runs waits for that
// update instead of starting another.
type ytdlpUpdates struct {
	mu      sync.Mutex
	current *ytdlpUpdate
}

type ytdlpUpdate struct {
	done chan struct{}
	err  error
}

// join returns the running update, or starts one with update.
func (u *ytdlpUpdates) join(update func(context.Context) error) *ytdlpUpdate {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.current != nil {
		return u.current
	}
	run := &ytdlpUpdate{done: make(chan struct{})}
	u.current = run
	go func() {
		// The runner's update timeout bounds the update; no request ends it,
		// so a binary is never left half replaced.
		run.err = oplog.Protect(func() error { return update(context.Background()) })
		oplog.Failure("yt-dlp update failed", run.err)
		u.mu.Lock()
		u.current = nil
		u.mu.Unlock()
		close(run.done)
	}()
	return run
}

func (a *api) updateYTDLP(w http.ResponseWriter, r *http.Request) {
	if a.YoutubeYTDLP == nil {
		httpx.WriteCode(w, http.StatusServiceUnavailable, "youtube_ytdlp_unavailable")
		return
	}
	run := a.ytdlp.join(a.YoutubeYTDLP.Update)
	select {
	case <-run.done:
	case <-r.Context().Done():
		// The browser stopped waiting; the update finishes on its own.
		return
	}
	if err := run.err; err != nil {
		var sourceErr *ytsource.Error
		if errors.As(err, &sourceErr) {
			httpx.WriteCode(w, http.StatusServiceUnavailable, sourceErr.Code)
			return
		}
		httpx.WriteCode(w, http.StatusServiceUnavailable, "youtube_ytdlp_update_failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, a.YoutubeYTDLP.Status(r.Context()))
}
