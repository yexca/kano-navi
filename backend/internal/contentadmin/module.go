// Package contentadmin owns the operator routes for profile media, schedule
// image reviews, post reprocess requests and post quote decisions; see
// docs/architecture/admin-api.md.
package contentadmin

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/yexca/kano-navi/backend/internal/httpx"
	"github.com/yexca/kano-navi/backend/internal/jobs"
	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
)

// Options configures a Module. Every field is optional.
type Options struct {
	// HTTPClient performs profile discovery and candidate downloads. Its
	// transport is reused; the timeout and manual redirect policy are always
	// replaced so each hop is revalidated against the host allowlists.
	HTTPClient *http.Client
	// Now supplies stored timestamps. It defaults to time.Now.
	Now func() time.Time
	// PublicAssetsDir is the tracked /assets directory used to resolve fixed
	// schedule images. It defaults to ../public/assets next to the data root.
	PublicAssetsDir string
	// XHandles names Kano's own X accounts surfaced in Account Avatars.
	XHandles []string
	// BilibiliAvatar reads the configured Bilibili account's current avatar
	// address and its space link through the Bilibili client. Without it the
	// Bilibili discovery fails.
	BilibiliAvatar func(context.Context) (imageURL, spaceURL string, err error)
	// BilibiliAccount is the configured Bilibili account's mid, surfaced in
	// Account Avatars as one of Kano's own accounts.
	BilibiliAccount string
	// Runs starts the schedule scan a reprocess request asks for. Without it
	// the request waits for the next scan.
	Runs jobs.Manager
}

// Module implements httpx.AdminModule.
type Module struct {
	store     *sqlite.Store
	db        *sql.DB
	dataRoot  string
	assetsDir string
	client    *http.Client
	now       func() time.Time
	xHandles  []string
	// bilibiliAvatar is Options.BilibiliAvatar.
	bilibiliAvatar func(context.Context) (string, string, error)
	// bilibiliAccount is Options.BilibiliAccount.
	bilibiliAccount string
	// runs is Options.Runs.
	runs jobs.Manager
	// selectMu serializes selected-file replacement with its metadata update.
	selectMu sync.Mutex
}

var _ httpx.AdminModule = (*Module)(nil)

// New builds the content admin module over an opened store.
func New(store *sqlite.Store, opts Options) *Module {
	m := &Module{store: store, db: store.DB(), dataRoot: store.DataRoot(), now: opts.Now, assetsDir: opts.PublicAssetsDir, xHandles: append([]string{}, opts.XHandles...), bilibiliAvatar: opts.BilibiliAvatar, bilibiliAccount: opts.BilibiliAccount, runs: opts.Runs}
	if m.now == nil {
		m.now = time.Now
	}
	if m.assetsDir == "" && m.dataRoot != "" {
		m.assetsDir = filepath.Join(filepath.Dir(m.dataRoot), "public", "assets")
	}
	client := http.Client{}
	if opts.HTTPClient != nil {
		client = *opts.HTTPClient
	}
	client.Timeout = fetchTimeout
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	m.client = &client
	return m
}

// opError is an expected operation failure. It surfaces as a bare 500
// internal_error; the fixed message is only stored as last_error.
type opError struct{ message string }

func (e *opError) Error() string { return e.message }

func failure(message string) error { return &opError{message: message} }

func (m *Module) timestamp() string { return sqlite.ISOTime(m.now()) }

// AdminRoutes lists the profile media, schedule image, deleted item setting,
// post reprocess, dismissal, schedule image pick and post quote endpoints. The router has
// already authenticated the session and applied the origin guard.
func (m *Module) AdminRoutes() []httpx.Route {
	id := func(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { next(w, r, r.PathValue("id")) }
	}
	account := func(next func(http.ResponseWriter, *http.Request, string, string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			next(w, r, r.PathValue("source"), r.PathValue("handle"))
		}
	}
	candidate := func(next func(http.ResponseWriter, *http.Request, string, string, string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			next(w, r, r.PathValue("source"), r.PathValue("handle"), r.PathValue("id"))
		}
	}
	return []httpx.Route{
		{Method: http.MethodGet, Path: "/profile-media", Handler: m.guard(m.listProfileMediaRoute)},
		{Method: http.MethodPost, Path: "/profile-media", Handler: m.guard(m.addProfileMedia)},
		{Method: http.MethodPost, Path: "/profile-media/discover", Handler: m.guard(m.discoverProfileMediaRoute)},
		{Method: http.MethodPost, Path: "/profile-media/clear", Handler: m.guard(m.clearProfileMediaRoute)},
		{Method: http.MethodPost, Path: "/profile-media/upload", Handler: m.guard(func(w http.ResponseWriter, r *http.Request) {
			m.uploadProfileMedia(w, r, r.URL.Query().Get("slot"))
		})},
		{Method: http.MethodGet, Path: "/profile-media/{id}/preview", Handler: m.guard(id(m.previewProfileMedia))},
		{Method: http.MethodPost, Path: "/profile-media/{id}/download", Handler: m.guard(id(m.downloadProfileMediaRoute))},
		{Method: http.MethodPost, Path: "/profile-media/{id}/select", Handler: m.guard(id(m.selectProfileMediaRoute))},
		{Method: http.MethodDelete, Path: "/profile-media/{id}", Handler: m.guard(id(m.deleteProfileMediaRoute))},
		{Method: http.MethodGet, Path: "/account-avatars", Handler: m.guard(m.listAccountAvatarsRoute)},
		{Method: http.MethodPost, Path: "/account-avatars/{source}/{handle}/discover", Handler: m.guard(account(m.discoverAccountAvatarRoute))},
		{Method: http.MethodPost, Path: "/account-avatars/{source}/{handle}/url", Handler: m.guard(account(m.addAccountAvatarURLRoute))},
		{Method: http.MethodPost, Path: "/account-avatars/{source}/{handle}/upload", Handler: m.guard(account(m.uploadAccountAvatarRoute))},
		{Method: http.MethodPut, Path: "/account-avatars/{source}/{handle}/mode", Handler: m.guard(account(m.setAccountAvatarModeRoute))},
		{Method: http.MethodPost, Path: "/account-avatars/{source}/{handle}/apply-profile", Handler: m.guard(account(m.applyAccountAvatarToProfileRoute))},
		{Method: http.MethodGet, Path: "/account-avatars/{source}/{handle}/candidates/{id}/preview", Handler: m.guard(candidate(m.previewAccountAvatarCandidateRoute))},
		{Method: http.MethodPost, Path: "/account-avatars/{source}/{handle}/candidates/{id}/download", Handler: m.guard(candidate(m.downloadAccountAvatarCandidateRoute))},
		{Method: http.MethodPost, Path: "/account-avatars/{source}/{handle}/candidates/{id}/select", Handler: m.guard(candidate(m.selectAccountAvatarCandidateRoute))},
		{Method: http.MethodDelete, Path: "/account-avatars/{source}/{handle}/candidates/{id}", Handler: m.guard(candidate(m.deleteAccountAvatarCandidateRoute))},
		{Method: http.MethodGet, Path: "/schedule-images", Handler: m.guard(m.listScheduleAssetsRoute)},
		{Method: http.MethodGet, Path: "/schedule-attention", Handler: m.guard(m.scheduleAttentionRoute)},
		{Method: http.MethodPost, Path: "/schedule-images/{id}/review", Handler: m.guard(id(m.manualReviewRoute))},
		{Method: http.MethodPut, Path: "/schedule-images/{id}/period", Handler: m.guard(id(m.periodRoute))},
		{Method: http.MethodGet, Path: "/posts/settings", Handler: m.guard(m.showDeletedRoute(sqlite.PostsShowDeletedSetting))},
		{Method: http.MethodPut, Path: "/posts/settings", Handler: m.guard(m.updateShowDeletedRoute(sqlite.PostsShowDeletedSetting))},
		{Method: http.MethodGet, Path: "/works/settings", Handler: m.guard(m.showDeletedRoute(sqlite.WorksShowDeletedSetting))},
		{Method: http.MethodPut, Path: "/works/settings", Handler: m.guard(m.updateShowDeletedRoute(sqlite.WorksShowDeletedSetting))},
		{Method: http.MethodPost, Path: "/posts/reprocess", Handler: m.guard(m.reprocessPosts)},
		{Method: http.MethodPost, Path: "/posts/dismiss", Handler: m.guard(m.dismissPosts)},
		{Method: http.MethodPost, Path: "/posts/refresh", Handler: m.guard(m.refreshPosts)},
		{Method: http.MethodPost, Path: "/posts/{id}/reprocess", Handler: m.guard(id(m.reprocessPost))},
		{Method: http.MethodPost, Path: "/posts/{id}/dismiss", Handler: m.guard(id(m.dismissPost))},
		{Method: http.MethodPut, Path: "/posts/{id}/schedule-image", Handler: m.guard(id(m.pickScheduleImageRoute))},
		{Method: http.MethodPut, Path: "/posts/{id}/visibility", Handler: m.guard(id(m.postVisibilityRoute))},
		{Method: http.MethodPut, Path: "/posts/{id}/quote/hidden", Handler: m.guard(id(m.quoteHiddenRoute))},
		{Method: http.MethodPost, Path: "/posts/{id}/refresh", Handler: m.guard(id(m.refreshPostRoute))},
	}
}

// guard rejects every route without a database and every write against a
// read-only one.
func (m *Module) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case m == nil || m.db == nil:
			httpx.WriteCode(w, http.StatusServiceUnavailable, "database_unavailable")
		case r.Method != http.MethodGet && r.Method != http.MethodHead && !m.store.Writable():
			httpx.ReadOnly(w)
		default:
			next(w, r)
		}
	}
}

// writeFailure reports validation failures with their message and everything
// else with the fixed internal code; raw causes are never serialized.
func writeFailure(w http.ResponseWriter, err error) {
	var op *opError
	if errors.As(err, &op) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		httpx.InternalError(w, err)
		return
	}
	httpx.WriteError(w, err)
}

// queryer is satisfied by both *sql.DB and *sql.Tx.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// inTx runs fn in one write transaction. It must never wrap a network request
// or a large file write: the pool has a single connection.
func (m *Module) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
