package sqlite

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yexca/kano-navi/backend/internal/fault"
)

// Canonical fresh schema and public static seeds are compiled into the binary.
// bootstrap.sql and static-seed.json are the source of truth for a new
// database; schema_upgrade.go brings older snapshots to the same shape.
//
//go:embed bootstrap.sql
var bootstrapSchema string

//go:embed static-seed.json
var publicStaticSeed []byte

// OpenInitialized creates a fresh current-schema database or seeds missing
// static records in an existing current-schema snapshot. It never reconstructs
// unknown tables, clears snapshots, or changes provider configuration.
func OpenInitialized(filename string, adminWrites, workflowWrites bool) (*Store, error) {
	return openInitialized(filename, adminWrites, workflowWrites, false)
}

func openInitialized(filename string, adminWrites, workflowWrites, upgrade bool) (*Store, error) {
	if strings.TrimSpace(filename) == "" {
		return nil, ErrUnavailable
	}
	abs, err := filepath.Abs(filename)
	if err != nil {
		return nil, fault.Wrap(ErrUnavailable, "", err)
	}
	if info, e := os.Stat(abs); e == nil && !info.Mode().IsRegular() {
		return nil, ErrUnavailable
	} else if e != nil && !os.IsNotExist(e) {
		return nil, fault.Wrap(ErrUnavailable, "", e)
	}
	if err = os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
		return nil, fault.Wrap(ErrUnavailable, "", err)
	}
	db, err := sql.Open("sqlite", "file:"+abs+"?mode=rwc&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, fault.Wrap(ErrUnavailable, "", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	failed := true
	defer func() {
		if failed {
			db.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fault.Wrap(ErrUnavailable, "", err)
	}
	defer tx.Rollback()
	var tables int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`).Scan(&tables); err != nil {
		return nil, fault.Wrap(ErrSchema, "", err)
	}
	if tables == 0 {
		if _, err = tx.ExecContext(ctx, bootstrapSchema); err != nil {
			return nil, fault.Wrap(ErrSchema, "fresh schema could not be created", err)
		}
	} else {
		// The site owner applies additive upgrades first; every other opener
		// validates before making any seed write and leaves old schemas alone.
		if upgrade {
			if err = upgradeSchema(ctx, tx); err != nil {
				return nil, err
			}
		}
		if err = verifySchema(ctx, dbInTransaction{tx}); err != nil {
			return nil, err
		}
	}
	if err = seedStatic(ctx, tx, false); err != nil {
		return nil, fault.Wrap(ErrSchema, "", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fault.Wrap(ErrUnavailable, "", err)
	}
	if err = migrateWorkflowSchema(ctx, db); err != nil {
		return nil, err
	}
	if err = verifySchema(ctx, db); err != nil {
		return nil, err
	}
	failed = false
	return &Store{db: db, databasePath: abs, dataRoot: filepath.Dir(filepath.Dir(abs)), writable: adminWrites, workflowWritable: workflowWrites, workflowVersion: WorkflowSchemaVersion, sourceSync: true, sourceChain: true}, nil
}

// verifySchema only requires QueryContext; both fresh creation and inspection
// use the same transaction so validation cannot race a seed write.
type dbInTransaction struct{ *sql.Tx }

// seedStatic inserts the public static records. Existing rows are kept unless
// overwrite restores them to the shipped wording.
func seedStatic(ctx context.Context, tx *sql.Tx, overwrite bool) error {
	var data struct {
		Profile   map[string]any   `json:"profile"`
		Timeline  []map[string]any `json:"timeline"`
		Resources []map[string]any `json:"resources"`
	}
	if err := json.Unmarshal(publicStaticSeed, &data); err != nil {
		return fault.Wrap(ErrSchema, "", err)
	}
	p := data.Profile
	profileSQL, timelineSQL, resourceSQL := `INSERT OR IGNORE INTO profiles(id,display_name,romanized_name,bio,avatar_url,banner_url,x_url,youtube_url,updated_at,raw_json) VALUES(?,?,?,?,?,?,?,?,?,NULL)`,
		`INSERT OR IGNORE INTO timeline(id,year,title,detail,sort_order,raw_json) VALUES(?,?,?,?,?,NULL)`,
		`INSERT OR IGNORE INTO resources(id,title,detail,icon,tone,url,sort_order,raw_json) VALUES(?,?,?,?,?,?,?,NULL)`
	if overwrite {
		profileSQL = `INSERT INTO profiles(id,display_name,romanized_name,bio,avatar_url,banner_url,x_url,youtube_url,updated_at,raw_json) VALUES(?,?,?,?,?,?,?,?,?,NULL) ON CONFLICT(id) DO UPDATE SET display_name=excluded.display_name,romanized_name=excluded.romanized_name,bio=excluded.bio,avatar_url=excluded.avatar_url,banner_url=excluded.banner_url,x_url=excluded.x_url,youtube_url=excluded.youtube_url,updated_at=excluded.updated_at`
		timelineSQL = `INSERT INTO timeline(id,year,title,detail,sort_order,raw_json) VALUES(?,?,?,?,?,NULL) ON CONFLICT(id) DO UPDATE SET year=excluded.year,title=excluded.title,detail=excluded.detail,sort_order=excluded.sort_order`
		resourceSQL = `INSERT INTO resources(id,title,detail,icon,tone,url,sort_order,raw_json) VALUES(?,?,?,?,?,?,?,NULL) ON CONFLICT(id) DO UPDATE SET title=excluded.title,detail=excluded.detail,icon=excluded.icon,tone=excluded.tone,url=excluded.url,sort_order=excluded.sort_order`
	}
	if _, err := tx.ExecContext(ctx, profileSQL, p["id"], p["display_name"], p["romanized_name"], p["bio"], p["avatar_url"], p["banner_url"], p["x_url"], p["youtube_url"], p["updated_at"]); err != nil {
		return err
	}
	for _, v := range data.Timeline {
		if _, err := tx.ExecContext(ctx, timelineSQL, v["id"], v["year"], v["title"], v["detail"], v["sort_order"]); err != nil {
			return err
		}
	}
	for _, v := range data.Resources {
		if _, err := tx.ExecContext(ctx, resourceSQL, v["id"], v["title"], v["detail"], v["icon"], v["tone"], v["url"], v["sort_order"]); err != nil {
			return err
		}
	}
	now := workflowTime(time.Now())
	settings := map[string]string{"dashboard_revision": "0", "x_accounts": `["kano_2525","_Kanotic"]`, "llm_route_targets_migrated": "1", "llm_verify_queue_seeded": "1", "llm_image_queue_seeded": "1"}
	for key, value := range settings {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO app_settings(key,value,updated_at) VALUES(?,?,?)`, key, value, now); err != nil {
			return err
		}
	}
	return nil
}

// SeedStatic adds missing public static records. With overwrite it also
// restores the shipped profile, timeline and resource wording. Source
// snapshots, events, media and operator configuration are never touched.
func (s *Store) SeedStatic(ctx context.Context, overwrite bool) error {
	if s == nil || s.db == nil || !s.writable {
		return ErrReadOnly
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fault.Wrap(ErrUnavailable, "", err)
	}
	defer tx.Rollback()
	if err = seedStatic(ctx, tx, overwrite); err != nil {
		return fault.Wrap(ErrSchema, "", err)
	}
	if overwrite {
		if err = bumpRevision(ctx, tx, workflowTime(time.Now())); err != nil {
			return fault.Wrap(ErrUnavailable, "", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fault.Wrap(ErrUnavailable, "", err)
	}
	return nil
}

// SnapshotCounts reports how many rows each snapshot table holds.
func (s *Store) SnapshotCounts(ctx context.Context) (map[string]int, error) {
	if s == nil || s.db == nil {
		return nil, ErrUnavailable
	}
	counts := map[string]int{}
	for _, table := range []string{"profiles", "posts", "events", "videos", "focus", "timeline", "resources", "assets", "media_assets", "media_links"} {
		var count int
		if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil {
			return nil, fault.Wrap(ErrSchema, "", err)
		}
		counts[table] = count
	}
	return counts, nil
}
