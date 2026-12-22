package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/yexca/kano-navi/backend/internal/fault"
)

// ErrUpgradeBackup refuses a schema upgrade whose backup could not be made.
var ErrUpgradeBackup = errors.New("the database needs a schema upgrade but could not be backed up first, so it was not upgraded")

const (
	// upgradeBackupsKept bounds the automatic backups beside one database.
	upgradeBackupsKept = 3
	// upgradeBackupLimit bounds one automatic backup apart from the upgrade's
	// own ten seconds.
	upgradeBackupLimit = 5 * time.Minute
	upgradeBackupStamp = "20060102T150405.000Z"
)

// UpgradeBackup names the backup beside the database that holds the snapshot
// from before this opening upgraded its schema, or "" without an upgrade.
func (s *Store) UpgradeBackup() string {
	if s == nil {
		return ""
	}
	return s.upgradeBackup
}

// backupBeforeUpgrade backs up an existing snapshot that upgradeSchema or
// migrateWorkflowSchema is about to change and returns the backup's name. A
// missing, empty, unrecognized or current database needs none; openInitialized
// creates, refuses or opens it.
func backupBeforeUpgrade(filename string) (string, error) {
	path, err := filepath.Abs(filename)
	if err != nil || strings.TrimSpace(filename) == "" {
		return "", ErrUnavailable
	}
	if info, statErr := os.Stat(path); statErr != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return "", nil
	}
	needed, state, err := inspectForUpgrade(path)
	if err != nil {
		return "", err
	}
	if !needed {
		return "", nil
	}
	backups := listUpgradeBackups(path)
	if len(backups) > 0 && holdsSnapshot(path, backups[len(backups)-1], state) {
		return backups[len(backups)-1].name, nil
	}
	started := time.Now().UTC()
	removeStalePartials(path, started)
	name := filepath.Base(path) + ".pre-upgrade-" + started.Format(upgradeBackupStamp) + ".sqlite"
	ctx, cancel := context.WithTimeout(context.Background(), upgradeBackupLimit)
	defer cancel()
	if _, err = Backup(ctx, path, filepath.Join(filepath.Dir(path), name)); err != nil {
		return "", fmt.Errorf("%w: %w", ErrUpgradeBackup, err)
	}
	// The new backup always stays, also when the clock moved back and its name
	// sorts first.
	for len(backups) > upgradeBackupsKept-1 {
		_ = os.Remove(filepath.Join(filepath.Dir(path), backups[0].name))
		backups = backups[1:]
	}
	return name, nil
}

// inspectForUpgrade opens the database the way the upgrade does, so a journal
// left by a crash is recovered before the read-only backup, and closes it
// again, which settles its modification time.
func inspectForUpgrade(path string) (bool, snapshotState, error) {
	fail := func(cause error) (bool, snapshotState, error) {
		return false, snapshotState{}, fault.Wrap(ErrSchema, "the snapshot could not be inspected", cause)
	}
	db, err := sql.Open("sqlite", databaseURI(path, "mode=rw&_pragma=busy_timeout(5000)"))
	if err != nil {
		return fail(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	needed, err := needsUpgrade(ctx, db)
	if err != nil {
		return fail(err)
	}
	if !needed {
		return false, snapshotState{}, nil
	}
	state, err := readSnapshotState(ctx, db)
	if err != nil {
		return fail(err)
	}
	return true, state, nil
}

// needsUpgrade reports whether startup would change the stored schema (a
// table, column or index that upgradeSchema or migrateWorkflowSchema adds,
// rebuilds or drops) or rewrite the operator's model queues once. The
// backfills that run on every start repair synchronized rows in place and do
// not count, nor does seeding.
func needsUpgrade(ctx context.Context, db *sql.DB) (bool, error) {
	tables, _, err := schemaObjects(ctx, db, "table")
	if err != nil {
		return false, err
	}
	if missingCoreTable(tables) != "" {
		return false, nil
	}
	reference, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return false, err
	}
	defer reference.Close()
	reference.SetMaxOpenConns(1)
	if _, err = reference.ExecContext(ctx, bootstrapSchema); err != nil {
		return false, err
	}
	_, order, err := schemaObjects(ctx, reference, "table")
	if err != nil {
		return false, err
	}
	for _, table := range order {
		if _, ok := tables[table]; !ok {
			return true, nil
		}
		want, err := tableColumns(ctx, reference, table)
		if err != nil {
			return false, err
		}
		have, err := tableColumns(ctx, db, table)
		if err != nil {
			return false, err
		}
		for _, column := range want {
			if !hasColumn(have, column.name) {
				return true, nil
			}
		}
	}
	if err = migrateWorkflowSchema(ctx, reference); err != nil {
		return false, err
	}
	if _, order, err = schemaObjects(ctx, reference, "table"); err != nil {
		return false, err
	}
	for _, table := range order {
		if _, ok := tables[table]; !ok {
			return true, nil
		}
	}
	for _, column := range workflowColumns {
		have, err := tableColumns(ctx, db, column.table)
		if err != nil {
			return false, err
		}
		if !hasColumn(have, column.name) {
			return true, nil
		}
	}
	want, order, err := schemaObjects(ctx, reference, "index")
	if err != nil {
		return false, err
	}
	have, _, err := schemaObjects(ctx, db, "index")
	if err != nil {
		return false, err
	}
	for _, index := range order {
		if _, ok := have[index]; !ok {
			return true, nil
		}
	}
	for _, index := range redefinedIndexes {
		if !sameIndexDefinition(have[index], want[index]) {
			return true, nil
		}
	}
	for _, index := range retiredIndexes {
		if _, ok := have[index]; ok {
			return true, nil
		}
	}
	// The workflow version row, then the queue rows that mergeRouteQueue and
	// retireDefaultModel replace.
	var pending bool
	err = db.QueryRowContext(ctx, `SELECT (SELECT COALESCE(MAX(version),0) FROM workflow_migrations) < ?
 OR EXISTS (SELECT 1 FROM llm_route_targets WHERE route IN ('schedule_message','schedule_board','schedule_vision'))
 OR (NOT EXISTS (SELECT 1 FROM app_settings WHERE key='llm_default_model_retired')
  AND EXISTS (SELECT 1 FROM llm_route_targets WHERE model_id=''))`, WorkflowSchemaVersion).Scan(&pending)
	return pending, err
}

// snapshotState tells two states of one database apart: schemaVersion changes
// with every schema change and revision with every public one.
type snapshotState struct {
	schemaVersion int64
	revision      string
}

func readSnapshotState(ctx context.Context, db *sql.DB) (snapshotState, error) {
	var state snapshotState
	err := db.QueryRowContext(ctx, `SELECT (SELECT schema_version FROM pragma_schema_version),
 COALESCE((SELECT value FROM app_settings WHERE key='dashboard_revision'),'')`).Scan(&state.schemaVersion, &state.revision)
	return state, err
}

type upgradeBackupFile struct {
	name    string
	started time.Time
}

// upgradeBackupFiles lists the regular files beside the database that carry
// the automatic backup's exact name, framed by prefix and suffix, oldest
// first. Nothing else is ever a candidate for removal.
func upgradeBackupFiles(path, prefix, suffix string) []upgradeBackupFile {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return nil
	}
	pattern := regexp.MustCompile(`^` + prefix + regexp.QuoteMeta(filepath.Base(path)) + `\.pre-upgrade-(\d{8}T\d{6}\.\d{3}Z)\.sqlite` + suffix + `$`)
	var files []upgradeBackupFile
	for _, entry := range entries {
		match := pattern.FindStringSubmatch(entry.Name())
		if match == nil || !entry.Type().IsRegular() {
			continue
		}
		if started, err := time.Parse(upgradeBackupStamp, match[1]); err == nil {
			files = append(files, upgradeBackupFile{entry.Name(), started})
		}
	}
	return files
}

func listUpgradeBackups(path string) []upgradeBackupFile {
	return upgradeBackupFiles(path, "", "")
}

// removeStalePartials removes what an automatic backup left when its process
// was killed. A younger file may still be written by another process, which
// gives up at upgradeBackupLimit.
func removeStalePartials(path string, now time.Time) {
	for _, file := range upgradeBackupFiles(path, `\.`, `\.partial-\d+(?:-journal)?`) {
		if now.Sub(file.started) > 2*upgradeBackupLimit {
			_ = os.Remove(filepath.Join(filepath.Dir(path), file.name))
		}
	}
}

// holdsSnapshot reports whether the backup already holds the database as it
// is. An upgrade that fails is rolled back, and a restarting container tries
// it again; each try must not copy the same snapshot and push out an older
// backup.
func holdsSnapshot(path string, backup upgradeBackupFile, state snapshotState) bool {
	for _, file := range []string{path, path + "-wal"} {
		info, err := os.Stat(file)
		if err != nil && os.IsNotExist(err) && file != path {
			continue
		}
		if err != nil || info.Size() > 0 && !info.ModTime().Before(backup.started) {
			return false
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	copied := filepath.Join(filepath.Dir(path), backup.name)
	if verifyBackup(ctx, copied) != nil {
		return false
	}
	db, err := sql.Open("sqlite", databaseURI(copied, "mode=ro&immutable=1"))
	if err != nil {
		return false
	}
	defer db.Close()
	stored, err := readSnapshotState(ctx, db)
	// VACUUM advances the copy's schema version by one.
	stored.schemaVersion--
	return err == nil && stored == state
}
