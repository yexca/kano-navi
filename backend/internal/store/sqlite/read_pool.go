package sqlite

import (
	"context"
	"database/sql"

	"github.com/yexca/kano-navi/backend/internal/fault"
)

const publicReadConnections = 4

// Reader returns a view of the store whose reads use the read-only pool, for
// a caller outside this package that only reads and is asked often, so that
// it neither waits for a write transaction nor holds up the next one. The
// view sees every committed write and no open transaction, and refuses
// writes. A store without a pool (a read-only snapshot, which reads through
// its own connections, or a one-off command) is its own reader.
func (s *Store) Reader() *Store { return s.publicReader() }

// openReadPool enables WAL on the writable runtime database and opens a
// separate read-only pool for public projections. The writer remains the
// Store's single connection, so mutations keep their existing single-flight
// behavior while independent public reads can run concurrently.
func (s *Store) openReadPool(ctx context.Context) error {
	if s == nil || s.db == nil || s.databasePath == "" {
		return ErrUnavailable
	}
	if _, err := s.db.ExecContext(ctx, "PRAGMA journal_mode=WAL"); err != nil {
		return fault.Wrap(ErrUnavailable, "WAL could not be enabled", err)
	}
	reader, err := sql.Open("sqlite", "file:"+s.databasePath+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return fault.Wrap(ErrUnavailable, "read pool could not be opened", err)
	}
	reader.SetMaxOpenConns(publicReadConnections)
	reader.SetMaxIdleConns(publicReadConnections)
	if err = reader.PingContext(ctx); err != nil {
		_ = reader.Close()
		return fault.Wrap(ErrUnavailable, "read pool could not be read", err)
	}
	s.readDB = reader
	return nil
}

// publicReader returns a shallow Store view whose reads use the read-only
// pool. Clearing readDB on the view prevents nested public methods from
// cloning it again. Writes always use the original Store and its one writer
// connection.
func (s *Store) publicReader() *Store {
	if s == nil || s.readDB == nil || s.db == s.readDB {
		return s
	}
	view := *s
	view.db = s.readDB
	view.readDB = nil
	view.writable = false
	view.workflowWritable = false
	return &view
}
