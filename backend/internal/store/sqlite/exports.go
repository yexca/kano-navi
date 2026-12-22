package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/yexca/kano-navi/backend/internal/fault"
)

// DB exposes the store's single writer connection to sibling feature packages
// (LLM configuration, profile media, schedule extraction, MCP). Public read
// projections use the store's separate read-only pool; callers here still own
// every *sql.Rows and must never keep a transaction open across a network
// request. On a Reader view it is that pool, for reads only.
func (s *Store) DB() *sql.DB {
	if s == nil {
		return nil
	}
	return s.db
}

// Writable reports whether operator mutations are enabled for this process.
func (s *Store) Writable() bool { return s != nil && s.writable }

// DataRoot is the runtime data directory that contains database/, x/,
// youtube/ and avatar/.
func (s *Store) DataRoot() string {
	if s == nil {
		return ""
	}
	return s.dataRoot
}

// ISOTime formats an instant the way JavaScript's Date#toISOString does, which
// is the timestamp format stored throughout the snapshot.
func ISOTime(t time.Time) string { return workflowTime(t) }

// BumpRevisionTx advances the dashboard revision inside a caller transaction.
func BumpRevisionTx(ctx context.Context, tx *sql.Tx, now string) error {
	return bumpRevision(ctx, tx, now)
}

// BumpDashboardRevision tells polling browsers that the snapshot changed.
func (s *Store) BumpDashboardRevision(ctx context.Context) error {
	if s == nil || s.db == nil {
		return ErrUnavailable
	}
	if !s.writable && !s.workflowWritable {
		return ErrReadOnly
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fault.Wrap(ErrUnavailable, "transaction", err)
	}
	defer tx.Rollback()
	if err = bumpRevision(ctx, tx, ISOTime(time.Now())); err != nil {
		return fault.Wrap(ErrUnavailable, "revision", err)
	}
	if err = tx.Commit(); err != nil {
		return fault.Wrap(ErrUnavailable, "revision", err)
	}
	return nil
}

// SourceFetchedAt is meta.sourceFetchedAt: each source's latest successful
// recent read (x, youtube, bilibili, shop), nil when it has none.
func (s *Store) SourceFetchedAt(ctx context.Context) (map[string]*string, error) {
	if s == nil || s.db == nil {
		return nil, ErrUnavailable
	}
	return s.sourceFetchedAt(ctx)
}
