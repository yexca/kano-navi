package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/yexca/kano-navi/backend/internal/publicview"
	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
	"github.com/yexca/kano-navi/backend/internal/works"
)

const archivePageSize = 30

// archiveNumber reads a positive page or page size; anything else falls back.
func archiveNumber(query url.Values, key string, fallback int) int {
	value, ok := parseInt10(query.Get(key))
	if !ok || value < 1 {
		return fallback
	}
	if value > 1<<20 {
		return 1 << 20
	}
	return int(value)
}

func writeArchiveError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sqlite.ErrInvalidCalendarRange):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_range"}, "")
	case errors.Is(err, sqlite.ErrInvalidAccount):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_account"}, "")
	case errors.Is(err, sqlite.ErrInvalidVideoCategory):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_category"}, "")
	case errors.Is(err, sqlite.ErrInvalidPostKind):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_kind"}, "")
	default:
		writeUnavailable(w, err, "")
	}
}

func archivePayload[T any](page *sqlite.ArchivePage[T], project func(T) map[string]any) map[string]any {
	items := make([]any, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, project(item))
	}
	return map[string]any{
		"items": items, "page": page.Page, "pageSize": page.PageSize, "total": page.Total,
		"totalPages": page.TotalPages, "hasNext": page.HasNext, "revision": page.Revision,
		"adjacent": map[string]any{"previous": page.Previous, "next": page.Next},
	}
}

// posts serves the post archive of a kind (post by default, reply, repost or
// all), newest first, optionally for one account: with from and to, the
// items of that inclusive Japan-date range; without them, the timeline of
// every dated item, or of those on or before the inclusive Japan date until.
// Its pages are kept per revision.
func (h *Handler) posts(w http.ResponseWriter, r *http.Request) {
	h.servePostRead(w, r, h.postsRead(r.URL.Query()))
}

func (h *Handler) postsRead(query url.Values) postRead {
	pageNumber, pageSize := archiveNumber(query, "page", 1), archiveNumber(query, "pageSize", archivePageSize)
	ranged := query.Has("from") || query.Has("to")
	// The store matches the account without case, so its spelling names no
	// other read.
	request := fmt.Sprintf("posts range=%t from=%q to=%q until=%t:%q account=%q kind=%q page=%d size=%d",
		ranged, query.Get("from"), query.Get("to"), query.Has("until"), query.Get("until"),
		strings.ToLower(query.Get("account")), query.Get("kind"), pageNumber, pageSize)
	return postRead{request: request, read: func(ctx context.Context) (map[string]any, error) {
		var page *sqlite.ArchivePage[sqlite.PostItem]
		var err error
		switch {
		case ranged && query.Has("until"):
			err = sqlite.ErrInvalidCalendarRange
		case ranged:
			page, err = h.store.GetPostArchive(ctx, query.Get("from"), query.Get("to"), query.Get("account"), query.Get("kind"), pageNumber, pageSize)
		default:
			page, err = h.store.GetPostTimeline(ctx, query.Get("until"), query.Get("account"), query.Get("kind"), pageNumber, pageSize)
		}
		if err != nil {
			return nil, err
		}
		payload := h.public(archivePayload(page, publicview.PublicPostItem))
		payload["accountCounts"] = page.AccountCounts
		payload["accountAvatars"] = h.public(publicview.PublicAccountAvatars(page.AccountAvatars))
		return payload, nil
	}}
}

// postMonths serves the post archive's month index of a kind: every Japan
// month that holds an item of it, oldest first, with its per-account
// counts. It also names the accounts the archive filters by, with their
// avatars, and is kept per revision.
func (h *Handler) postMonths(w http.ResponseWriter, r *http.Request) {
	h.servePostRead(w, r, h.postMonthsRead(r.URL.Query().Get("kind")))
}

func (h *Handler) postMonthsRead(kind string) postRead {
	return postRead{request: fmt.Sprintf("post months kind=%q", kind), read: func(ctx context.Context) (map[string]any, error) {
		months, revision, err := h.store.GetPostMonths(ctx, kind)
		if err != nil {
			return nil, err
		}
		accounts, err := h.store.GetPostArchiveFilterAccounts(ctx)
		if err != nil {
			return nil, err
		}
		avatars, err := h.store.AccountAvatars(ctx)
		if err != nil {
			return nil, err
		}
		payload := archiveMonthsPayload(months, revision, "accountCounts")
		payload["accounts"] = map[string]any{"x": accounts.X, "bilibili": accounts.Bilibili}
		payload["accountAvatars"] = h.public(publicview.PublicAccountAvatars(avatars))
		return payload, nil
	}}
}

// videoMonths serves the video timeline's month index: every Japan month that
// holds a public video, oldest first, with its per-category counts.
func (h *Handler) videoMonths(w http.ResponseWriter, r *http.Request) {
	months, revision, err := h.store.GetVideoMonths(r.Context())
	writeArchiveMonths(w, r, months, revision, err, "categoryCounts")
}

func writeArchiveMonths(w http.ResponseWriter, r *http.Request, months []sqlite.ArchiveMonth, revision int64, err error, countsKey string) {
	if err != nil {
		writeArchiveError(w, err)
		return
	}
	writeRevalidatedJSON(w, r, archiveMonthsPayload(months, revision, countsKey), nil)
}

func archiveMonthsPayload(months []sqlite.ArchiveMonth, revision int64, countsKey string) map[string]any {
	items := make([]any, 0, len(months))
	for _, month := range months {
		items = append(items, map[string]any{"month": month.Month, "total": month.Total, countsKey: month.Counts})
	}
	return map[string]any{"months": items, "revision": revision}
}

// videos serves the video archive, newest first, optionally of one category:
// with from and to, the stored videos whose scheduled or published time falls
// in that inclusive Japan-date range; without them, the timeline of every
// dated video, or of those on or before the inclusive Japan date until.
func (h *Handler) videos(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	pageNumber, pageSize := archiveNumber(query, "page", 1), archiveNumber(query, "pageSize", archivePageSize)
	var page *sqlite.ArchivePage[sqlite.Video]
	var err error
	if query.Has("from") || query.Has("to") {
		if query.Has("until") {
			err = sqlite.ErrInvalidCalendarRange
		} else {
			page, err = h.store.GetVideoArchive(r.Context(), query.Get("from"), query.Get("to"), query.Get("category"), pageNumber, pageSize, h.now())
		}
	} else {
		page, err = h.store.GetVideoTimeline(r.Context(), query.Get("until"), query.Get("category"), pageNumber, pageSize, h.now())
	}
	if err != nil {
		writeArchiveError(w, err)
		return
	}
	payload := h.public(archivePayload(page, publicview.PublicVideo))
	payload["categoryCounts"] = page.CategoryCounts
	// The body includes the time-derived fields (isUpcoming, liveStatus), so
	// its ETag changes when they expire as well as with stored data.
	writeRevalidatedJSON(w, r, payload, nil)
}

// worksUploads serves what this instance knows about the Works page's
// uploads: each one's cover and stored videos, joined by video ID on read.
func (h *Handler) worksUploads(w http.ResponseWriter, r *http.Request) {
	index := works.Packaged()
	overlay, err := h.store.GetWorksOverlay(r.Context(), index)
	if err != nil {
		writeArchiveError(w, err)
		return
	}
	writeRevalidatedJSON(w, r, h.public(publicview.WorksUploads(index, overlay)), nil)
}
